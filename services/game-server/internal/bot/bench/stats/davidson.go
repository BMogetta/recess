// Package stats holds the benchmark's statistics as pure functions: the
// Bradley-Terry model with draws (Davidson, 1970), bootstrap confidence
// intervals, anchoring on an Elo-like scale and proportion intervals.
package stats

import (
	"errors"
	"math"
)

// Game is one head-to-head result between players A and B (indices into
// the player list). Score is A's result: 1 win, 0.5 draw, 0 loss.
type Game struct {
	A, B  int
	Score float64
}

// FitOptions tunes Fit.
type FitOptions struct {
	// PriorGames adds this many virtual games to every pair that played,
	// split evenly as wins for each side. It keeps strengths finite when a
	// player wins or loses every game (the maximum likelihood estimate is
	// then infinite) and shrinks small samples toward equality. The virtual
	// games are decisive, so they also shrink the draw parameter toward 0
	// by about PriorGames/(games+PriorGames) per pair; a split that added
	// virtual draws would invent draws in games that cannot end drawn.
	// Zero disables it.
	PriorGames float64
	// Tolerance on the change of every log-strength between iterations;
	// zero means 1e-10.
	Tolerance float64
	// MaxIter caps the iterations; zero means 100000.
	MaxIter int
}

// Fit is a fitted Davidson model.
type Fit struct {
	// Theta holds each player's log-strength, centred on a mean of 0.
	Theta []float64
	// Nu is the draw parameter: P(draw) = nu*sqrt(pi_i*pi_j)/D_ij.
	Nu         float64
	Iterations int
}

// ErrNotConverged is returned when the iteration cap is reached before the
// tolerance: the strengths would not be the maximum likelihood estimate.
var ErrNotConverged = errors.New("stats: the fit did not converge")

// ErrNotConnected is returned when some player cannot be compared with the
// others through played games: their relative strength is not identified.
var ErrNotConnected = errors.New("stats: the comparison graph is not connected")

