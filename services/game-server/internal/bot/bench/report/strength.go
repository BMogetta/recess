package report

import (
	"math"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/bot/strength"
)

// Strength builds the measured strength file from the latest run of every
// rated game: each built-in profile that ran as itself (no parameter
// overrides) with the settings it has today, and its rating relative to the
// random anchor. Cooperative games are not rated and are left out, as is a
// profile whose definition changed since the run.
func Strength(runs map[string][]Run) strength.File {
	f := strength.File{Note: strength.Note, Anchor: bench.AnchorRandom, Games: map[string]strength.Game{}}
	for game, rs := range runs {
		if len(rs) == 0 {
			continue
		}
		run := rs[len(rs)-1]
		r := run.Result
		if len(r.Ratings) == 0 || r.Model.Anchor != bench.AnchorRandom {
			continue
		}
		ratings := make(map[string]bench.Rating, len(r.Ratings))
		for _, rt := range r.Ratings {
			ratings[rt.Name] = rt
		}
		profiles := map[string]strength.Measure{}
		for _, c := range r.Configurations {
			if c.Kind != bench.KindBot || len(c.Params) > 0 || !current(c) {
				continue
			}
			if _, dup := profiles[c.Profile]; dup {
				continue
			}
			rt, ok := ratings[c.Name]
			if !ok {
				continue
			}
			profiles[c.Profile] = strength.Measure{Rating: math.Round(rt.Rating), Low: math.Round(rt.Low), High: math.Round(rt.High)}
		}
		if len(profiles) == 0 {
			continue
		}
		f.Games[game] = strength.Game{Run: run.File, Commit: r.Commit, Profiles: profiles}
	}
	return f
}

// current reports whether c played with its profile's search and personality
// settings of today (the fields Effective records). Engine or adapter changes
// since the run are not detected; the run's commit is recorded per game.
func current(c bench.Configuration) bool {
	p, ok := bot.Profiles[c.Profile]
	if !ok || c.Effective == nil {
		return false
	}
	e := c.Effective
	return e.Iterations == p.Iterations && e.Determinizations == p.Determinizations &&
		e.ExplorationC == p.ExplorationC && e.Aggressiveness == p.Aggressiveness && e.RiskAversion == p.RiskAversion &&
		e.Temperature == p.Temperature && e.StyleMargin == p.StyleMargin &&
		e.Forgetting == p.Forgetting && e.TiltSensitivity == p.TiltSensitivity
}
