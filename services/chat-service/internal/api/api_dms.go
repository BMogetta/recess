package api

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/audit"
	"github.com/recess/shared/featureflags"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/taskoutbox"
)

// POST /api/v1/players/{playerID}/dm
// Sends a direct message. playerID in path is the receiver.
// Broadcasts dm_received to the receiver's player channel.
func handleSendDM(st store.Store, pub *Publisher, uc UserChecker, gifs GifSource, flags featureflags.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		receiverID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}

		senderID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		var req messageBody
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if msg := req.validate(); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		if senderID == receiverID {
			writeError(w, http.StatusBadRequest, "cannot send a DM to yourself")
			return
		}

		// --- Permission gate: user-service decides (allow_dms, friends, blocks) --
		// Fails closed: without an answer from user-service the DM is not
		// stored. 503 rather than 403 because the refusal is about
		// availability, not the recipient's choice, so the client may retry.
		if uc == nil {
			slog.WarnContext(r.Context(), "DM permission gate: user checker not configured, rejecting")
			writeError(w, http.StatusServiceUnavailable, "dm permission check unavailable")
			return
		}
		allowed, reason, err := uc.CanSendDirectMessage(r.Context(), senderID.String(), receiverID.String())
		if err != nil {
			slog.ErrorContext(r.Context(), "DM permission gate: user-service call failed", "sender", senderID, "receiver", receiverID, "error", err)
			writeError(w, http.StatusServiceUnavailable, "dm permission check unavailable")
			return
		}
		if !allowed {
			writeError(w, http.StatusForbidden, dmDeniedMessage(reason))
			return
		}

		gif, ok := resolveMessageGif(w, r, gifs, flags, req.GifID)
		if !ok {
			return
		}

		msg, err := st.SaveDM(r.Context(), senderID, receiverID, req.Content, gif)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				writeError(w, http.StatusNotFound, "player not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to send message")
			return
		}

		payload := map[string]any{
			"message_id": msg.ID,
			"from":       senderID,
			"content":    msg.Content,
			"timestamp":  msg.CreatedAt,
		}
		// Like the REST message, a text message carries no gif field.
		if msg.Gif != nil {
			payload["gif"] = msg.Gif
		}
		pub.PublishPlayerEvent(r.Context(), receiverID, eventDMReceived, payload)

		writeJSON(w, http.StatusCreated, msg)
	}
}

// dmDeniedMessage maps a CanSendDirectMessage refusal reason to the error
// the sender sees. A block, or a reason this build does not know, gets the
// generic message.
func dmDeniedMessage(reason string) string {
	switch reason {
	case DMDeniedNobody:
		return "player does not accept direct messages"
	case DMDeniedFriendsOnly:
		return "player only accepts DMs from friends"
	default:
		return "cannot send a direct message to this player"
	}
}

// GET /api/v1/players/{playerID}/dm/{otherPlayerID}?before={messageID}&limit=N
// Returns the newest page of the conversation (older than `before` when
// set), oldest first, as a bare array.
func handleGetDMHistory(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		otherID, err := uuid.Parse(chi.URLParam(r, "otherPlayerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid other player id")
			return
		}

		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		before, limit, ok := historyPage(r)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid cursor")
			return
		}

		// Must be one of the two participants or an owner. An owner reading
		// someone else's conversation is audited before anything is returned:
		// if the audit task cannot be written, the read is refused.
		if callerID != playerID && callerID != otherID {
			role, ok := sharedmw.RoleFromContext(r.Context())
			if !ok || !hasRole(string(role), sharedmw.RoleOwner) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			if !recordDMRead(w, r, st, pub, callerID, playerID, otherID) {
				return
			}
		}

		messages, err := st.GetDMHistory(r.Context(), playerID, otherID, before, limit)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "invalid cursor")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to get messages")
			return
		}

		writeJSON(w, http.StatusOK, messages)
	}
}

