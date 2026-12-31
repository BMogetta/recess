package engine

import "testing"

func TestDefaultLobbySettings_HasExpectedKeys(t *testing.T) {
	settings := DefaultLobbySettings()

	expectedKeys := []string{
		"room_visibility",
		"allow_spectators",
		"first_mover_policy",
		"first_mover_seat",
		"rematch_first_mover_policy",
	}

	if len(settings) != len(expectedKeys) {
		t.Fatalf("expected %d default settings, got %d", len(expectedKeys), len(settings))
	}

	for i, s := range settings {
		if s.Key != expectedKeys[i] {
			t.Errorf("settings[%d].Key = %q, want %q", i, s.Key, expectedKeys[i])
		}
		if s.Label == "" {
			t.Errorf("settings[%d] (%s) has empty label", i, s.Key)
		}
		if s.Default == "" {
			t.Errorf("settings[%d] (%s) has empty default", i, s.Key)
		}
	}
}

func TestDefaultLobbySettings_SelectTypesHaveOptions(t *testing.T) {
	for _, s := range DefaultLobbySettings() {
		if s.Type == SettingTypeSelect && len(s.Options) == 0 {
			t.Errorf("select setting %q has no options", s.Key)
		}
	}
}

func TestDefaultLobbySettings_IntTypeHasMinMax(t *testing.T) {
	for _, s := range DefaultLobbySettings() {
		if s.Type == SettingTypeInt {
			if s.Min == nil {
				t.Errorf("int setting %q has no Min", s.Key)
			}
		}
	}
}

func TestIntPtr(t *testing.T) {
	got := intPtr(42)
	if got == nil || *got != 42 {
		t.Errorf("intPtr(42) = %v, want pointer to 42", got)
	}
}

// settingsGame satisfies Game through the embedded nil interface; only the
// LobbySettingsProvider method is ever called on it.
type settingsGame struct {
	Game
	settings []LobbySetting
}

func (g settingsGame) LobbySettings() []LobbySetting { return g.settings }

type plainGame struct{ Game }

func TestLobbySettingsFor_WithoutProviderReturnsDefaults(t *testing.T) {
	got := LobbySettingsFor(plainGame{})
	if len(got) != len(DefaultLobbySettings()) {
		t.Fatalf("got %d settings, want the %d defaults", len(got), len(DefaultLobbySettings()))
	}
}

func TestLobbySettingsFor_GameSettingsOverrideAndAppend(t *testing.T) {
	g := settingsGame{settings: []LobbySetting{
		{Key: "variant", Label: "Mode", Type: SettingTypeSelect, Default: "a"},
		{Key: "allow_spectators", Label: "Watchers", Type: SettingTypeSelect, Default: "yes"},
	}}
	got := LobbySettingsFor(g)

	defaults := DefaultLobbySettings()
	if len(got) != len(defaults)+1 {
		t.Fatalf("got %d settings, want %d", len(got), len(defaults)+1)
	}
	for i, d := range defaults {
		if got[i].Key != d.Key {
			t.Fatalf("settings[%d].Key = %q, want %q (defaults keep their order)", i, got[i].Key, d.Key)
		}
		if d.Key == "allow_spectators" && got[i].Label != "Watchers" {
			t.Errorf("allow_spectators label = %q, want the game's override", got[i].Label)
		}
	}
	if last := got[len(got)-1]; last.Key != "variant" {
		t.Errorf("last setting = %q, want the game's own setting appended", last.Key)
	}
}
