package api_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	sharedmw "github.com/recess/shared/middleware"
)

// Moves spend the mover's own budget, so players and bots that reach
// game-server through the same proxy address never refuse each other.
func TestMove_RateLimitedPerPlayer(t *testing.T) {
	t.Setenv("PLAYER_RATE_LIMIT_MOVE", "1")
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{})
	router := api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, rdb, nil)

	move := func(player uuid.UUID) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/"+uuid.NewString()+"/move", bytes.NewBufferString(`{"payload":{}}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "10.0.0.2:5555"
		req.Header.Set("X-Forwarded-For", "198.51.100.9")
		req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), player, "p", sharedmw.RolePlayer))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	alice, bob := uuid.New(), uuid.New()
	if code := move(alice); code == http.StatusTooManyRequests {
		t.Fatal("alice's first move was rate limited")
	}
	if code := move(alice); code != http.StatusTooManyRequests {
		t.Fatalf("alice's second move: got %d, want 429", code)
	}
	if code := move(bob); code == http.StatusTooManyRequests {
		t.Fatal("bob was refused by alice's budget")
	}
}
