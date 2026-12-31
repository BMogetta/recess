package stats

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// Ratings are anchored strengths with percentile bootstrap intervals.
type Ratings struct {
	Elo, Low, High []float64
	Nu             float64
	// Resamples is how many bootstrap fits succeeded.
	Resamples int
}

// RatingOptions tunes Rate.
type RatingOptions struct {
	Fit FitOptions
	// Anchor is the player pinned at 0.
	Anchor int
	// Resamples is the number of bootstrap resamples; zero means 1000.
	Resamples int
	// Level is the interval's coverage; zero means 0.95.
	Level float64
	// Seed drives the resampling.
	Seed int64
}

// Rate fits the Davidson model to games and bootstraps the interval of each
// anchored strength.
//
// The bootstrap is parametric: each resample replays the same schedule
// (every game between the same two players) with outcomes drawn from the
// fitted model, then refits. Resampling the observed games instead would
// give a pairing that ended 6-0 a zero-width interval, since every resample
// of it is 6-0 again; drawing from the fit, whose win probability stays
// below 1, shows how much such a sweep could vary.
func Rate(n int, games []Game, opts RatingOptions) (Ratings, error) {
	resamples := opts.Resamples
	if resamples == 0 {
		resamples = 1000
	}
	level := opts.Level
	if level == 0 {
		level = 0.95
	}
	if opts.Anchor < 0 || opts.Anchor >= n {
		return Ratings{}, errors.New("stats: anchor out of range")
	}
	full, err := FitDavidson(n, games, opts.Fit)
	if err != nil {
		return Ratings{}, err
	}
	out := Ratings{Elo: full.Anchored(opts.Anchor), Nu: full.Nu}

	type probs struct{ win, draw float64 }
	model := make([]probs, len(games))
	for k, g := range games {
		w, d, _ := full.Probabilities(g.A, g.B)
		model[k] = probs{w, d}
	}
	rng := rand.New(rand.NewSource(opts.Seed))
	samples := make([][]float64, n)
	sim := make([]Game, len(games))
	for b := 0; b < resamples; b++ {
		for k, g := range games {
			sim[k] = Game{A: g.A, B: g.B}
			switch r := rng.Float64(); {
			case r < model[k].win:
				sim[k].Score = 1
			case r < model[k].win+model[k].draw:
				sim[k].Score = 0.5
			}
		}
		fit, err := FitDavidson(n, sim, opts.Fit)
		if err != nil {
			// A resample where some player scored nothing (possible only
			// without a prior) or a fit that did not converge: the interval
			// rests on fewer resamples.
			continue
		}
		for i, e := range fit.Anchored(opts.Anchor) {
			samples[i] = append(samples[i], e)
		}
		out.Resamples++
	}
	if out.Resamples < resamples/2 {
		return Ratings{}, fmt.Errorf("stats: only %d of %d bootstrap fits succeeded", out.Resamples, resamples)
	}
	// Median-centred percentile intervals: [q(a/2) - s, q(1-a/2) - s] with
	// s = median - estimate. Refitting simulated data with the prior shrinks
	// it a second time, so the bootstrap distribution sits closer to the
	// anchor than the estimate, by the most for ratings built on sweeps;
	// plain percentiles then exclude the estimate itself, and reflecting
	// them (the basic interval) overshoots the other way. Shifting the
	// distribution so its median is the estimate removes that bias and keeps
	// its spread and skew.
	alpha := (1 - level) / 2
	out.Low, out.High = make([]float64, n), make([]float64, n)
	for i := range samples {
		shift := Quantile(samples[i], 0.5) - out.Elo[i]
		out.Low[i] = Quantile(samples[i], alpha) - shift
		out.High[i] = Quantile(samples[i], 1-alpha) - shift
	}
	return out, nil
}

// Quantile returns the q-quantile of xs by linear interpolation between
// order statistics (type 7 of Hyndman and Fan). xs is not modified.
func Quantile(xs []float64, q float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	h := q * float64(len(s)-1)
	lo := int(math.Floor(h))
	if lo >= len(s)-1 {
		return s[len(s)-1]
	}
	return s[lo] + (h-float64(lo))*(s[lo+1]-s[lo])
}

// Wilson returns the Wilson score interval for successes out of n at the
// given two-sided level. Unlike the normal approximation interval it
// stays inside [0, 1] and is not degenerate at 0 or n successes.
func Wilson(successes, n int, level float64) (low, high float64) {
	if n == 0 {
		return 0, 1
	}
	z := normalQuantile(1 - (1-level)/2)
	p := float64(successes) / float64(n)
	nf := float64(n)
	den := 1 + z*z/nf
	centre := (p + z*z/(2*nf)) / den
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / den
	return math.Max(0, centre-half), math.Min(1, centre+half)
}

// normalQuantile inverts the standard normal CDF by bisection on math.Erf.
func normalQuantile(p float64) float64 {
	lo, hi := -10.0, 10.0
	for range 200 {
		mid := (lo + hi) / 2
		if 0.5*(1+math.Erf(mid/math.Sqrt2)) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// MeanInterval returns the mean of xs and its percentile bootstrap interval.
func MeanInterval(xs []float64, resamples int, level float64, seed int64) (mean, low, high float64) {
	if len(xs) == 0 {
		return math.NaN(), math.NaN(), math.NaN()
	}
	mean = meanOf(xs)
	rng := rand.New(rand.NewSource(seed))
	means := make([]float64, resamples)
	for b := range means {
		sum := 0.0
		for range xs {
			sum += xs[rng.Intn(len(xs))]
		}
		means[b] = sum / float64(len(xs))
	}
	alpha := (1 - level) / 2
	return mean, Quantile(means, alpha), Quantile(means, 1-alpha)
}

// ClusterMeanInterval returns the mean of every value in clusters and its
// percentile bootstrap interval, resampling whole clusters. Values from one
// cluster (the decisions of one game) are correlated, so resampling them one
// by one would understate the spread. Empty clusters are ignored.
func ClusterMeanInterval(clusters [][]float64, resamples int, level float64, seed int64) (mean, low, high float64) {
	var kept [][]float64
	var all []float64
	for _, c := range clusters {
		if len(c) > 0 {
			kept = append(kept, c)
			all = append(all, c...)
		}
	}
	if len(all) == 0 {
		return math.NaN(), math.NaN(), math.NaN()
	}
	mean = meanOf(all)
	sums := make([]float64, len(kept))
	for i, c := range kept {
		for _, x := range c {
			sums[i] += x
		}
	}
	rng := rand.New(rand.NewSource(seed))
	means := make([]float64, resamples)
	for b := range means {
		sum, n := 0.0, 0
		for range kept {
			k := rng.Intn(len(kept))
			sum += sums[k]
			n += len(kept[k])
		}
		means[b] = sum / float64(n)
	}
	alpha := (1 - level) / 2
	return mean, Quantile(means, alpha), Quantile(means, 1-alpha)
}

func meanOf(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}
