package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/recess/shared/config"
)

// TestModeEnabled returns true when TEST_MODE=true.
// Must never be enabled in production.
func TestModeEnabled() bool {
	return config.Env("TEST_MODE", "false") == "true"
}

// HandleTestLogin is a test-only endpoint that sets a session cookie for any
// player ID without requiring GitHub OAuth.
//
// Usage: GET /auth/test-login?player_id=<uuid>
//
// Only available when TEST_MODE=true. Returns 404 in production.
func (h *Handler) HandleTestLogin(w http.ResponseWriter, r *http.Request) {
	if !TestModeEnabled() {
		http.NotFound(w, r)
		return
	}

	rawID := r.URL.Query().Get("player_id")
	playerID, err := uuid.Parse(rawID)
	if err != nil {
		http.Error(w, "invalid player_id", http.StatusBadRequest)
		return
	}

	player, err := h.store.GetPlayer(r.Context(), playerID)
	if err != nil {
		http.Error(w, "player not found", http.StatusNotFound)
		return
	}

	if err := h.startFamily(w, r, player); err != nil {
		slog.ErrorContext(r.Context(), "auth: start test session", "player_id", player.ID, "error", err)
		if errors.Is(err, errSigningUnavailable) {
			writeSigningUnavailable(w)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
