package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

func TestGetPlayerSettings_Defaults(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/settings", player)

	rec := getJSONAs(t, router, path, player, sharedmw.RolePlayer)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	settings := decodeResponse[store.PlayerSettings](t, rec)
	if settings.PlayerID != player {
		t.Fatalf("expected player_id=%s, got %s", player, settings.PlayerID)
	}
}

func TestUpsertAndGetPlayerSettings(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/settings", player)

	// Upsert custom settings.
	theme := "parchment"
	rec := putJSONAs(t, router, path, player, sharedmw.RolePlayer, store.PlayerSettingMap{
		Theme: &theme,
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on upsert, got %d: %s", rec.Code, rec.Body.String())
	}

	// Read back.
	rec = getJSONAs(t, router, path, player, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on get, got %d: %s", rec.Code, rec.Body.String())
	}

	settings := decodeResponse[store.PlayerSettings](t, rec)
	if settings.Settings.Theme == nil || *settings.Settings.Theme != "parchment" {
		t.Fatalf("expected theme=parchment, got %v", settings.Settings.Theme)
	}
}

// The upsert route validates against shared/schemas, so each preference key
// only accepts the values its enum, pattern or length allows.
func TestUpsertPlayerSettings_ValidatesPreferenceValues(t *testing.T) {
	reg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatalf("NewSchemaRegistry: %v", err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(newMockStore(), stubPublisher(), noopAuth, reg, nil)
	player := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/settings", player)

	put := func(body string) int {
		req := httptest.NewRequest(http.MethodPut, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req = withAuth(req, player, sharedmw.RolePlayer)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	valid := `{"font_family":"opendyslexic","accent":"teal","density":"compact",` +
		`"high_contrast":true,"color_vision":"tritanopia","animation_speed":"none",` +
		`"dnd_enabled":true,"dnd_start":"23:30","dnd_end":"07:00",` +
		`"time_zone":"America/Argentina/Buenos_Aires","allow_game_invites":"friends_only",` +
		`"friends_entry":"header","hand_card_size":"large","table_style":"felt","table_perspective":"tilted",` +
		`"cursor_style":"ink",` +
		`"hand_sort":{"borderwatch":"suit","centralyard":"type","rootaccess":"value"},` +
		`"emoji_skin_tone":"medium-dark"}`
	if code := put(valid); code != http.StatusOK {
		t.Fatalf("valid preferences: got %d, want 200", code)
	}
	for _, tone := range []string{"default", "light", "medium-light", "medium", "medium-dark", "dark"} {
		if code := put(fmt.Sprintf(`{"emoji_skin_tone":%q}`, tone)); code != http.StatusOK {
			t.Errorf("emoji_skin_tone %q: got %d, want 200", tone, code)
		}
	}
	for _, cursor := range []string{"system", "clean", "ink", "tabletop"} {
		if code := put(fmt.Sprintf(`{"cursor_style":%q}`, cursor)); code != http.StatusOK {
			t.Errorf("cursor_style %q: got %d, want 200", cursor, code)
		}
	}
	for _, profile := range []string{"classic", "tabletop", "minimal", "retro", "off"} {
		if code := put(fmt.Sprintf(`{"ui_sound_profile":%q}`, profile)); code != http.StatusOK {
			t.Errorf("ui_sound_profile %q: got %d, want 200", profile, code)
		}
	}
	for _, music := range []string{"tavern", "lounge", "retro", "nature", "off"} {
		if code := put(fmt.Sprintf(`{"lobby_music":%q}`, music)); code != http.StatusOK {
			t.Errorf("lobby_music %q: got %d, want 200", music, code)
		}
	}
	for _, body := range []string{
		`{"game_settings":{"rootaccess":{"play_without_confirmation":true}}}`,
		`{"game_settings":{"rootaccess":{}}}`,
		`{"game_settings":{}}`,
	} {
		if code := put(body); code != http.StatusOK {
			t.Errorf("%s: got %d, want 200", body, code)
		}
	}
	if code := put(`{"time_zone":""}`); code != http.StatusOK {
		t.Fatalf("empty time zone (device zone): got %d, want 200", code)
	}
	hotkeys := `{"hotkeys":{"global.chat":"Mod+M","hand.card1":"Q","borderwatch.pass":null},` +
		`"single_key_shortcuts":false}`
	if code := put(hotkeys); code != http.StatusOK {
		t.Fatalf("hotkeys: got %d, want 200", code)
	}
	if code := put(`{"hotkeys":{}}`); code != http.StatusOK {
		t.Fatalf("empty hotkeys (all defaults): got %d, want 200", code)
	}

	for _, body := range []string{
		`{"font_family":"comic-sans"}`,
		`{"accent":"#ff0000"}`,
		`{"density":"spacious"}`,
		`{"high_contrast":"yes"}`,
		`{"color_vision":"achromatopsia"}`,
		`{"animation_speed":"slow"}`,
		`{"dnd_start":"24:00"}`,
		`{"dnd_end":"7:00"}`,
		`{"time_zone":"../etc/passwd"}`,
		`{"allow_game_invites":"nobody"}`,
		`{"friends_entry":"sidebar"}`,
		`{"friends_entry":true}`,
		`{"hand_card_size":"huge"}`,
		`{"hand_card_size":1.2}`,
		`{"table_perspective":"isometric"}`,
		`{"table_perspective":true}`,
		`{"hand_sort":{"borderwatch":"random"}}`,
		`{"hand_sort":{"borderwatch":"manual"}}`,
		`{"hand_sort":{"Border Watch":"value"}}`,
		`{"hand_sort":"value"}`,
		`{"game_settings":{"rootaccess":{"play_without_confirmation":"yes"}}}`,
		`{"game_settings":{"rootaccess":{"unknown_key":true}}}`,
		`{"game_settings":{"unknowngame":{"x":true}}}`,
		`{"game_settings":{"Root Access":{}}}`,
		`{"game_settings":true}`,
		`{"table_style":"wood"}`,
		`{"table_style":false}`,
		`{"cursor_style":"crosshair"}`,
		`{"cursor_style":"System"}`,
		`{"cursor_style":1}`,
		`{"emoji_skin_tone":"tan"}`,
		`{"emoji_skin_tone":"1F3FD"}`,
		`{"emoji_skin_tone":3}`,
		`{"hotkeys":[]}`,
		`{"hotkeys":{"global.chat":3}}`,
		`{"hotkeys":{"global.chat":""}}`,
		`{"hotkeys":{"Global.Chat":"M"}}`,
		`{"hotkeys":{"chat":"M"}}`,
		`{"hotkeys":{"global.chat":"` + strings.Repeat("M", 65) + `"}}`,
		`{"single_key_shortcuts":"no"}`,
		`{"ui_sound_profile":"loud"}`,
		`{"ui_sound_profile":"quiet"}`,
		`{"ui_sound_profile":true}`,
		`{"lobby_music":"disco"}`,
		`{"lobby_music":"Tavern"}`,
		`{"lobby_music":false}`,
	} {
		if code := put(body); code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", body, code)
		}
	}
}
