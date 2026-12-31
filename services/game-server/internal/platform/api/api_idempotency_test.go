package api_test

import (
	"bytes"
	"context"
	"encoding/json"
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

func postWithKey(t *testing.T, router http.Handler, path string, playerID uuid.UUID, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(sharedmw.IdempotencyHeader, key)
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", sharedmw.RolePlayer))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// A create-room or join retried with the same Idempotency-Key runs once and
// answers with the first response; a new key is a new request.
func TestCreateRoom_IdempotencyKey(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	router := api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, nil, rdb, nil)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	first := postWithKey(t, router, "/api/v1/rooms", owner.ID, "create-1", `{"game_id":"chess"}`)
	retry := postWithKey(t, router, "/api/v1/rooms", owner.ID, "create-1", `{"game_id":"chess"}`)
	if first.Code != http.StatusCreated || retry.Code != http.StatusCreated {
		t.Fatalf("got %d then %d, want 201 twice: %s", first.Code, retry.Code, retry.Body.String())
	}
	if retry.Body.String() != first.Body.String() || retry.Header().Get(sharedmw.IdempotencyReplayedHeader) != "true" {
		t.Fatal("the retry must replay the first response")
	}
	if n := len(s.Rooms); n != 1 {
		t.Fatalf("expected 1 room, got %d", n)
	}

	if w := postWithKey(t, router, "/api/v1/rooms", owner.ID, "create-1", `{"game_id":"tictactoe"}`); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("same key, other body: got %d, want 422", w.Code)
	}
	// A join retried with the same key is replayed; a second real join would
	// not answer like the first.
	guest, _ := s.CreatePlayer(context.Background(), "bob")
	var view lobby.RoomView
	if err := json.Unmarshal(first.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	joinBody := `{"code":"` + view.Room.Code + `"}`
	joined := postWithKey(t, router, "/api/v1/rooms/join", guest.ID, "join-1", joinBody)
	rejoin := postWithKey(t, router, "/api/v1/rooms/join", guest.ID, "join-1", joinBody)
	if joined.Code != http.StatusOK || rejoin.Code != http.StatusOK || rejoin.Body.String() != joined.Body.String() ||
		rejoin.Header().Get(sharedmw.IdempotencyReplayedHeader) != "true" {
		t.Fatalf("join: got %d then %d (%s), want the first 200 replayed", joined.Code, rejoin.Code, rejoin.Body.String())
	}

	// A new key is a new request: it reaches the handler instead of a replay.
	if w := postWithKey(t, router, "/api/v1/rooms", owner.ID, "create-2", `{"game_id":"chess"}`); w.Header().Get(sharedmw.IdempotencyReplayedHeader) != "" {
		t.Fatal("a new key must not replay")
	}
}
