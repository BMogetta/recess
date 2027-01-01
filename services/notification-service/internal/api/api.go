package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/notification-service/internal/store"
	apierrors "github.com/recess/shared/errors"
	sharedmw "github.com/recess/shared/middleware"
	sharedws "github.com/recess/shared/ws"
)

const (
	readNotificationCutoff     = 30 * 24 * time.Hour
	friendRequestActionExpiry  = 7 * 24 * time.Hour
	roomInvitationActionExpiry = 24 * time.Hour
)

var (
	errNotificationNotFound = errors.New("notification not found")
	errActionNotSupported   = errors.New("this notification type does not support actions")
	errActionUnavailable    = errors.New("notification action is no longer available")
)

// Publisher delivers real-time notifications to clients via Redis pub/sub.
type Publisher interface {
	PublishToPlayer(ctx context.Context, playerID uuid.UUID, event sharedws.Event)
}

// NotificationStore abstracts the store operations needed by the API handler.
type NotificationStore interface {
	Get(ctx context.Context, id uuid.UUID) (store.Notification, error)
	List(ctx context.Context, playerID uuid.UUID, includeRead bool, readCutoff time.Time, limit, offset int) ([]store.Notification, error)
	CountNotifications(ctx context.Context, playerID uuid.UUID, includeRead bool, readCutoff time.Time) (int, error)
	MarkRead(ctx context.Context, id uuid.UUID) error
	SetAction(ctx context.Context, id uuid.UUID, action string) error
}

// ActionExecutor executes domain side effects when a notification action is
// taken (e.g., accepting a friend request creates the friendship).
type ActionExecutor interface {
	// AcceptFriendRequest accepts a pending friend request on behalf of the addressee.
	AcceptFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) error
	// DeclineFriendRequest declines a pending friend request on behalf of the addressee.
	DeclineFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) error
}

// Handler holds the API dependencies.
type Handler struct {
	store    NotificationStore
	pub      Publisher
	executor ActionExecutor
	log      *slog.Logger
	limiter  *sharedmw.ActorLimiter
}

func New(st NotificationStore, pub Publisher, executor ActionExecutor, log *slog.Logger) *Handler {
	return &Handler{store: st, pub: pub, executor: executor, log: log}
}

// WithLimiter applies each player's notification write budget
// (sharedmw.PlayerRateLimit) to the action routes. Without it (tests) they
// are unlimited.
func (h *Handler) WithLimiter(l *sharedmw.ActorLimiter) *Handler {
	h.limiter = l
	return h
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	limit := h.limiter.Middleware(sharedmw.PlayerRateLimit(sharedmw.PlayerActionNotification))
	r.Get("/api/v1/players/{playerID}/notifications", h.list)
	r.With(limit).Post("/api/v1/notifications/{notificationID}/read", h.markRead)
	r.With(limit).Post("/api/v1/notifications/{notificationID}/accept", h.accept)
	r.With(limit).Post("/api/v1/notifications/{notificationID}/decline", h.decline)
}

// GET /players/{playerID}/notifications?include_read=false
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, apierrors.InvalidInput)
		return
	}
	callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
		return
	}
	if callerID != playerID {
		writeError(w, http.StatusForbidden, apierrors.Forbidden)
		return
	}

	includeRead := r.URL.Query().Get("include_read") == "true"
	cutoff := time.Now().Add(-readNotificationCutoff)

	limit := 20
	offset := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}

	notifications, err := h.store.List(r.Context(), playerID, includeRead, cutoff, limit, offset)
	if err != nil {
		h.log.ErrorContext(r.Context(), "list notifications", "player_id", playerID, "error", err)
		writeError(w, http.StatusInternalServerError, apierrors.InternalError)
		return
	}
	if notifications == nil {
		notifications = []store.Notification{}
	}

	total, err := h.store.CountNotifications(r.Context(), playerID, includeRead, cutoff)
	if err != nil {
		h.log.ErrorContext(r.Context(), "count notifications", "player_id", playerID, "error", err)
		writeError(w, http.StatusInternalServerError, apierrors.InternalError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": notifications,
		"total": total,
	})
}

