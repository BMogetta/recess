package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/recess/game-server/internal/platform/store"
	"github.com/redis/go-redis/v9"
)

type systemStatsResponse struct {
	OnlinePlayers      int `json:"online_players"`
	ActiveRooms        int `json:"active_rooms"`
	ActiveSessions     int `json:"active_sessions"`
	TotalPlayers       int `json:"total_players"`
	TotalSessionsToday int `json:"total_sessions_today"`
}

// presenceOnlineKey is ws-gateway's ZSET of online player IDs, scored by
// the last presence write in Unix ms (shared/redis-keymap.md,
// "presence:online"). presenceWindow matches the presence key TTL: a player
// whose last write is older has no presence key left either.
const (
	presenceOnlineKey = "presence:online"
	presenceWindow    = 30 * time.Second
)

// countOnlinePlayers counts the players ws-gateway saw within presenceWindow.
// It reads one key, so game-server needs no SCAN (which ACLs cannot limit to
// a key pattern) and no access to the presence:{player_id} keys.
// Returns 0 when rdb is nil (tests).
func countOnlinePlayers(ctx context.Context, rdb *redis.Client) int {
	if rdb == nil {
		return 0
	}
	since := strconv.FormatInt(time.Now().Add(-presenceWindow).UnixMilli(), 10)
	n, err := rdb.ZCount(ctx, presenceOnlineKey, since, "+inf").Result()
	if err != nil {
		slog.ErrorContext(ctx, "countOnlinePlayers: redis zcount", "error", err)
		return 0
	}
	return int(n)
}

func handleGetSystemStats(st store.Store, rdb *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		online := countOnlinePlayers(ctx, rdb)

		activeRooms, err := st.CountActiveRooms(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "admin stats: count active rooms", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}

		activeSessions, err := st.CountActiveSessions(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "admin stats: count active sessions", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}

		totalPlayers, err := st.CountTotalPlayers(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "admin stats: count total players", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}

		sessionsToday, err := st.CountSessionsToday(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "admin stats: count sessions today", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}

		writeJSON(w, http.StatusOK, systemStatsResponse{
			OnlinePlayers:      online,
			ActiveRooms:        activeRooms,
			ActiveSessions:     activeSessions,
			TotalPlayers:       totalPlayers,
			TotalSessionsToday: sessionsToday,
		})
	}
}
