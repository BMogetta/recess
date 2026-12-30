package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/avatar"
	sharedmw "github.com/recess/shared/middleware"
)

// newSchemaRouter wires the real JSON Schema middleware, so these tests cover
// what the schemas reject as well as the handler checks behind them.
func newSchemaRouter(t *testing.T, st *mockStore) http.Handler {
	t.Helper()
	reg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatalf("schema registry: %v", err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, stubPublisher(), noopAuth, reg, nil)
}

func specBody(s avatar.Spec) map[string]any {
	opts := map[string]any{}
	for k, v := range s.Options {
		opts[k] = v
	}
	return map[string]any{"version": s.Version, "style": s.Style, "options": opts}
}

func TestUpsertProfile_IdentityFields(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile", playerID)

	for name, router := range map[string]http.Handler{"handler": newTestRouter(st), "schema": newSchemaRouter(t, st)} {
		t.Run(name, func(t *testing.T) {
			rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, map[string]any{
				"display_name":  "  Bruno  ",
				"pronouns":      "he/him",
				"bio":           "Line one\nline two",
				"favorite_game": "borderwatch",
				"banner_color":  "success",
				"country":       "",
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			resp := decodeResponse[store.PlayerProfile](t, rec)
			if resp.DisplayName == nil || *resp.DisplayName != "Bruno" {
				t.Fatalf("display name not trimmed and stored: %v", resp.DisplayName)
			}
			if resp.Country != nil {
				t.Fatalf("empty country should clear the field, got %q", *resp.Country)
			}
			if resp.FavoriteGame == nil || *resp.FavoriteGame != "borderwatch" {
				t.Fatalf("favorite game not stored: %v", resp.FavoriteGame)
			}
			if err := avatar.Validate(resp.Avatar); err != nil {
				t.Fatalf("profile must carry a valid avatar: %v", err)
			}
		})
	}
}

func TestUpsertProfile_RejectsInvalidFields(t *testing.T) {
	cases := map[string]map[string]any{
		"display name too long":  {"display_name": strings.Repeat("a", maxDisplayNameLen+1)},
		"pronouns too long":      {"pronouns": strings.Repeat("a", maxPronounsLen+1)},
		"bio too long":           {"bio": strings.Repeat("é", maxBioLen+1)},
		"control char in name":   {"display_name": "a\u0007b"},
		"newline in pronouns":    {"pronouns": "she\nher"},
		"bidi override in name":  {"display_name": "abc\u202Edef"},
		"zero-width in name":     {"display_name": "a\u200Bb"},
		"unknown game":           {"favorite_game": "chess"},
		"banner outside palette": {"banner_color": "ff0000"},
		"malformed title":        {"title": "First Win!"},
		"bad country":            {"country": "arg"},
	}
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile", playerID)
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			// Both layers reject on their own: the schema middleware and the
			// handler checks behind it.
			for layer, router := range map[string]http.Handler{"handler": newTestRouter(newMockStore()), "schema": newSchemaRouter(t, newMockStore())} {
				rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, body)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("%s: expected 400, got %d: %s", layer, rec.Code, rec.Body.String())
				}
			}
		})
	}
}

func TestUpsertProfile_SchemaRejectsUnknownField(t *testing.T) {
	playerID := uuid.New()
	router := newSchemaRouter(t, newMockStore())
	rec := putJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/profile", playerID), playerID, sharedmw.RolePlayer,
		map[string]any{"settings": map[string]any{"theme": "dark"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpsertProfile_TitleMustBeUnlocked(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile", playerID)

	// In progress (tier 0) does not count as unlocked.
	if _, err := st.UpsertAchievement(context.Background(), playerID, "games_played", 0, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertAchievement(context.Background(), playerID, "first_win", 1, 1); err != nil {
		t.Fatal(err)
	}

	for _, title := range []string{"games_played", "never_earned"} {
		rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, map[string]any{"title": title})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("title %q: expected 422, got %d: %s", title, rec.Code, rec.Body.String())
		}
	}

	rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, map[string]any{"title": "first_win"})
	if rec.Code != http.StatusOK {
		t.Fatalf("unlocked title: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if resp := decodeResponse[store.PlayerProfile](t, rec); resp.Title == nil || *resp.Title != "first_win" {
		t.Fatalf("title not stored: %v", resp.Title)
	}
}

func TestUpdateAvatar(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile/avatar", playerID)
	spec := avatar.Default("someone-else")

	for name, router := range map[string]http.Handler{"handler": newTestRouter(st), "schema": newSchemaRouter(t, st)} {
		t.Run(name, func(t *testing.T) {
			rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, specBody(spec))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			resp := decodeResponse[store.PlayerProfile](t, rec)
			if resp.Avatar.Options["hair"] != spec.Options["hair"] {
				t.Fatalf("avatar not stored")
			}
		})
	}
}

func TestUpdateAvatar_RejectsInvalidSpecs(t *testing.T) {
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile/avatar", playerID)

	mutations := map[string]func(b map[string]any){
		"svg injection in a colour": func(b map[string]any) {
			b["options"].(map[string]any)["hairColor"] = `000000"/><script>alert(1)</script>`
		},
		"unknown variant":  func(b map[string]any) { b["options"].(map[string]any)["eyes"] = "variant99" },
		"unknown option":   func(b map[string]any) { b["options"].(map[string]any)["accessories"] = "variant01" },
		"missing option":   func(b map[string]any) { delete(b["options"].(map[string]any), "mouth") },
		"other style":      func(b map[string]any) { b["style"] = "avataaars" },
		"future version":   func(b map[string]any) { b["version"] = 2 },
		"non-string value": func(b map[string]any) { b["options"].(map[string]any)["head"] = 3 },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			for layer, router := range map[string]http.Handler{"handler": newTestRouter(newMockStore()), "schema": newSchemaRouter(t, newMockStore())} {
				body := specBody(avatar.Default(playerID.String()))
				mutate(body)
				rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, body)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("%s: expected 400, got %d: %s", layer, rec.Code, rec.Body.String())
				}
			}
		})
	}
}

func TestUpdateAvatar_Forbidden(t *testing.T) {
	router := newTestRouter(newMockStore())
	caller, target := uuid.New(), uuid.New()
	rec := putJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/profile/avatar", target), caller, sharedmw.RolePlayer,
		specBody(avatar.Default(caller.String())))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}
