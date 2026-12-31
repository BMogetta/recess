package report

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/bot/strength"
)

func TestStrength_TakesBuiltInProfilesOfTheLatestRun(t *testing.T) {
	old := headToHead("aaaaaaaaaa", 1, 200)
	latest := headToHead("bbbbbbbbbb", 2, 250)
	latest.Configurations = append(latest.Configurations,
		// A built-in profile as it is defined today.
		bench.Configuration{Name: "easy", Kind: bench.KindBot, Group: "easy", Profile: "easy",
			Effective: &bench.Effective{Iterations: 100, Determinizations: 10, ExplorationC: 1.41, Aggressiveness: 0.5, RiskAversion: 0.5,
				Temperature: 0.05, Forgetting: 0.5, TiltSensitivity: 0.5}},
		// A profile whose definition changed since the run.
		bench.Configuration{Name: "hard", Kind: bench.KindBot, Group: "hard", Profile: "hard",
			Effective: &bench.Effective{Iterations: 1, Determinizations: 1, ExplorationC: 1}},
		// A built-in profile played with a temperature it does not have.
		bench.Configuration{Name: "medium", Kind: bench.KindBot, Group: "medium", Profile: "medium",
			Effective: &bench.Effective{Iterations: 500, Determinizations: 10, ExplorationC: 1.41, Aggressiveness: 0.5, RiskAversion: 0.5, Temperature: 0.1}},
	)
	latest.Ratings = append(latest.Ratings,
		bench.Rating{Name: "easy", Rating: 612.4, Low: 500.6, High: 720},
		bench.Rating{Name: "hard", Rating: 900, Low: 800, High: 1000},
		bench.Rating{Name: "medium", Rating: 700, Low: 600, High: 800},
	)
	latest.Model.Anchor = bench.AnchorRandom
	coop := bench.Result{Game: "containmentprotocol", Configurations: []bench.Configuration{{Name: "policy", Kind: bench.KindBot}}}

	got := Strength(map[string][]Run{
		"tictactoe":           {{File: "tictactoe/old.json", Result: old}, {File: "tictactoe/new.json", Result: latest}},
		"containmentprotocol": {{File: "containmentprotocol/x.json", Result: coop}},
	})

	if len(got.Games) != 1 {
		t.Fatalf("games %v, want only tictactoe", got.Games)
	}
	g := got.Games["tictactoe"]
	if g.Run != "tictactoe/new.json" || g.Commit != "bbbbbbbbbb" {
		t.Errorf("run %s commit %s, want the latest run", g.Run, g.Commit)
	}
	// The budget sweep (b@...) overrides parameters, and neither the stale
	// hard profile nor medium with a temperature describes the bot: only
	// easy is a measured profile.
	want := map[string]strength.Measure{"easy": {Rating: 612, Low: 501, High: 720}}
	if len(g.Profiles) != 1 || g.Profiles["easy"] != want["easy"] {
		t.Errorf("profiles %v, want %v", g.Profiles, want)
	}
}

// The committed strength file is what the committed results produce: it is
// generated, never edited, and regenerated with every new baseline.
func TestStrength_CommittedFileMatchesResults(t *testing.T) {
	runs, err := Load(filepath.Join("..", "..", "..", "..", "..", "..", "benchmarks", "bots"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := strength.Encode(Strength(runs))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join("..", "..", "strength", strength.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("internal/bot/strength/measured.json is out of date: run `go run ./cmd/botbench report` from services/game-server")
	}
}
