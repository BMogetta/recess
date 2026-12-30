package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/avatar"
)

const (
	defaultLeaderboardLimit = 100
	maxLeaderboardLimit     = 500
	leaderboardMinGames     = 5
)

// AvatarSource returns avatar specs keyed by player id, in one user-service
// call for a whole list.
type AvatarSource interface {
	Avatars(ctx context.Context, playerIDs []string) (map[string]avatar.Spec, error)
}

// Handler holds dependencies for public HTTP routes.
type Handler struct {
	store   store.Store
	log     *slog.Logger
	avatars AvatarSource
}

// New constructs a Handler. avatars may be nil: the leaderboard is then
// served without avatars and the frontend shows each player's default.
func New(st store.Store, log *slog.Logger, avatars AvatarSource) *Handler {
	return &Handler{store: st, log: log, avatars: avatars}
}

// RegisterRoutes mounts all public API routes onto r.
//
//	GET /api/v1/ratings/{game_id}/leaderboard
//	GET /api/v1/players/{id}/ratings/{game_id}
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/api/v1/ratings/{game_id}/leaderboard", h.handleLeaderboard)
	r.Get("/api/v1/players/{id}/ratings/{game_id}", h.handlePlayerRating)
}

// handleLeaderboard returns the top-N players for a given game.
//
// GET /api/v1/ratings/{game_id}/leaderboard
// Query params:
//
//	limit        int   (default 100, max 500)
//	offset       int   (default 0)
//	include_bots bool  (default false — bots are hidden from the public list)
func (h *Handler) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	gameID := chi.URLParam(r, "game_id")
	if gameID == "" {
		http.Error(w, "game_id is required", http.StatusBadRequest)
		return
	}

	limit := queryInt(r, "limit", defaultLeaderboardLimit)
	if limit <= 0 || limit > maxLeaderboardLimit {
		http.Error(w, "limit must be between 1 and 500", http.StatusBadRequest)
		return
	}
	offset := max(queryInt(r, "offset", 0), 0)
	includeBots := r.URL.Query().Get("include_bots") == "true"

	rows, err := h.store.GetLeaderboard(r.Context(), gameID, limit, offset, leaderboardMinGames, includeBots)
	if err != nil {
		h.log.ErrorContext(r.Context(), "handler: get leaderboard", "game_id", sanitizeLog(gameID), "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	type entry struct {
		Rank          int     `json:"rank"`
		PlayerID      string  `json:"player_id"`
		Username      string  `json:"username"`
		IsBot         bool    `json:"is_bot"`
		BotProfile    *string `json:"bot_profile,omitempty"`
		DisplayRating float64 `json:"display_rating"`
		GamesPlayed   int     `json:"games_played"`
		Wins          int     `json:"wins"`
		Losses        int     `json:"losses"`
		Draws         int     `json:"draws"`
		// Avatar is absent when user-service could not be reached.
		Avatar *avatar.Spec `json:"avatar,omitempty"`
	}

	specs := h.leaderboardAvatars(r.Context(), rows)
	entries := make([]entry, len(rows))
	for i, row := range rows {
		entries[i] = entry{
			Rank:          offset + i + 1,
			PlayerID:      row.PlayerID.String(),
			Username:      row.Username,
			IsBot:         row.IsBot,
			BotProfile:    row.BotProfile,
			DisplayRating: row.DisplayRating,
			GamesPlayed:   row.GamesPlayed,
			Wins:          row.Wins,
			Losses:        row.Losses,
			Draws:         row.Draws,
		}
		if spec, ok := specs[row.PlayerID.String()]; ok {
			entries[i].Avatar = &spec
		}
	}

	total, err := h.store.CountLeaderboard(r.Context(), gameID, leaderboardMinGames, includeBots)
	if err != nil {
		h.log.ErrorContext(r.Context(), "handler: count leaderboard", "game_id", sanitizeLog(gameID), "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]any{
		"game_id": gameID,
		"entries": entries,
		"total":   total,
	})
}

// leaderboardAvatars fetches the avatars of one leaderboard page in a single
// user-service call. A failure is logged and the page is served without them.
func (h *Handler) leaderboardAvatars(ctx context.Context, rows []*store.LeaderboardRow) map[string]avatar.Spec {
	if h.avatars == nil || len(rows) == 0 {
		return nil
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.PlayerID.String()
	}
	specs, err := h.avatars.Avatars(ctx, ids)
	if err != nil {
		h.log.WarnContext(ctx, "handler: avatars unavailable, serving the leaderboard without them", "error", err)
		return nil
	}
	return specs
}

// handlePlayerRating returns the current rating for a single player + game.
// Ratings are public (like leaderboards), so any authenticated caller may
// read any player's: there is no ownership check.
//
// GET /api/v1/players/{id}/ratings/{game_id}
func (h *Handler) handlePlayerRating(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	gameID := chi.URLParam(r, "game_id")

	playerID, err := uuid.Parse(rawID)
	if err != nil {
		http.Error(w, "invalid player id", http.StatusBadRequest)
		return
	}
	if gameID == "" {
		http.Error(w, "game_id is required", http.StatusBadRequest)
		return
	}

	pr, err := h.store.GetRating(r.Context(), playerID, gameID)
	if err != nil {
		h.log.ErrorContext(r.Context(), "handler: get rating", "player_id", playerID, "game_id", sanitizeLog(gameID), "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// MMR is intentionally omitted — this endpoint is public / browser-facing.
	writeJSON(w, map[string]any{
		"player_id":      pr.PlayerID.String(),
		"game_id":        pr.GameID,
		"display_rating": pr.DisplayRating,
		"games_played":   pr.GamesPlayed,
		"win_streak":     pr.WinStreak,
		"loss_streak":    pr.LossStreak,
		"wins":           pr.Wins,
		"losses":         pr.Losses,
		"draws":          pr.Draws,
	})
}

// --- helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("handler: encode json", "error", err)
	}
}

// queryInt reads an integer query param, returning fallback if missing or invalid.
func queryInt(r *http.Request, key string, fallback int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return fallback
	}
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return fallback
	}
	return n
}

// sanitizeLog strips line breaks from a request-supplied value before it is
// logged, so it cannot forge extra log lines.
func sanitizeLog(v string) string {
	v = strings.ReplaceAll(v, "\n", "")
	return strings.ReplaceAll(v, "\r", "")
}
