package sim

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/recess/shared/domain/rating"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func fixedClock() func() time.Time {
	t := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return func() time.Time { return t }
}

func TestParseFlagsDefaults(t *testing.T) {
	cfg, err := ParseFlags(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		NumPlayers:      200,
		TrueSkillMean:   1500,
		TrueSkillStdDev: 300,
		NumMatches:      10000,
		PlayersPerTeam:  1,
		TeamsPerMatch:   2,
		NoiseFactor:     150,
		Seed:            0,
		Verbose:         false,
	}
	if cfg != want {
		t.Errorf("defaults %+v, want %+v", cfg, want)
	}
	if cfg != DefaultConfig() {
		t.Errorf("defaults %+v differ from DefaultConfig", cfg)
	}
}

func TestParseFlagsOverrides(t *testing.T) {
	cfg, err := ParseFlags([]string{
		"-players", "12", "-matches", "34", "-team-size", "2", "-teams", "4",
		"-noise", "99.5", "-seed", "7", "-verbose",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultConfig()
	want.NumPlayers, want.NumMatches, want.PlayersPerTeam, want.TeamsPerMatch = 12, 34, 2, 4
	want.NoiseFactor, want.Seed, want.Verbose = 99.5, 7, true
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	var out bytes.Buffer
	if _, err := ParseFlags([]string{"-h"}, &out); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: %v, want flag.ErrHelp", err)
	}
	if !strings.Contains(out.String(), "-team-size") {
		t.Errorf("usage does not list the flags:\n%s", out.String())
	}
	if _, err := ParseFlags([]string{"-players", "many"}, io.Discard); err == nil {
		t.Error("bad value: no error")
	}
	if _, err := ParseFlags([]string{"-nope"}, io.Discard); err == nil {
		t.Error("unknown flag: no error")
	}
}

// TestMainGolden pins the whole output of a seeded run with a fixed clock,
// verbose progress and a multi-team header included. Regenerate with
// go test ./cmd/simulate/internal/sim -update.
func TestMainGolden(t *testing.T) {
	cases := map[string][]string{
		"duel":       {"-seed", "42", "-players", "40", "-matches", "1000", "-verbose"},
		"four-teams": {"-seed", "7", "-players", "40", "-matches", "600", "-team-size", "2", "-teams", "4"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := ParseFlags(args, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			Main(cfg, &out, fixedClock())
			path := filepath.Join("testdata", name+".golden")
			if *update {
				if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if out.String() != string(want) {
				t.Errorf("output differs from %s:\n%s", path, out.String())
			}
		})
	}
}

func TestRunInvariants(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NumPlayers, cfg.NumMatches, cfg.Seed = 40, 250, 3
	var progress bytes.Buffer
	r := Run(cfg, &progress, fixedClock())
	if r.MatchesPlayed != cfg.NumMatches {
		t.Errorf("played %d, want %d", r.MatchesPlayed, cfg.NumMatches)
	}
	if len(r.ConvergenceByGame) != 2 {
		t.Errorf("convergence samples %d, want 2", len(r.ConvergenceByGame))
	}
	if progress.Len() != 0 {
		t.Errorf("progress without -verbose: %q", progress.String())
	}
	for q, w := range r.WinRateByQuartile {
		if w < 0 || w > 1 {
			t.Errorf("Q%d win rate %v", q+1, w)
		}
	}
	if r.MedianMMRError > r.MaxMMRError || r.Elapsed != 0 {
		t.Errorf("report %+v", r)
	}
	if again := Run(cfg, io.Discard, fixedClock()); !reflect.DeepEqual(r, again) {
		t.Error("the same seed and clock gave another report")
	}
}

func TestRunRandomSeed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NumPlayers, cfg.NumMatches = 8, 10
	if r := Run(cfg, io.Discard, time.Now); r.MatchesPlayed != 10 {
		t.Errorf("played %d", r.MatchesPlayed)
	}
}

func TestRankFromPerformance(t *testing.T) {
	got := rankFromPerformance([]float64{10, 30, 20})
	if want := []int{3, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("ranks %v, want %v", got, want)
	}
}

func TestBuildQuartileMap(t *testing.T) {
	var pool []*simPlayer
	for i, skill := range []float64{500, 100, 900, 300, 700, 800, 200, 400, 600} {
		p := &simPlayer{trueSkill: skill}
		p.player = rating.NewPlayer(fmt.Sprintf("p%04d", i))
		pool = append(pool, p)
	}
	m := buildQuartileMap(pool)
	// Nine players, quartiles of two: the ninth (strongest) joins Q3.
	want := map[float64]int{100: 0, 200: 0, 300: 1, 400: 1, 500: 2, 600: 2, 700: 3, 800: 3, 900: 3}
	for _, sp := range pool {
		if m[sp.player.ID] != want[sp.trueSkill] {
			t.Errorf("skill %v in Q%d, want Q%d", sp.trueSkill, m[sp.player.ID], want[sp.trueSkill])
		}
	}
	if findSim(pool, "missing") != nil || findSim(pool, pool[2].player.ID) != pool[2] {
		t.Error("findSim")
	}
}