// GET /api/v1/players/{playerID}/dm/unread
func handleGetUnreadDMCount(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}

		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		count, err := st.GetUnreadDMCount(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get unread count")
			return
		}

		writeJSON(w, http.StatusOK, map[string]int{"count": count})
	}
}

// GET /api/v1/players/{playerID}/dm/conversations
func handleListDMConversations(st store.Store, avatars AvatarSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}

		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		convos, err := st.ListDMConversations(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list conversations")
			return
		}

		writeJSON(w, http.StatusOK, withOtherAvatars(r.Context(), avatars, convos))
	}
}

// POST /api/v1/dm/{messageID}/read
// Broadcasts dm_read to the sender's player channel.
func handleMarkDMRead(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		messageID, err := uuid.Parse(chi.URLParam(r, "messageID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid message id")
			return
		}

		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		senderID, marked, err := st.MarkDMRead(r.Context(), messageID, callerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to mark message as read")
			return
		}

		// Only notify when the UPDATE actually changed a row. Publishing
		// indiscriminately would leak "read" receipts to the caller instead
		// of the sender and spam already-read or unauthorised cases.
		if marked {
			pub.PublishPlayerEvent(r.Context(), senderID, eventDMRead, map[string]any{
				"message_id": messageID,
			})
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /api/v1/players/{playerID}/dm/{otherPlayerID}/read
// Marks every unread message from otherPlayerID to playerID read, however
// many there are, so opening a conversation clears its unread count even
// past the first history page. Broadcasts one dm_read per marked message to
// the other player, as the per-message route does.
func handleMarkDMConversationRead(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		otherID, err := uuid.Parse(chi.URLParam(r, "otherPlayerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid other player id")
			return
		}

		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		// Only the receiver marks their own messages read; an owner reading
		// a conversation must not clear someone else's unread count.
		if callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		ids, err := st.MarkDMConversationRead(r.Context(), playerID, otherID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to mark messages as read")
			return
		}
		for _, id := range ids {
			pub.PublishPlayerEvent(r.Context(), otherID, eventDMRead, map[string]any{
				"message_id": id,
			})
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /api/v1/players/{playerID}/dm/{otherPlayerID}/report
func handleReportDM(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		otherID, err := uuid.Parse(chi.URLParam(r, "otherPlayerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid other player id")
			return
		}

		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		var req struct {
			MessageID string `json:"message_id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		messageID, err := uuid.Parse(req.MessageID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid message_id")
			return
		}

		if callerID != playerID && callerID != otherID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		if err := st.ReportDM(r.Context(), messageID, playerID, otherID); err != nil {
			writeError(w, http.StatusNotFound, "message not found")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// recordDMRead writes the dm_read audit task for an owner reading the
// conversation between a and b, and answers 500 when it cannot. The target
// is the two player IDs sorted, so every read of one conversation shares it.
// Pages read within audit.DMReadWindow of the first share one record ID, so
// user-service keeps one row per access with the last page's time.
func recordDMRead(w http.ResponseWriter, r *http.Request, st store.Store, pub *Publisher, callerID, a, b uuid.UUID) bool {
	first, second := a.String(), b.String()
	if second < first {
		first, second = second, first
	}
	conversation := first + ":" + second
	task, err := st.RecordDMRead(r.Context(), callerID, conversation, func(recordID uuid.UUID, at time.Time) (taskoutbox.Task, error) {
		return audit.NewTask(audit.Entry{
			Service:    store.TaskProducer,
			ActorID:    callerID,
			Action:     audit.ActionDMRead,
			TargetType: "dm_conversation",
			TargetID:   conversation,
			Details:    map[string]any{"player_a": first, "player_b": second},
			RecordID:   recordID,
			OccurredAt: at,
		})
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "admin: audit dm read", "actor_id", callerID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to get messages")
		return false
	}
	pub.RelayTasks(r.Context(), task.EventID)
	return true
}