// POST /notifications/{notificationID}/read
func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	notificationID, playerID, ok := h.parseNotificationRequest(w, r)
	if !ok {
		return
	}
	n, err := h.store.Get(r.Context(), notificationID)
	if err != nil {
		writeError(w, http.StatusNotFound, errNotificationNotFound.Error())
		return
	}
	if n.PlayerID != playerID {
		writeError(w, http.StatusNotFound, errNotificationNotFound.Error())
		return
	}
	if err := h.store.MarkRead(r.Context(), notificationID); err != nil {
		h.log.ErrorContext(r.Context(), "mark read", "notification_id", notificationID, "error", err)
		writeError(w, http.StatusInternalServerError, apierrors.InternalError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /notifications/{notificationID}/accept
func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	h.takeAction(w, r, "accepted")
}

// POST /notifications/{notificationID}/decline
func (h *Handler) decline(w http.ResponseWriter, r *http.Request) {
	h.takeAction(w, r, "declined")
}

func (h *Handler) takeAction(w http.ResponseWriter, r *http.Request, action string) {
	notificationID, playerID, ok := h.parseNotificationRequest(w, r)
	if !ok {
		return
	}
	n, err := h.store.Get(r.Context(), notificationID)
	if err != nil {
		writeError(w, http.StatusNotFound, errNotificationNotFound.Error())
		return
	}
	if n.PlayerID != playerID {
		writeError(w, http.StatusNotFound, errNotificationNotFound.Error())
		return
	}
	if n.Type == store.NotificationTypeBanIssued {
		writeError(w, http.StatusUnprocessableEntity, errActionNotSupported.Error())
		return
	}
	// The expiry + claim are collapsed into SetAction's single UPDATE — the
	// old split check/claim path allowed two concurrent takers to both pass
	// validation and each believe they succeeded.
	if err := h.store.SetAction(r.Context(), notificationID, action); err != nil {
		if errors.Is(err, store.ErrActionUnavailable) {
			writeError(w, http.StatusConflict, errActionUnavailable.Error())
			return
		}
		h.log.ErrorContext(r.Context(), "set notification action", "notification_id", notificationID, "error", err)
		writeError(w, http.StatusInternalServerError, apierrors.InternalError)
		return
	}
	_ = h.store.MarkRead(r.Context(), notificationID)

	// Execute domain side effects for the action.
	if err := h.executeSideEffect(r.Context(), n, action); err != nil {
		h.log.ErrorContext(r.Context(), "execute notification side effect", "notification_id", notificationID, "type", n.Type, "action", action, "error", err)
		// Side effect failed but the action was already recorded. Don't fail
		// the request: the player can still answer the request from the
		// friends panel.
	}

	w.WriteHeader(http.StatusNoContent)
}

// executeSideEffect runs the domain mutation for an accepted or declined
// notification. SetAction lets only one action through per notification, so
// it runs at most once per notification.
func (h *Handler) executeSideEffect(ctx context.Context, n store.Notification, action string) error {
	switch n.Type {
	case store.NotificationTypeFriendRequest:
		var payload store.PayloadFriendRequest
		if err := json.Unmarshal(n.Payload, &payload); err != nil {
			return fmt.Errorf("unmarshal friend_request payload: %w", err)
		}
		requesterID, err := uuid.Parse(payload.FromPlayerID)
		if err != nil {
			return fmt.Errorf("invalid from_player_id: %w", err)
		}
		if action == "accepted" {
			return h.executor.AcceptFriendRequest(ctx, requesterID, n.PlayerID)
		}
		return h.executor.DeclineFriendRequest(ctx, requesterID, n.PlayerID)
	default:
		return nil
	}
}

func (h *Handler) parseNotificationRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	notificationID, err := uuid.Parse(chi.URLParam(r, "notificationID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, apierrors.InvalidInput)
		return uuid.Nil, uuid.Nil, false
	}
	playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
		return uuid.Nil, uuid.Nil, false
	}
	return notificationID, playerID, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
