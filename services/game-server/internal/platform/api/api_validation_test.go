package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// NewRouter must validate request bodies even when no registry is passed,
// as in TEST_MODE: e2e runs then exercise the same validation as
// production. turn_timeout_secs below the schema minimum (5) is accepted by
// the handler itself, so only the schema can reject it.
func TestNewRouter_ValidatesBodiesWithoutExplicitRegistry(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]any{
		"game_id":           "tictactoe",
		"turn_timeout_secs": 1,
	})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "validation failed") {
		t.Fatalf("expected schema validation 400, got %d: %s", w.Code, w.Body.String())
	}
}
