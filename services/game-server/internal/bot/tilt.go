package bot

import (
	"math"
	"sync"
)

const (
	// TiltMaxTemperature caps what tilt adds to the move temperature, in
	// expected-result points. With tilt alone at the cap (a profile
	// Temperature of 0), a move 5 points below the best is still picked
	// about a third as often as the best and one 20 points below about 2%
	// as often, so a tilted bot plays worse but never at random.
	TiltMaxTemperature = 0.05

	// TiltFullDrop is the fall in the bot's own win estimate, summed over
	// moves, that takes a bot of sensitivity 1 from calm to fully tilted.
	// An equal rise takes it back, whatever the sensitivity.
	TiltFullDrop = 0.3

	// TiltNoise is the smallest change of the win estimate that moves tilt.
	// Root values carry a few points of search noise; ignoring smaller
	// changes keeps that noise from piling up. The estimate is compared
	// with the one that last moved tilt, not with the previous decision,
	// so a steady slide of small drops still adds up once it passes it.
	TiltNoise = 0.02

	// TiltMinVisits is the fewest visits the search's most visited root
	// move needs for its value to count as a win estimate. A search cut
	// short by its deadline can leave a handful of visits, a value of
	// nearly 0 or 1 that says nothing about the game.
	TiltMinVisits = 16

	// tiltCalm snaps a level this close to 0 to 0, so float residue of a
	// full recovery does not leave a bot sampling at a temperature of
	// 1e-18 instead of playing its best move.
	tiltCalm = 1e-9
)

// Tilt is one bot's tilt in one session: a level in [0, 1] that rises when
// the bot's own win estimate drops (by the drop times its TiltSensitivity,
// over TiltFullDrop), falls when the estimate improves (by the rise over
// TiltFullDrop) and adds level * TiltMaxTemperature to the temperature of
// its final move choice. Changes are measured from the estimate that last
// moved the level (see TiltNoise). The zero value is calm and unbound.
// It is safe for concurrent use.
type Tilt struct {
	mu      sync.Mutex
	session string
	level   float64
	anchor  float64 // the estimate that last moved the level
	seen    bool
}

// Bind ties the tilt to a session. Binding to another session than the
// current one starts over calm, so tilt never carries from one game into
// the next; binding to the same session keeps it.
func (t *Tilt) Bind(session string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if session != t.session {
		t.session, t.level, t.anchor, t.seen = session, 0, 0, false
	}
}

// Observe records the bot's win estimate (in [0, 1]) at a decision and
// updates the level from the change since the previous one. Sensitivity 0
// (or a nil Tilt) leaves the level at 0.
func (t *Tilt) Observe(estimate, sensitivity float64) {
	if t == nil || sensitivity <= 0 {
		return
	}
	sensitivity = math.Min(sensitivity, 1)
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.seen {
		t.anchor, t.seen = estimate, true
		return
	}
	d := estimate - t.anchor
	switch {
	case d <= -TiltNoise:
		t.level = math.Min(1, t.level-sensitivity*d/TiltFullDrop)
	case d >= TiltNoise:
		if t.level -= d / TiltFullDrop; t.level < tiltCalm {
			t.level = 0
		}
	default:
		return
	}
	t.anchor = estimate
}

// Level returns the tilt level in [0, 1]; 0 for a nil Tilt.
func (t *Tilt) Level() float64 {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.level
}

// Temperature returns what tilt adds to the move temperature, at most
// TiltMaxTemperature.
func (t *Tilt) Temperature() float64 {
	return t.Level() * TiltMaxTemperature
}
