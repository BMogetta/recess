package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/ws"
	error_message "github.com/recess/shared/errors"
	sharedmw "github.com/recess/shared/middleware"
)

type sendReactionRequest struct {
	Reaction string `json:"reaction"`
}

// POST /api/v1/sessions/{sessionID}/reactions
// Sends a preset quick reaction to everyone in the session's room. The
// caller must be seated in the session (runtime.React). Reactions are not
// stored; muted and blocked senders are hidden by each viewer's client,
// which holds its own mute and block lists.
func handleSendReaction(rt *runtime.Service, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		var req sendReactionRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}

		reaction, err := rt.React(r.Context(), sessionID, playerID, req.Reaction)
		if err != nil {
			switch {
			case errors.Is(err, runtime.ErrUnknownReaction):
				writeError(w, http.StatusBadRequest, err.Error())
			default:
				writeRuntimeError(w, err)
			}
			return
		}

		hub.Broadcast(r.Context(), reaction.RoomID, ws.Event{
			Type:    ws.EventQuickReaction,
			Payload: reaction,
		})
		writeJSON(w, http.StatusCreated, reaction)
	}
}