// FitDavidson fits the Davidson model to games by maximum likelihood. With
// strengths pi_i = exp(theta_i) and draw parameter nu:
//
//	P(i beats j) = pi_i / D_ij
//	P(draw)      = nu*sqrt(pi_i*pi_j) / D_ij
//	D_ij         = pi_i + pi_j + nu*sqrt(pi_i*pi_j)
//
// With nu = 0 (no draws) it is plain Bradley-Terry. It uses Davidson's
// fixed-point iteration, whose fixed point is where the likelihood
// gradient is zero:
//
//	pi_i <- (W_i + D_i/2) / sum_j n_ij*(1 + nu/2*sqrt(pi_j/pi_i)) / D_ij
//	nu   <- D / sum_{i<j} n_ij*sqrt(pi_i*pi_j) / D_ij
//
// where W_i counts i's wins, D_i its draws, D all draws and n_ij the games
// between i and j.
func FitDavidson(n int, games []Game, opts FitOptions) (Fit, error) {
	if n < 2 {
		return Fit{}, errors.New("stats: need at least two players")
	}
	tol := opts.Tolerance
	if tol == 0 {
		tol = 1e-10
	}
	maxIter := opts.MaxIter
	if maxIter == 0 {
		maxIter = 100000
	}

	// wins[i][j]: i's wins over j; draws[i][j]: draws between them.
	wins := square(n)
	draws := square(n)
	totalDraws := 0.0
	for _, g := range games {
		if g.A == g.B || g.A < 0 || g.B < 0 || g.A >= n || g.B >= n {
			return Fit{}, errors.New("stats: game with an invalid player index")
		}
		switch g.Score {
		case 1:
			wins[g.A][g.B]++
		case 0:
			wins[g.B][g.A]++
		case 0.5:
			draws[g.A][g.B]++
			draws[g.B][g.A]++
			totalDraws++
		default:
			return Fit{}, errors.New("stats: score must be 0, 0.5 or 1")
		}
	}
	games2 := square(n) // n_ij including the prior
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i != j {
				games2[i][j] = wins[i][j] + wins[j][i] + draws[i][j]
			}
		}
	}
	if opts.PriorGames > 0 {
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				if games2[i][j] > 0 {
					wins[i][j] += opts.PriorGames / 2
					games2[i][j] += opts.PriorGames
				}
			}
		}
	}
	if !connected(games2) {
		return Fit{}, ErrNotConnected
	}

	// score[i] = W_i + D_i/2, the numerator of the update.
	score := make([]float64, n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			score[i] += wins[i][j] + draws[i][j]/2
		}
	}

	pi := make([]float64, n)
	for i := range pi {
		pi[i] = 1
	}
	nu := 0.0
	if totalDraws > 0 {
		nu = 1
	}
	fit := Fit{}
	converged := false
	for it := 1; it <= maxIter; it++ {
		fit.Iterations = it
		next := make([]float64, n)
		for i := 0; i < n; i++ {
			den := 0.0
			for j := 0; j < n; j++ {
				if games2[i][j] == 0 {
					continue
				}
				s := math.Sqrt(pi[i] * pi[j])
				den += games2[i][j] * (1 + nu/2*math.Sqrt(pi[j]/pi[i])) / (pi[i] + pi[j] + nu*s)
			}
			next[i] = score[i] / den
			if next[i] <= 0 || math.IsNaN(next[i]) {
				// A player with no points at all and no prior: its
				// strength is zero, the estimate is not finite.
				return Fit{}, errors.New("stats: a player scored no points; set PriorGames")
			}
		}
		normalize(next)
		nextNu := nu
		if totalDraws > 0 {
			den := 0.0
			for i := 0; i < n; i++ {
				for j := i + 1; j < n; j++ {
					if games2[i][j] == 0 {
						continue
					}
					s := math.Sqrt(next[i] * next[j])
					den += games2[i][j] * s / (next[i] + next[j] + nu*s)
				}
			}
			nextNu = totalDraws / den
		}
		delta := math.Abs(nextNu - nu)
		for i := range pi {
			delta = math.Max(delta, math.Abs(math.Log(next[i])-math.Log(pi[i])))
		}
		pi, nu = next, nextNu
		if delta < tol {
			converged = true
			break
		}
	}
	if !converged {
		return Fit{}, ErrNotConverged
	}
	fit.Theta = make([]float64, n)
	for i, p := range pi {
		fit.Theta[i] = math.Log(p)
	}
	fit.Nu = nu
	return fit, nil
}

// Probabilities returns the model's win, draw and loss probabilities for i
// against j.
func (f Fit) Probabilities(i, j int) (win, draw, loss float64) {
	pi, pj := math.Exp(f.Theta[i]), math.Exp(f.Theta[j])
	s := f.Nu * math.Sqrt(pi*pj)
	d := pi + pj + s
	return pi / d, s / d, pj / d
}

// EloScale converts a log-strength difference to Elo-like points: a gap of
// 400 means the stronger side is ten times as strong (wins 10 of 11
// decisive games).
const EloScale = 400 / math.Ln10

// Anchored returns the fit's strengths on the Elo-like scale with player
// anchor at 0.
func (f Fit) Anchored(anchor int) []float64 {
	out := make([]float64, len(f.Theta))
	for i, t := range f.Theta {
		out[i] = (t - f.Theta[anchor]) * EloScale
	}
	return out
}

// normalize scales pi to a geometric mean of 1, so theta has mean 0; the
// model only identifies ratios.
func normalize(pi []float64) {
	sum := 0.0
	for _, p := range pi {
		sum += math.Log(p)
	}
	g := math.Exp(sum / float64(len(pi)))
	for i := range pi {
		pi[i] /= g
	}
}

func square(n int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	return m
}

func connected(games [][]float64) bool {
	seen := make([]bool, len(games))
	stack := []int{0}
	seen[0] = true
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for j, g := range games[i] {
			if g > 0 && !seen[j] {
				seen[j] = true
				stack = append(stack, j)
			}
		}
	}
	for _, s := range seen {
		if !s {
			return false
		}
	}
	return true
}
