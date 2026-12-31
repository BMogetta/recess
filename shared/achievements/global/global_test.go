package global_test

import (
	"testing"

	"github.com/recess/shared/achievements"
	_ "github.com/recess/shared/achievements/global"
	"github.com/recess/shared/events"
)

// TestInit_RegistersAllGlobals locks in the set of game-agnostic achievements
// shipped from init(). Adding or removing a global here should be intentional
// and cross-referenced with the frontend locale files.
func TestInit_RegistersAllGlobals(t *testing.T) {
	want := []string{"games_played", "games_won", "win_streak", "first_draw"}
	for _, key := range want {
		if _, ok := achievements.Get(key); !ok {
			t.Errorf("expected %q to be registered", key)
		}
	}

	// Globals are the entries with empty GameID.
	globals := achievements.ForGame("")
	got := make(map[string]bool, len(globals))
	for _, d := range globals {
		got[d.Key] = true
	}
	for _, key := range want {
		if !got[key] {
			t.Errorf("ForGame(\"\") missing %q", key)
		}
	}
}

// A cooperative session counts as played but is neither a win nor a loss:
// it must not add to games_won and must not reset a win streak.
func TestCooperativeOutcome_CountsAsPlayedOnly(t *testing.T) {
	evt := events.GameSessionFinished{GameID: "containmentprotocol", Cooperative: true}
	cur := achievements.Progress{Tier: 1, Progress: 4}
	cases := map[string]struct {
		progress int
		changed  bool
	}{
		"games_played": {5, true},
		"games_won":    {4, false},
		"win_streak":   {4, false},
		"first_draw":   {4, false},
	}
	for key, want := range cases {
		def, ok := achievements.Get(key)
		if !ok {
			t.Fatalf("%s not registered", key)
		}
		got, changed := achievements.ComputeNewProgress(def, cur, evt, events.OutcomeCooperative)
		if got != want.progress || changed != want.changed {
			t.Errorf("%s: progress %d changed %v, want %d %v", key, got, changed, want.progress, want.changed)
		}
	}
}
