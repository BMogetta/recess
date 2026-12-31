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

// A surrender in a session against the game (a cooperative game or a solo
// run) is a forfeit outcome, but the session is neither a win nor a loss, so
// it must keep the win streak. A forfeit at a competitive table still resets
// it.
func TestWinStreak_SurrenderAgainstTheGameKeepsStreak(t *testing.T) {
	def, ok := achievements.Get("win_streak")
	if !ok {
		t.Fatal("win_streak not registered")
	}
	cur := achievements.Progress{Tier: 1, Progress: 4}
	team := &events.TeamResult{Outcome: "defeat", MaxScore: 25}
	keep := map[string]events.GameSessionFinished{
		"cooperative": {GameID: "containmentprotocol", Cooperative: true, Team: team},
		"solo":        {GameID: "solo", Cooperative: true, Solo: true, Team: team},
	}
	for name, evt := range keep {
		got, changed := achievements.ComputeNewProgress(def, cur, evt, events.OutcomeForfeit)
		if got != 4 || changed {
			t.Errorf("%s surrender: progress %d changed %v, want 4 false", name, got, changed)
		}
	}

	table := events.GameSessionFinished{GameID: "tictactoe", EndedBy: "forfeit"}
	if got, changed := achievements.ComputeNewProgress(def, cur, table, events.OutcomeForfeit); got != 0 || !changed {
		t.Errorf("table surrender: progress %d changed %v, want 0 true", got, changed)
	}
}

// A solo run counts as played and never as a win.
func TestSoloOutcome_CountsAsPlayedOnly(t *testing.T) {
	evt := events.GameSessionFinished{GameID: "solo", Cooperative: true, Solo: true,
		Team: &events.TeamResult{Outcome: "victory", Score: 30, MaxScore: 30}}
	cur := achievements.Progress{Tier: 1, Progress: 4}
	for key, want := range map[string]int{"games_played": 5, "games_won": 4, "win_streak": 4} {
		def, _ := achievements.Get(key)
		if got, _ := achievements.ComputeNewProgress(def, cur, evt, events.OutcomeCooperative); got != want {
			t.Errorf("%s: progress %d, want %d", key, got, want)
		}
	}
}
