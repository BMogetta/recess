package stats

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// Unit is a group of games resampled together: a mirrored pair (the same
// deal with seats swapped) is one unit, so the bootstrap keeps the deal
// luck cancellation the pair was played for.
type Unit []Game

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

// Rate fits the Davidson model to every game in strata and bootstraps the
// interval of each anchored strength. Strata are resampled independently
// (each stratum is one pairing of the round robin), with replacement and at
// their own size, so every resample keeps the schedule's balance.
func Rate(n int, strata [][]Unit, opts RatingOptions) (Ratings, error) {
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
	full, err := FitDavidson(n, flatten(strata, nil), opts.Fit)
	if err != nil {
		return Ratings{}, err
	}
	out := Ratings{Elo: full.Anchored(opts.Anchor), Nu: full.Nu}

	rng := rand.New(rand.NewSource(opts.Seed))
	samples := make([][]float64, n)
	for b := 0; b < resamples; b++ {
		pick := make([][]int, len(strata))
		for s, units := range strata {
			pick[s] = make([]int, len(units))
			for k := range units {
				pick[s][k] = rng.Intn(len(units))
			}
		}
		fit, err := FitDavidson(n, flatten(strata, pick), opts.Fit)
		if err != nil {
			// Only possible without a prior (a resample where some player
			// scored nothing); the interval then rests on fewer resamples.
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
	alpha := (1 - level) / 2
	out.Low, out.High = make([]float64, n), make([]float64, n)
	for i := range samples {
		out.Low[i] = Quantile(samples[i], alpha)
		out.High[i] = Quantile(samples[i], 1-alpha)
	}
	return out, nil
}

// flatten returns the games of strata; with pick, the units it names.
func flatten(strata [][]Unit, pick [][]int) []Game {
	var games []Game
	for s, units := range strata {
		if pick == nil {
			for _, u := range units {
				games = append(games, u...)
			}
			continue
		}
		for _, k := range pick[s] {
			games = append(games, units[k]...)
		}
	}
	return games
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

func meanOf(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}
