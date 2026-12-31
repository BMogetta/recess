package main

import (
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
)

var updateFixtures = flag.Bool("update", false, "rewrite testdata/lobby_settings.json")

const lobbySettingsFixture = "testdata/lobby_settings.json"

// The room settings panel translates every setting and option by key. The
// frontend locale test reads this fixture (the settings GET /games serves for
// every game this binary registers) and fails on a setting or option without
// locale strings. A game that adds or changes a setting regenerates it with
// `go test -run TestLobbySettingsFixture . -args -update` in this package and adds
// the locale entries.
func TestLobbySettingsFixture(t *testing.T) {
	got := make(map[string][]engine.LobbySetting)
	for _, g := range games.All() {
		got[g.ID()] = engine.LobbySettingsFor(g)
	}
	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')

	if *updateFixtures {
		if err := os.WriteFile(lobbySettingsFixture, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(lobbySettingsFixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if string(want) != string(data) {
		t.Fatalf("%s is out of date with the games' lobby settings: run go test -run TestLobbySettingsFixture . -args -update in cmd/server and add the locale entries in frontend/src/locales", lobbySettingsFixture)
	}
}
