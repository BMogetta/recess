package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/achievements"
	_ "github.com/recess/shared/achievements/games/tictactoe"
	_ "github.com/recess/shared/achievements/global"
	sharedmw "github.com/recess/shared/middleware"
)

// TestListAchievementDefinitions_ReturnsRegistry verifies the definitions
// endpoint serializes the aggregated Registry — i18n keys only, no English
// text, ComputeProgress closures stripped.
func TestListAchievementDefinitions_ReturnsRegistry(t *testing.T) {
	router := newTestRouter(newMockStore())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/achievements/definitions", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Definitions []struct {
			Key            string `json:"key"`
			NameKey        string `json:"name_key"`
			DescriptionKey string `json:"description_key,omitempty"`
			GameID         string `json:"game_id"`
			Type           string `json:"type"`
			Tiers          []struct {
				Threshold      int    `json:"threshold"`
				NameKey        string `json:"name_key"`
				DescriptionKey string `json:"description_key"`
			} `json:"tiers"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(resp.Definitions) == 0 {
		t.Fatal("expected at least one definition")
	}

	// Every response entry must match what's in the server-side registry by key.
	gotByKey := map[string]struct{}{}
	for _, d := range resp.Definitions {
		gotByKey[d.Key] = struct{}{}
		def, ok := achievements.Get(d.Key)
		if !ok {
			t.Errorf("response carries %q but registry has no such entry", d.Key)
			continue
		}
		if d.NameKey != def.NameKey {
			t.Errorf("%s: name_key=%q want %q", d.Key, d.NameKey, def.NameKey)
		}
		if d.Type != def.Type {
			t.Errorf("%s: type=%q want %q", d.Key, d.Type, def.Type)
		}
		if d.GameID != def.GameID {
			t.Errorf("%s: game_id=%q want %q", d.Key, d.GameID, def.GameID)
		}
		if len(d.Tiers) != len(def.Tiers) {
			t.Errorf("%s: got %d tiers, want %d", d.Key, len(d.Tiers), len(def.Tiers))
		}
	}

	// Every registered key must appear in the response — no filtering / drift.
	for _, def := range achievements.All() {
		if _, ok := gotByKey[def.Key]; !ok {
			t.Errorf("response missing %q from registry", def.Key)
		}
	}
}

// TestAchievementDefinitions_PublicRoute verifies the catalog is served
// without auth while per-player achievements stay behind the auth middleware.
func TestAchievementDefinitions_PublicRoute(t *testing.T) {
	denyAll := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		})
	}
	router := NewRouter(newMockStore(), stubPublisher(), denyAll, nil, nil)

	cases := []struct {
		path string
		want int
	}{
		{"/api/v1/achievements/definitions", http.StatusOK},
		{"/api/v1/players/00000000-0000-0000-0000-000000000001/achievements", http.StatusUnauthorized},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("GET %s: got %d, want %d", tc.path, w.Code, tc.want)
		}
	}
}

// TestAchievementResponses_MatchSchema validates the real handler responses
// against the JSON Schemas the frontend's generated Zod schemas come from, so
// a drift between the two fails here instead of as a SchemaError in the UI.
func TestAchievementResponses_MatchSchema(t *testing.T) {
	reg, err := sharedmw.NewContractSchemaRegistry()
	if err != nil {
		t.Fatalf("NewContractSchemaRegistry: %v", err)
	}

	st := newMockStore()
	withRows := uuid.New()
	if _, err := st.UpsertAchievement(context.Background(), withRows, "first_win", 1, 1); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		path   string
		schema string
	}{
		{"player without achievements", "/api/v1/players/" + uuid.NewString() + "/achievements", "list_achievements.response"},
		{"player with achievements", "/api/v1/players/" + withRows.String() + "/achievements", "list_achievements.response"},
		{"definitions", "/api/v1/achievements/definitions", "list_achievement_definitions.response"},
	}
	router := newTestRouter(st)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := getJSONAs(t, router, tc.path, withRows, sharedmw.RolePlayer)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			if err := reg.ValidateJSON(tc.schema, rec.Body.Bytes()); err != nil {
				t.Errorf("response does not match %s: %v\nbody: %s", tc.schema, err, rec.Body.String())
			}
		})
	}
}
