package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/schemas"
)

// Every id in defs/game_id.json is accepted as a favourite game, through the
// handler rules and through the schema middleware. The list is embedded at
// build time, so a deployed user-service only learns a new game once it is
// released after the schema changes, which the PR release scope check
// enforces.
func TestFavoriteGameAcceptsEveryGameID(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/game_id.json")
	if err != nil {
		t.Fatalf("read game_id schema: %v", err)
	}
	var doc struct {
		Enum []string `json:"enum"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Enum) == 0 {
		t.Fatalf("game_id schema has no enum: %v", err)
	}
	st := newMockStore()
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile", playerID)
	for name, router := range map[string]http.Handler{"handler": newTestRouter(st), "schema": newSchemaRouter(t, st)} {
		for _, id := range doc.Enum {
			t.Run(name+"/"+id, func(t *testing.T) {
				rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, map[string]any{"favorite_game": id})
				if rec.Code != http.StatusOK {
					t.Fatalf("favorite_game %q: expected 200, got %d: %s", id, rec.Code, rec.Body.String())
				}
			})
		}
	}
}
