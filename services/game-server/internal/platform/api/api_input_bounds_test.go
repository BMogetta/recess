package api_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/platform/api"
)

func TestCreateRoom_TurnTimeoutBounds(t *testing.T) {
	router, s := newTestRouter(t)

	for _, tc := range []struct {
		secs int64
		want int
	}{
		{secs: 600, want: http.StatusCreated},
		{secs: 601, want: http.StatusBadRequest},
		{secs: 100000, want: http.StatusBadRequest},
		{secs: 1 << 40, want: http.StatusBadRequest},
	} {
		t.Run(fmt.Sprint(tc.secs), func(t *testing.T) {
			// A new owner per case: a player may own one waiting room.
			owner, _ := s.CreatePlayer(context.Background(), "owner-"+fmt.Sprint(tc.secs))
			w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]any{
				"game_id":           "chess",
				"turn_timeout_secs": tc.secs,
			})
			if w.Code != tc.want {
				t.Fatalf("turn_timeout_secs=%d: got %d, want %d: %s", tc.secs, w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestMove_PayloadBounds(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")
	path := "/api/v1/sessions/" + uuid.NewString() + "/move"

	// A body within the limit reaches the handler: the session does not
	// exist, so it answers 404.
	w := postJSONAs(t, router, path, player.ID, "player", map[string]any{
		"payload": map[string]any{"cell": 4},
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("small move: got %d, want 404: %s", w.Code, w.Body.String())
	}

	// A body above MaxMoveBodyBytes is refused before the handler.
	w = postJSONAs(t, router, path, player.ID, "player", map[string]any{
		"payload": map[string]any{"cell": 4, "note": strings.Repeat("x", api.MaxMoveBodyBytes)},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("oversized move: got %d, want 400: %s", w.Code, w.Body.String())
	}

	// A payload with more keys than any game uses is refused by the schema.
	many := make(map[string]any, 17)
	for i := range 17 {
		many[fmt.Sprintf("k%d", i)] = i
	}
	w = postJSONAs(t, router, path, player.ID, "player", map[string]any{"payload": many})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("move with 17 keys: got %d, want 400: %s", w.Code, w.Body.String())
	}
}
