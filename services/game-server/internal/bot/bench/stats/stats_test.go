package stats

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
)

// simulate plays a balanced round robin from known log-strengths and draw
// parameter, each pair meeting perPair times in each seat order.
func simulate(theta []float64, nu float64, perPair int, seed int64) []Game {
	rng := rand.New(rand.NewSource(seed))
	truth := Fit{Theta: theta, Nu: nu}
	var games []Game
	for i := range theta {
		for j := i + 1; j < len(theta); j++ {
			for k := 0; k < perPair; k++ {
				for _, g := range [2]Game{{A: i, B: j}, {A: j, B: i}} {
					w, d, _ := truth.Probabilities(g.A, g.B)
					switch r := rng.Float64(); {
					case r < w:
						g.Score = 1
					case r < w+d:
						g.Score = 0.5
					}
					games = append(games, g)
				}
			}
		}
	}
	return games
}

func TestFitDavidson_RecoversKnownStrengths(t *testing.T) {
	// Elo-like gaps of 0, 150, 300 and 600 from the first player, with
	// about a quarter of even games drawn.
	elo := []float64{0, 150, 300, 600}
	theta := make([]float64, len(elo))
	for i, e := range elo {
		theta[i] = e / EloScale
	}
	games := simulate(theta, 0.7, 2000, 1)
	fit, err := FitDavidson(len(theta), games, FitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := fit.Anchored(0)
	for i := range elo {
		if math.Abs(got[i]-elo[i]) > 25 {
			t.Errorf("player %d: rating %.1f, want %.0f +- 25", i, got[i], elo[i])
		}
	}
	if math.Abs(fit.Nu-0.7) > 0.05 {
		t.Errorf("nu = %.3f, want 0.7 +- 0.05", fit.Nu)
	}
}

// At the maximum likelihood estimate the gradient of the log-likelihood is
// zero: every player's expected points equal its actual points, and the
// expected draws equal the actual draws.
func TestFitDavidson_SatisfiesLikelihoodEquations(t *testing.T) {
	games := []Game{
		{0, 1, 1}, {0, 1, 0.5}, {1, 0, 1}, {1, 2, 1}, {1, 2, 0.5}, {2, 1, 0},
		{0, 2, 1}, {2, 0, 0.5}, {0, 2, 0}, {2, 0, 0.5}, {1, 0, 0.5}, {2, 1, 1},
	}
	fit, err := FitDavidson(3, games, FitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	points := make([]float64, 3)
	expected := make([]float64, 3)
	draws, expDraws := 0.0, 0.0
	for _, g := range games {
		points[g.A] += g.Score
		points[g.B] += 1 - g.Score
		if g.Score == 0.5 {
			draws++
		}
		w, d, l := fit.Probabilities(g.A, g.B)
		expected[g.A] += w + d/2
		expected[g.B] += l + d/2
		expDraws += d
	}
	for i := range points {
		if math.Abs(points[i]-expected[i]) > 1e-6 {
			t.Errorf("player %d: %.6f points, model expects %.6f", i, points[i], expected[i])
		}
	}
	if math.Abs(draws-expDraws) > 1e-6 {
		t.Errorf("%.0f draws, model expects %.6f", draws, expDraws)
	}
}

func TestFitDavidson_NoDrawsIsBradleyTerry(t *testing.T) {
	// Two players, 3 wins to 1: BT gives pi0/pi1 = 3.
	games := []Game{{0, 1, 1}, {0, 1, 1}, {1, 0, 0}, {1, 0, 1}}
	fit, err := FitDavidson(2, games, FitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if fit.Nu != 0 {
		t.Errorf("nu = %v, want 0 without draws", fit.Nu)
	}
	if got := fit.Theta[0] - fit.Theta[1]; math.Abs(got-math.Log(3)) > 1e-8 {
		t.Errorf("log ratio %.6f, want ln 3", got)
	}
}

func TestFitDavidson_PriorKeepsAPerfectScoreFinite(t *testing.T) {
	games := []Game{{0, 1, 1}, {1, 0, 0}, {0, 1, 1}, {1, 0, 0}}
	if _, err := FitDavidson(2, games, FitOptions{}); err == nil {
		t.Fatal("want an error for a player with no points and no prior")
	}
	fit, err := FitDavidson(2, games, FitOptions{PriorGames: 1})
	if err != nil {
		t.Fatal(err)
	}
	// 4.5 points to 0.5: a ratio of 9.
	if got := fit.Theta[0] - fit.Theta[1]; math.Abs(got-math.Log(9)) > 1e-8 {
		t.Errorf("log ratio %.6f, want ln 9", got)
	}
}

func TestFitDavidson_RejectsADisconnectedGraph(t *testing.T) {
	games := []Game{{0, 1, 1}, {1, 0, 1}, {2, 3, 1}, {3, 2, 1}}
	if _, err := FitDavidson(4, games, FitOptions{}); err != ErrNotConnected {
		t.Fatalf("got %v, want ErrNotConnected", err)
	}
}

func TestRate_AnchorsAndCoversTheTruth(t *testing.T) {
	elo := []float64{0, 200, 400}
	theta := make([]float64, len(elo))
	for i, e := range elo {
		theta[i] = e / EloScale
	}
	games := simulate(theta, 0.5, 150, 7)
	r, err := Rate(len(elo), games, RatingOptions{Fit: FitOptions{PriorGames: 1}, Resamples: 300, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	if r.Elo[0] != 0 || r.Low[0] != 0 || r.High[0] != 0 {
		t.Errorf("anchor: %v [%v, %v], want exactly 0", r.Elo[0], r.Low[0], r.High[0])
	}
	for i := 1; i < len(elo); i++ {
		if !(r.Low[i] <= r.Elo[i] && r.Elo[i] <= r.High[i]) {
			t.Errorf("player %d: estimate %.1f outside its interval [%.1f, %.1f]", i, r.Elo[i], r.Low[i], r.High[i])
		}
		if elo[i] < r.Low[i]-30 || elo[i] > r.High[i]+30 {
			t.Errorf("player %d: truth %.0f far outside [%.1f, %.1f]", i, elo[i], r.Low[i], r.High[i])
		}
		if w := r.High[i] - r.Low[i]; w <= 0 || w > 250 {
			t.Errorf("player %d: interval width %.1f, want a positive width under 250", i, w)
		}
	}
	if r.Resamples != 300 {
		t.Errorf("%d resamples succeeded, want 300", r.Resamples)
	}

	again, err := Rate(len(elo), games, RatingOptions{Fit: FitOptions{PriorGames: 1}, Resamples: 300, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r, again) {
		t.Error("Rate is not deterministic for a fixed seed")
	}
}

// A pairing that ended in a sweep still gets an interval of positive width:
// the parametric bootstrap draws from the fit, not from the 100% record.
func TestRate_SweepGetsAWidth(t *testing.T) {
	var games []Game
	for k := 0; k < 6; k++ {
		games = append(games, Game{A: 1, B: 0, Score: 1}, Game{A: 0, B: 1, Score: 0})
	}
	r, err := Rate(2, games, RatingOptions{Fit: FitOptions{PriorGames: 1}, Resamples: 400, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.High[1]-r.Low[1] < 50 {
		t.Errorf("sweep interval [%.1f, %.1f] is too narrow", r.Low[1], r.High[1])
	}
	if r.Elo[1] < r.Low[1]-1e-9 || r.Elo[1] > r.High[1] {
		t.Errorf("estimate %.1f outside its interval [%.1f, %.1f]", r.Elo[1], r.Low[1], r.High[1])
	}
}

func TestFitDavidson_ReportsNonConvergence(t *testing.T) {
	games := []Game{{0, 1, 1}, {1, 0, 1}, {0, 1, 0.5}, {1, 0, 1}}
	if _, err := FitDavidson(2, games, FitOptions{MaxIter: 1}); err != ErrNotConverged {
		t.Fatalf("got %v, want ErrNotConverged", err)
	}
}

func TestQuantile(t *testing.T) {
	xs := []float64{4, 1, 3, 2, 5}
	for _, c := range []struct{ q, want float64 }{{0, 1}, {0.5, 3}, {1, 5}, {0.25, 2}, {0.1, 1.4}} {
		if got := Quantile(xs, c.q); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("Quantile(%v) = %v, want %v", c.q, got, c.want)
		}
	}
	if xs[0] != 4 {
		t.Error("Quantile sorted its input")
	}
}

func TestWilson(t *testing.T) {
	// Reference values for 95%: 0 of 10 -> [0, 0.2775]; 5 of 10 -> [0.2366, 0.7634].
	lo, hi := Wilson(0, 10, 0.95)
	if math.Abs(lo) > 1e-12 || math.Abs(hi-0.2775) > 1e-3 {
		t.Errorf("0/10: [%v, %v]", lo, hi)
	}
	lo, hi = Wilson(5, 10, 0.95)
	if math.Abs(lo-0.2366) > 1e-3 || math.Abs(hi-0.7634) > 1e-3 {
		t.Errorf("5/10: [%v, %v]", lo, hi)
	}
}

func TestMeanInterval(t *testing.T) {
	xs := []float64{10, 12, 14, 16, 18, 20, 22, 24}
	m, lo, hi := MeanInterval(xs, 500, 0.95, 1)
	if m != 17 || !(lo < m && m < hi) || lo < 10 || hi > 24 {
		t.Errorf("mean %v [%v, %v]", m, lo, hi)
	}
}
