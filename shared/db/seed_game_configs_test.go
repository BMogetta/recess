package db_test

import (
	"os"
	"regexp"
	"testing"
)

// gameConfigRow matches one tuple of the game_configs seed:
// ('game', default, min, max, 'penalty').
var gameConfigRow = regexp.MustCompile(`\('([a-z]+)',\s*(\d+),\s*(\d+),\s*(\d+),\s*'([a-z_]+)'\)`)

type gameConfig struct{ def, min, max, penalty string }

func seededGameConfigs(t *testing.T, path string) map[string]gameConfig {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	insert := regexp.MustCompile(`(?s)INSERT INTO game_configs.*?ON CONFLICT`).Find(b)
	if insert == nil {
		t.Fatalf("%s has no game_configs insert", path)
	}
	rows := map[string]gameConfig{}
	for _, m := range gameConfigRow.FindAllStringSubmatch(string(insert), -1) {
		rows[m[1]] = gameConfig{def: m[2], min: m[3], max: m[4], penalty: m[5]}
	}
	return rows
}

// A game without a row falls back to the lose_turn penalty, so a game that
// must end on a missed turn needs its row in both seeds.
func TestSeedGameConfigs(t *testing.T) {
	dev := seededGameConfigs(t, "seeds/dev.sql")
	prod := seededGameConfigs(t, "seeds/prod.sql")

	for id, want := range map[string]gameConfig{
		"tictactoe":   {"30", "10", "120", "lose_game"},
		"borderwatch": {"30", "10", "120", "lose_game"},
	} {
		if got := dev[id]; got != want {
			t.Errorf("dev seed %s = %+v, want %+v", id, got, want)
		}
		if got := prod[id]; got != want {
			t.Errorf("prod seed %s = %+v, want %+v", id, got, want)
		}
	}
	if len(dev) != len(prod) {
		t.Errorf("dev seeds %d game configs, prod seeds %d", len(dev), len(prod))
	}
}
