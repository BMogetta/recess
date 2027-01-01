package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/audit"
	"github.com/recess/shared/featureflags"
	sharedmw "github.com/recess/shared/middleware"
)

// POST /api/v1/rooms/{roomID}/messages
func handleSendRoomMessage(st store.Store, pub *Publisher, gifs GifSource, flags featureflags.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid room id")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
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

		// Verify the player is a participant, not a spectator.
		participant, err := st.IsRoomParticipant(r.Context(), roomID, playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify participant")
			return
		}
		if !participant {
			writeError(w, http.StatusForbidden, "spectators cannot send messages")
			return
		}

		gif, ok := resolveMessageGif(w, r, gifs, flags, req.GifID)
		if !ok {
			return
		}

		msg, err := st.SaveRoomMessage(r.Context(), roomID, playerID, req.Content, gif)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save message")
			return
		}

		payload := map[string]any{
			"message_id": msg.ID,
			"room_id":    msg.RoomID,
			"player_id":  msg.PlayerID,
			"content":    msg.Content,
			"reported":   msg.Reported,
			"hidden":     msg.Hidden,
			"timestamp":  msg.CreatedAt,
		}
		// Like the REST message, a text message carries no gif field.
		if msg.Gif != nil {
			payload["gif"] = msg.Gif
		}
		pub.PublishRoomEvent(r.Context(), roomID, eventChatMessage, payload)

		writeJSON(w, http.StatusCreated, msg)
	}
}

// GET /api/v1/rooms/{roomID}/messages?before={messageID}&limit=N
// Returns the newest page of the room's messages (older than `before` when
// set), oldest first, so a busy room shows its latest messages on load.
func handleGetRoomMessages(st store.Store, avatars AvatarSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid room id")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		participant, err := st.IsRoomParticipant(r.Context(), roomID, playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify participant")
			return
		}
		if !participant {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		before, limit, ok := historyPage(r)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid cursor")
			return
		}

		messages, hasMore, err := st.GetRoomMessages(r.Context(), roomID, before, limit)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "invalid cursor")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to get messages")
			return
		}

		role, _ := sharedmw.RoleFromContext(r.Context())
		if !hasRole(string(role), sharedmw.RoleManager) {
			redactHidden(messages)
		}

		total, err := st.CountRoomMessages(r.Context(), roomID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to count messages")
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"items":    withAuthorAvatars(r.Context(), avatars, messages),
			"total":    total,
			"has_more": hasMore,
		})
	}
}

// redactHidden blanks the content and GIF of messages a moderator hid, so a
// regular participant's history only says a message was there. Managers, who
// review hidden messages, keep them.
func redactHidden(messages []store.RoomMessage) {
	for i := range messages {
		if messages[i].Hidden {
			messages[i].Content = ""
			messages[i].Gif = nil
		}
	}
}

// POST /api/v1/rooms/{roomID}/messages/{messageID}/report
func handleReportRoomMessage(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid room id")
			return
		}

		messageID, err := uuid.Parse(chi.URLParam(r, "messageID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid message id")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		participant, err := st.IsRoomParticipant(r.Context(), roomID, playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify participant")
			return
		}
		if !participant {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		if err := st.ReportRoomMessage(r.Context(), roomID, messageID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "message not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to report message")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// DELETE /api/v1/rooms/{roomID}/messages/{messageID}
// Manager-only. Broadcasts chat_message_hidden to the room.
func handleHideRoomMessage(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid room id")
			return
		}

		messageID, err := uuid.Parse(chi.URLParam(r, "messageID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid message id")
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		task, err := audit.NewTask(audit.Entry{
			Service:    store.TaskProducer,
			ActorID:    callerID,
			Action:     audit.ActionMessageHidden,
			TargetType: "room_message",
			TargetID:   messageID.String(),
			Details:    map[string]any{"room_id": roomID.String()},
		})
		if err != nil {
			// Nothing was written yet: the admin's rate-limit token comes back.
			sharedmw.MarkRefundable(r)
			writeError(w, http.StatusInternalServerError, "failed to hide message")
			return
		}
		if err := st.HideRoomMessage(r.Context(), roomID, messageID, task); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "message not found")
				return
			}
			slog.ErrorContext(r.Context(), "admin: hide room message", "message_id", messageID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to hide message")
			return
		}
		sharedmw.MarkAuditRecorded(r.Context())
		pub.RelayTasks(r.Context(), task.EventID)
		slog.InfoContext(r.Context(), "admin: room message hidden",
			"actor_id", callerID, "room_id", roomID, "message_id", messageID)

		pub.PublishRoomEvent(r.Context(), roomID, eventChatMessageHidden, map[string]any{
			"message_id": messageID,
		})

		w.WriteHeader(http.StatusNoContent)
	}
}
