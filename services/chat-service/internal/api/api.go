package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/audit"
	"github.com/recess/shared/featureflags"
	sharedmw "github.com/recess/shared/middleware"
)

// UserChecker abstracts the gRPC call to user-service that decides whether a
// DM may be sent. user-service owns every input (the recipient's allow_dms
// setting, friendships and blocks), so chat-service never reads them itself.
// When nil, or when the call fails, the DM handler fails closed with 503.
type UserChecker interface {
	// CanSendDirectMessage reports whether senderID may DM recipientID. When
	// refused, reason is one of the DMDenied* values.
	CanSendDirectMessage(ctx context.Context, senderID, recipientID string) (allowed bool, reason string, err error)
}

// Reasons user-service gives when it refuses a DM (CanSendDirectMessage).
const (
	DMDeniedBlocked     = "blocked"
	DMDeniedNobody      = "nobody"
	DMDeniedFriendsOnly = "friends_only"
)

// FlagChatEnabled is the Unleash flag that gates message sends (room + DM).
// When OFF, send endpoints return 503; reads, reports, and moderation still
// work so a temporarily-disabled chat can still be inspected/cleaned up.
const FlagChatEnabled = "chat-enabled"

// limiter rate-limits message hides per admin and player writes per player;
// nil disables it (tests).
// avatars puts avatars in room message and DM conversation lists; nil
// serves them without (tests).
// gifs serves GIF search and resolves GIF sends; nil turns GIFs off.
func NewRouter(st store.Store, pub *Publisher, authMW func(http.Handler) http.Handler, schemas *sharedmw.SchemaRegistry, serviceName string, uc UserChecker, flags featureflags.Checker, limiter *sharedmw.ActorLimiter, avatars AvatarSource, gifs GifSource) http.Handler {
	r := chi.NewRouter()
	r.Use(sharedmw.Recoverer)
	r.Use(sharedmw.Tracing(serviceName, func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.RequestLog(func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.MaxBodySize(64 << 10)) // 64 KB

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	r.Get("/metrics", promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{},
	).ServeHTTP)

	// validate wraps schema validation; no-op when schemas is nil (tests).
	validate := func(name string) func(http.Handler) http.Handler {
		if schemas == nil {
			return func(next http.Handler) http.Handler { return next }
		}
		return schemas.ValidateBody(name)
	}

	sendGate := chatSendGate(flags)

	// prl applies a player's write budget (sharedmw.PlayerRateLimit), keyed
	// by the authenticated caller.
	prl := func(action string) func(http.Handler) http.Handler {
		return limiter.Middleware(sharedmw.PlayerRateLimit(action))
	}

	// Idempotency-Key on sending a DM, stored in the publisher's Redis; nil
	// without one (tests), which passes requests through.
	idem := sharedmw.NewIdempotency(pub.redisClient(), "chat-service").Middleware

	r.Group(func(r chi.Router) {
		r.Use(authMW)

		// --- Room chat -----------------------------------------------------------
		r.With(sendGate, prl(sharedmw.PlayerActionRoomMessage), validate("send_room_message.request")).Post("/api/v1/rooms/{roomID}/messages", handleSendRoomMessage(st, pub, gifs, flags))
		r.Get("/api/v1/rooms/{roomID}/messages", handleGetRoomMessages(st, avatars))
		r.With(prl(sharedmw.PlayerActionReport)).Post("/api/v1/rooms/{roomID}/messages/{messageID}/report", handleReportRoomMessage(st))
		r.With(requireRole(sharedmw.RoleManager), limiter.Middleware(sharedmw.AdminRateLimit(sharedmw.AdminActionMessageHide)), sharedmw.Audited(audit.ActionMessageHidden)).
			Delete("/api/v1/rooms/{roomID}/messages/{messageID}", handleHideRoomMessage(st, pub))

		// --- Direct messages -----------------------------------------------------
		r.With(sendGate, prl(sharedmw.PlayerActionDM), validate("send_dm.request"), idem).Post("/api/v1/players/{playerID}/dm", handleSendDM(st, pub, uc, gifs, flags))
		r.Get("/api/v1/players/{playerID}/dm/conversations", handleListDMConversations(st, avatars))
		r.Get("/api/v1/players/{playerID}/dm/unread", handleGetUnreadDMCount(st))
		r.Get("/api/v1/players/{playerID}/dm/{otherPlayerID}", handleGetDMHistory(st, pub))
		r.With(prl(sharedmw.PlayerActionDMRead)).Post("/api/v1/dm/{messageID}/read", handleMarkDMRead(st, pub))
		r.With(prl(sharedmw.PlayerActionDMRead)).Post("/api/v1/players/{playerID}/dm/{otherPlayerID}/read", handleMarkDMConversationRead(st, pub))
		r.With(prl(sharedmw.PlayerActionReport), validate("report_dm.request")).Post("/api/v1/players/{playerID}/dm/{otherPlayerID}/report", handleReportDM(st))

		// --- GIF search (room chat and DMs) ---------------------------------------
		r.Get("/api/v1/dm/gifs/config", handleGifConfig(gifs, flags))
		r.With(sendGate, prl(sharedmw.PlayerActionGifSearch)).Get("/api/v1/dm/gifs", handleSearchGifs(gifs, flags))
	}) // end auth group

	return r
}

// IsModerationRoute reports whether r hides a room message
// (DELETE /api/v1/rooms/{roomID}/messages/{messageID}), the moderation action
// managers and owners may still take during maintenance mode.
func IsModerationRoute(r *http.Request) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/rooms/"), "/")
	return strings.HasPrefix(r.URL.Path, "/api/v1/rooms/") &&
		len(parts) == 3 && parts[0] != "" && parts[1] == "messages" && parts[2] != ""
}

// chatSendGate returns a middleware that rejects requests with 503 when the
// chat-enabled flag is OFF. Default when the flag is unknown (cold start,
// Unleash unreachable) is ON, so chat stays usable by default.
func chatSendGate(flags featureflags.Checker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if flags != nil && !flags.IsEnabled(FlagChatEnabled, true) {
				writeError(w, http.StatusServiceUnavailable, "chat_disabled")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// --- helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func requireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return roleGate(func(w http.ResponseWriter, r *http.Request) {
			callerRole, ok := sharedmw.RoleFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if !hasRole(string(callerRole), role) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// roleGate is the handler requireRole wraps around a route. It is a named
// type so route tests can tell admin routes apart by their chain.
type roleGate func(http.ResponseWriter, *http.Request)

func (g roleGate) ServeHTTP(w http.ResponseWriter, r *http.Request) { g(w, r) }

func hasRole(callerRole, required string) bool {
	rank := map[string]int{
		sharedmw.RolePlayer:  0,
		sharedmw.RoleManager: 1,
		sharedmw.RoleOwner:   2,
	}
	return rank[callerRole] >= rank[required]
}
