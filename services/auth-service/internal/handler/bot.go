package handler

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/recess/shared/config"
)

// BotServiceSecret returns the configured secret used by bot-runner to
// authenticate to /auth/bot-login. Empty string means the endpoint is
// disabled (the handler will short-circuit on 401).
func BotServiceSecret() string {
	return config.Env("BOT_SERVICE_SECRET", "")
}

type botLoginRequest struct {
	PlayerID string `json:"player_id"`
}

// botSecretOnly answers 401 unless the caller sends X-Bot-Secret matching
// BOT_SERVICE_SECRET.
func botSecretOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := BotServiceSecret()
		got := r.Header.Get("X-Bot-Secret")
		// Constant-time compare on equal-length slices. An unset server-side
		// secret makes every request fail: production-safe default.
		if want == "" || len(want) != len(got) || subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// HandleBotLogin issues a session cookie for a bot player. Bot-runner uses
// it instead of the GitHub OAuth flow (which would require a real human).
//
// Auth: the route checks X-Bot-Secret (botSecretOnly) and the body schema
// before this runs. The endpoint additionally refuses to log in any player
// with is_bot=false, so a leaked secret cannot be used to impersonate a human.
//
// Usage:
//
//	POST /auth/bot-login
//	X-Bot-Secret: <shared secret>
//	{"player_id": "<uuid>"}
func (h *Handler) HandleBotLogin(w http.ResponseWriter, r *http.Request) {
	var req botLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}

	playerID, err := uuid.Parse(req.PlayerID)
	if err != nil {
		http.Error(w, "invalid player_id", http.StatusBadRequest)
		return
	}

	player, err := h.store.GetPlayer(r.Context(), playerID)
	if err != nil {
		http.Error(w, "player not found", http.StatusNotFound)
		return
	}
	if !player.IsBot {
		// Defense in depth: even with a valid secret, refuse to mint a
		// token for a human account.
		slog.WarnContext(r.Context(), "auth: bot-login rejected for non-bot player", "player_id", player.ID)
		http.Error(w, "not a bot", http.StatusForbidden)
		return
	}
	banned, err := h.store.CheckActiveBan(r.Context(), player.ID)
	if err != nil {
		slog.ErrorContext(r.Context(), "auth: check ban on bot-login", "player_id", player.ID, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if banned {
		http.Error(w, "account banned", http.StatusForbidden)
		return
	}

	if err := h.startFamily(w, r, player); err != nil {
		slog.ErrorContext(r.Context(), "auth: start bot session", "player_id", player.ID, "error", err)
		if errors.Is(err, errSigningUnavailable) {
			writeSigningUnavailable(w)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
