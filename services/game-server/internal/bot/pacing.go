package bot

import (
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/recess/shared/config"
)

// Pacing is how long a bot takes over a move when a human plays in the
// session: the move lands a uniform random time in [Min, Max] after the
// bot's turn starts, search time included, so people can follow it. A
// session where every player is a bot is never paced. The zero value turns
// pacing off.
type Pacing struct {
	Min time.Duration
	Max time.Duration
}

// DefaultPacing is the pacing of a bot playing against a human.
var DefaultPacing = Pacing{Min: 5 * time.Second, Max: 10 * time.Second}

// PacingDeadlineMargin is how long before its turn deadline a paced move
// lands at the latest. It covers the move's own write (or, for bot-runner,
// its HTTP round trip) and clock skew between hosts, so pacing never makes a
// bot lose its turn to the timer.
const PacingDeadlineMargin = 2 * time.Second

// Environment variables that override DefaultPacing (Go durations). The
// e2e stack sets a short range so specs against bots stay fast.
const (
	EnvMoveDelayMin = "BOT_MOVE_DELAY_MIN"
	EnvMoveDelayMax = "BOT_MOVE_DELAY_MAX"
)

// LoadPacing reads the pacing from BOT_MOVE_DELAY_MIN and
// BOT_MOVE_DELAY_MAX, each defaulting to DefaultPacing. A range whose
// maximum is below its minimum is logged and replaced by DefaultPacing.
func LoadPacing() Pacing {
	p := Pacing{
		Min: config.EnvDuration(EnvMoveDelayMin, DefaultPacing.Min),
		Max: config.EnvDuration(EnvMoveDelayMax, DefaultPacing.Max),
	}
	if p.Max < p.Min {
		slog.Warn("bot move delay range is inverted, using default",
			"min", p.Min, "max", p.Max, "default_min", DefaultPacing.Min, "default_max", DefaultPacing.Max)
		return DefaultPacing
	}
	return p
}

// Delay draws the time from the start of a bot's turn to its move: uniform
// in [Min, Max] when humanPresent, zero otherwise.
func (p Pacing) Delay(humanPresent bool) time.Duration {
	return p.delay(humanPresent, rand.Int64N)
}

// delay is Delay with the random source injected; draw returns a uniform
// value in [0, n).
func (p Pacing) delay(humanPresent bool, draw func(n int64) int64) time.Duration {
	if !humanPresent || p.Max <= 0 {
		return 0
	}
	low := max(p.Min, 0)
	if p.Max <= low {
		return low
	}
	return low + time.Duration(draw(int64(p.Max-low)+1))
}

// PaceWait is how long to hold a decided move at now so it lands delay
// after turnStart, but no later than PacingDeadlineMargin before deadline.
// A zero deadline means the turn has no timer. The result is never
// negative: a move already late goes at once.
func PaceWait(turnStart time.Time, delay time.Duration, deadline, now time.Time) time.Duration {
	land := turnStart.Add(delay)
	if !deadline.IsZero() {
		if latest := deadline.Add(-PacingDeadlineMargin); land.After(latest) {
			land = latest
		}
	}
	return max(land.Sub(now), 0)
}
