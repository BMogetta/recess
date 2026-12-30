package rating_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/recess/shared/domain/rating"
)

// Property tests over randomised matches. The seed is fixed so a failure
// reproduces; bump iterations locally to search harder.
const propIterations = 2000

func randomPlayer(r *rand.Rand, id string) *rating.Player {
	p := rating.NewPlayer(id)
	p.MMR = 800 + r.Float64()*1600
	p.DisplayRating = 800 + r.Float64()*1600
	p.GamesPlayed = r.IntN(400)
	if r.IntN(2) == 0 {
		p.WinStreak = r.IntN(10)
	} else {
		p.LossStreak = r.IntN(10)
	}
	return p
}

func soloPlacement(p *rating.Player, rank int) rating.Placement {
	return rating.Placement{Team: &rating.Team{Players: []*rating.Player{p}}, Rank: rank}
}

// A sanity ceiling, not a tight bound: KMax, full streak bonus and the
// upset multiplier at its cap, times |Δ_A| <= 1. The factors cannot all
// peak together, so this mainly catches NaN and runaway values.
func maxChange(cfg rating.Config) float64 {
	return cfg.KMax * cfg.StreakMultiplierMax * 2
}

func TestProperty_SoleWinnerGainsSoleLoserLoses(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	e := rating.NewDefaultEngine()
	for it := 0; it < propIterations; it++ {
		n := 2 + r.IntN(4) // 2..5 players, the Root Access range
		players := make([]*rating.Player, n)
		placements := make([]rating.Placement, n)
		for i := range players {
			players[i] = randomPlayer(r, fmt.Sprintf("p%d", i))
			// Player 0 wins alone, player n-1 finishes last alone, the
			// rest share a middle rank (or random ranks in between).
			rank := 2 + r.IntN(max(1, n-2))
			switch i {
			case 0:
				rank = 1
			case n - 1:
				rank = n + 1
			}
			placements[i] = soloPlacement(players[i], rank)
		}
		deltas, err := e.ProcessMatch(&rating.MatchResult{Placements: placements})
		if err != nil {
			t.Fatalf("ProcessMatch: %v", err)
		}
		if deltas["p0"] <= 0 {
			t.Fatalf("iteration %d: sole winner lost MMR: %v", it, deltas)
		}
		if deltas[fmt.Sprintf("p%d", n-1)] >= 0 {
			t.Fatalf("iteration %d: sole last place gained MMR: %v", it, deltas)
		}
	}
}

func TestProperty_ChangesAreBounded(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	e := rating.NewDefaultEngine()
	limit := maxChange(e.Cfg)
	for it := 0; it < propIterations; it++ {
		n := 2 + r.IntN(4)
		placements := make([]rating.Placement, n)
		for i := range placements {
			placements[i] = soloPlacement(randomPlayer(r, fmt.Sprintf("p%d", i)), 1+r.IntN(n))
		}
		deltas, err := e.ProcessMatch(&rating.MatchResult{Placements: placements})
		if err != nil {
			t.Fatalf("ProcessMatch: %v", err)
		}
		for id, d := range deltas {
			if math.IsNaN(d) || math.Abs(d) > limit {
				t.Fatalf("iteration %d: %s changed by %.4f, limit %.1f", it, id, d, limit)
			}
		}
	}
}

// With equal K for everyone (same games played, no streak) and solo teams,
// every match is zero-sum, for any ratings and any placement pattern.
func TestProperty_ZeroSumWithEqualK(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	e := rating.NewDefaultEngine()
	for it := 0; it < propIterations; it++ {
		n := 2 + r.IntN(4)
		games := r.IntN(400)
		placements := make([]rating.Placement, n)
		for i := range placements {
			p := rating.NewPlayer(fmt.Sprintf("p%d", i))
			p.MMR = 800 + r.Float64()*1600
			p.GamesPlayed = games
			placements[i] = soloPlacement(p, 1+r.IntN(n))
		}
		deltas, err := e.ProcessMatch(&rating.MatchResult{Placements: placements})
		if err != nil {
			t.Fatalf("ProcessMatch: %v", err)
		}
		sum := 0.0
		for _, d := range deltas {
			sum += d
		}
		if math.Abs(sum) > 1e-9 {
			t.Fatalf("iteration %d: sum of deltas %.6f, want 0 (%v)", it, sum, deltas)
		}
	}
}

// In 1v1 with equal K, the two changes are exact opposites, and beating a
// stronger opponent pays at least as much as beating a weaker one.
func TestProperty_1v1SymmetricAndUpsetAware(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	e := rating.NewDefaultEngine()
	gain := func(mmrA, mmrB float64, games int) (float64, float64) {
		a, b := newPair(mmrA, mmrB)
		a.GamesPlayed, b.GamesPlayed = games, games
		d, err := play1v1(e, a, b, 1, 2)
		if err != nil {
			t.Fatalf("ProcessMatch: %v", err)
		}
		return d["a"], d["b"]
	}
	for it := 0; it < propIterations; it++ {
		games := r.IntN(400)
		mmrA := 800 + r.Float64()*1600
		lo := 800 + r.Float64()*1600
		hi := lo + r.Float64()*400

		da, db := gain(mmrA, lo, games)
		if math.Abs(da+db) > 1e-9 {
			t.Fatalf("iteration %d: 1v1 not symmetric: %.6f vs %.6f", it, da, db)
		}
		vsStrong, _ := gain(mmrA, hi, games)
		if vsStrong+1e-9 < da {
			t.Fatalf("iteration %d: beating %.0f paid %.4f, beating %.0f paid %.4f", it, hi, vsStrong, lo, da)
		}
	}
}

// A draw at equal ratings changes nothing for any table size.
func TestProperty_EqualRatingDrawIsNeutral(t *testing.T) {
	e := rating.NewDefaultEngine()
	for n := 2; n <= 5; n++ {
		placements := make([]rating.Placement, n)
		for i := range placements {
			placements[i] = soloPlacement(rating.NewPlayer(fmt.Sprintf("p%d", i)), 1)
		}
		deltas, err := e.ProcessMatch(&rating.MatchResult{Placements: placements})
		if err != nil {
			t.Fatalf("ProcessMatch: %v", err)
		}
		for id, d := range deltas {
			if math.Abs(d) > eps {
				t.Errorf("n=%d: %s changed by %.6f on an equal draw", n, id, d)
			}
		}
	}
}

// DisplayRating moves toward the new MMR and never overshoots it.
func TestProperty_DisplayRatingConvergesWithoutOvershoot(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	e := rating.NewDefaultEngine()
	for it := 0; it < propIterations; it++ {
		a, b := randomPlayer(r, "a"), randomPlayer(r, "b")
		before := a.DisplayRating
		if _, err := play1v1(e, a, b, 1+r.IntN(2), 1+r.IntN(2)); err != nil {
			t.Fatalf("ProcessMatch: %v", err)
		}
		lo, hi := math.Min(before, a.MMR), math.Max(before, a.MMR)
		if a.DisplayRating < lo-eps || a.DisplayRating > hi+eps {
			t.Fatalf("iteration %d: display %.4f outside [%.4f, %.4f]", it, a.DisplayRating, lo, hi)
		}
	}
}
