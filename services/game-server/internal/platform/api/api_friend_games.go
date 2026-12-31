package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	sharedmw "github.com/recess/shared/middleware"
)

// GET /api/v1/players/{playerID}/friend-games
//
// The live games of the caller's friends, for the friends panel. Private to
// the caller: the list depends on who they are friends with and who they
// blocked. A room id is only included when the caller may watch the game.
func handleListFriendGames(lobbyService *lobby.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player_id")
			return
		}
		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok || callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		games, err := lobbyService.ListFriendGames(r.Context(), callerID)
		if err != nil {
			if errors.Is(err, lobby.ErrFriendsUnavailable) {
				slog.WarnContext(r.Context(), "friend games: friends unavailable", "error", err)
				writeError(w, http.StatusServiceUnavailable, "friends unavailable")
				return
			}
			slog.ErrorContext(r.Context(), "friend games: list failed", "error", err)
			writeError(w, http.StatusInternalServerError, "failed to list friend games")
			return
		}
		writeJSON(w, http.StatusOK, games)
	}
}
