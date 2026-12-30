package rating

import (
	"math"

	"github.com/recess/shared/platform/mathutil"
)

// ---------------------------------------------------------------------------
// Multi-team generalised Elo engine
// ---------------------------------------------------------------------------
//
// # Problem statement
//
// Classic Elo is defined for two-player (or two-team) zero-sum games. We
// need a rating system that handles:
//   - 1v1, 2v2, 3v3, 4v4, 5v5 (two teams of varying size)
//   - Free-for-all / multi-team: 2v2v2v2, 1v1v1v1, FFA solo, etc.
//   - Draws at any placement tier
//
// # Generalisation via pairwise decomposition
//
// An N-team match is decomposed into C(N,2) = N*(N-1)/2 virtual
// head-to-head pairings. Standard Elo is applied to each pair.
//
// For each ordered pair of teams (A, B):
//
//  1. Expected score of A vs B:
//
//     E_AB = 1 / (1 + 10^((MMR_B - MMR_A) / Scale))       ... (1)
//
//     where Scale = 400 by default (logistic sigmoid).
//
//  2. Actual score of A vs B based on placements:
//
//     S_AB = 1.0   if rank_A < rank_B    (A finished higher)
//     S_AB = 0.5   if rank_A == rank_B   (draw / tie)
//     S_AB = 0.0   if rank_A > rank_B    (A finished lower)
//
//  3. Per-pairing Elo delta for team A (before K):
//
//     Δ_AB = S_AB - E_AB                                   ... (2)
//
//  4. Normalised aggregate delta for team A across all opponents:
//
//     Δ_A = (1 / (N-1)) * Σ_{B ≠ A} Δ_AB                 ... (3)
//
//     The 1/(N-1) factor keeps rating changes comparable in magnitude
//     regardless of the number of teams. Without it an 8-team FFA would
//     produce ~7× larger swings than a 1v1.
//
//  5. Per-player rating update:
//
//     surprise   = max_A |Δ_A|   (one value for the whole match)
//     K_i        = DynamicK(player_i, surprise)
//     MMR_i     += K_i * Δ_A
//     Display_i += ConvergenceRate * (MMR_i - Display_i)   ... (4)
//
//  6. Streaks use the team's mean actual score S_A = (1/(N-1)) * Σ S_AB:
//     S_A > 0.5 is a win, S_A < 0.5 a loss, and S_A = 0.5 a draw, which
//     resets both streaks. In 1v1 this is the plain win / loss / draw; in
//     an FFA where one player wins and the rest tie for last, every other
//     player takes a loss.
//
// # Properties
//
//   - Conservation: when every player in the match has the same K (same
//     games_played, or both calibrating, or both at 200+ games, and no
//     streak bonus) and every team has the same size, the sum of all MMR
//     changes is zero. Different K values (a calibrating player against a
//     veteran, a streak bonus) or uneven team sizes make a match
//     non-zero-sum by design.
//   - 1v1 consistency: when N=2 the formula collapses to standard Elo.
//   - Ordering-awareness: finishing 1st out of 8 rewards more than 4th.

// Engine is the stateless entry point for processing match results.
type Engine struct {
	Cfg Config
}

// NewEngine creates an Engine with the given configuration.
func NewEngine(cfg Config) *Engine {
	return &Engine{Cfg: cfg}
}

// NewDefaultEngine creates an Engine with DefaultConfig.
func NewDefaultEngine() *Engine {
	return NewEngine(DefaultConfig())
}

// ProcessMatch applies rating changes for every player in the match.
// It mutates the Player values in-place and returns a map from player ID
// to the MMR delta applied.
func (e *Engine) ProcessMatch(result *MatchResult) (map[string]float64, error) {
	if err := result.Validate(); err != nil {
		return nil, err
	}

	n := len(result.Placements)
	deltas := make(map[string]float64)

	// --- Step 1: compute per-team aggregate Elo delta ---
	teamDeltas := make([]float64, n)
	teamScores := make([]float64, n)
	for i := 0; i < n; i++ {
		sumDelta := 0.0
		sumActual := 0.0
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			mmrA := result.Placements[i].Team.EffectiveMMR()
			mmrB := result.Placements[j].Team.EffectiveMMR()

			expected := mathutil.Sigmoid(mmrA-mmrB, e.Cfg.EloScale) // E_AB  eq(1)
			actual := actualScore(result.Placements[i].Rank, result.Placements[j].Rank)

			sumDelta += actual - expected // Δ_AB  eq(2)
			sumActual += actual
		}
		teamDeltas[i] = sumDelta / float64(n-1) // eq(3)
		teamScores[i] = sumActual / float64(n-1)
	}

	// One surprise factor for the whole match. A per-team |Δ_A| would give
	// the lone winner of an FFA a bigger multiplier than the tied losers
	// and mint MMR every game. In a two-team match both teams have the same
	// |Δ_A|, so this equals the per-team value.
	surpriseFactor := 0.0
	for _, d := range teamDeltas {
		surpriseFactor = math.Max(surpriseFactor, math.Abs(d))
	}

	// --- Step 2: apply per-player updates ---
	for i, pl := range result.Placements {
		delta := teamDeltas[i]

		for _, p := range pl.Team.Players {
			k := DynamicK(e.Cfg, p, surpriseFactor)
			mmrChange := k * delta

			p.MMR += mmrChange
			p.GamesPlayed++

			// Converge display toward hidden MMR — eq(4).
			p.DisplayRating += e.Cfg.DisplayConvergenceRate * (p.MMR - p.DisplayRating)

			// Streaks follow the placement, not the MMR delta: a draw
			// against a stronger player raises MMR but is not a win.
			switch {
			case teamScores[i] > 0.5:
				p.WinStreak++
				p.LossStreak = 0
			case teamScores[i] < 0.5:
				p.LossStreak++
				p.WinStreak = 0
			default:
				p.WinStreak = 0
				p.LossStreak = 0
			}

			deltas[p.ID] = mmrChange
		}
	}

	return deltas, nil
}

// actualScore returns S_AB: the score of team A against team B given their
// respective placements (lower rank = better finish).
//
//	rank_A < rank_B  →  1.0  (A won)
//	rank_A == rank_B →  0.5  (draw)
//	rank_A > rank_B  →  0.0  (A lost)
func actualScore(rankA, rankB int) float64 {
	if rankA < rankB {
		return 1.0
	}
	if rankA == rankB {
		return 0.5
	}
	return 0.0
}
