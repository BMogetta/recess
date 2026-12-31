package bot_test

import (
	"context"
	"math"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

const tiltEps = 1e-12

func observeAll(t *bot.Tilt, sensitivity float64, estimates ...float64) {
	for _, e := range estimates {
		t.Observe(e, sensitivity)
	}
}

func TestTilt_RisesOnDropsAndDecaysOnImprovements(t *testing.T) {
	var tl bot.Tilt
	observeAll(&tl, 0.5, 0.6, 0.45)
	// A 15-point drop at sensitivity 0.5: 0.5 * 0.15 / TiltFullDrop.
	want := 0.5 * 0.15 / bot.TiltFullDrop
	if got := tl.Level(); math.Abs(got-want) > tiltEps {
		t.Fatalf("after a drop: level %v, want %v", got, want)
	}

	// Drops add up.
	tl.Observe(0.30, 0.5)
	want += 0.5 * 0.15 / bot.TiltFullDrop
	if got := tl.Level(); math.Abs(got-want) > tiltEps {
		t.Fatalf("after a second drop: level %v, want %v", got, want)
	}

	// An improvement takes off its size over TiltFullDrop, whatever the
	// sensitivity.
	tl.Observe(0.36, 0.5)
	want -= 0.06 / bot.TiltFullDrop
	if got := tl.Level(); math.Abs(got-want) > tiltEps {
		t.Fatalf("after an improvement: level %v, want %v", got, want)
	}

	// A large improvement brings it back to calm, never below.
	tl.Observe(0.9, 0.5)
	if got := tl.Level(); got != 0 {
		t.Fatalf("after a large improvement: level %v, want 0", got)
	}
}

func TestTilt_IgnoresNoise(t *testing.T) {
	var tl bot.Tilt
	observeAll(&tl, 1, 0.5, 0.5-bot.TiltNoise/2, 0.5, 0.5-bot.TiltNoise/2)
	if got := tl.Level(); got != 0 {
		t.Fatalf("changes below TiltNoise moved the level to %v", got)
	}
}

// A steady slide of drops each under TiltNoise still adds up: changes are
// measured from the estimate that last moved the level.
func TestTilt_SlideAddsUp(t *testing.T) {
	var tl bot.Tilt
	for e := 0.9; e > 0.3; e -= bot.TiltNoise / 2 {
		tl.Observe(e, 1)
	}
	if got := tl.Level(); got < 0.5 {
		t.Fatalf("a slide from 0.9 to 0.3 left the level at %v", got)
	}
}

// A full recovery, in any number of steps, is exactly calm: no float
// residue keeps a temperature above 0.
func TestTilt_FullRecoveryIsExactlyCalm(t *testing.T) {
	for _, s := range []float64{0.1, 0.3, 0.7, 1} {
		var tl bot.Tilt
		observeAll(&tl, s, 0.7, 0.7-0.37*s*0.9, 0.7-0.37*s*0.9+0.11*s, 0.7-0.37*s*0.9+0.37*s*0.9)
		if got := tl.Level(); got != 0 {
			t.Fatalf("sensitivity %v: level %v after a full recovery, want exactly 0", s, got)
		}
	}
}

func TestTilt_CapHolds(t *testing.T) {
	var tl bot.Tilt
	// A bot falling from a sure win to a sure loss, again and again, at
	// the highest sensitivity and above it.
	for range 20 {
		observeAll(&tl, 3, 1, 0)
	}
	if got := tl.Level(); got != 1 {
		t.Fatalf("level %v, want the cap 1", got)
	}
	if got := tl.Temperature(); got != bot.TiltMaxTemperature {
		t.Fatalf("temperature %v, want TiltMaxTemperature %v", got, bot.TiltMaxTemperature)
	}
}

func TestTilt_SensitivityZeroNeverTilts(t *testing.T) {
	var tl bot.Tilt
	for range 10 {
		observeAll(&tl, 0, 1, 0)
	}
	if got := tl.Level(); got != 0 {
		t.Fatalf("sensitivity 0 tilted to %v", got)
	}
	// A nil Tilt (a direct search) is calm and accepts observations.
	var none *bot.Tilt
	none.Observe(0, 1)
	if none.Level() != 0 || none.Temperature() != 0 {
		t.Fatal("a nil Tilt is not calm")
	}
}

// With sensitivity 0 the move temperature is exactly the profile's, for
// any history of estimates, so the final choice is the one without tilt.
func TestBotConfig_MoveTemperatureWithoutTilt(t *testing.T) {
	for _, temp := range []float64{0, 0.07, 0.3} {
		cfg := bot.BotConfig{Personality: bot.PersonalityProfile{Temperature: temp}}
		if got := cfg.MoveTemperature(); got != temp {
			t.Fatalf("no tilt: temperature %v, want %v", got, temp)
		}
		cfg.Tilt = &bot.Tilt{}
		for _, e := range []float64{0.9, 0.1, 0.8, 0} {
			cfg.ObserveWinEstimate(e)
			if got := cfg.MoveTemperature(); got != temp {
				t.Fatalf("sensitivity 0: temperature %v, want %v", got, temp)
			}
		}
	}

	cfg := bot.BotConfig{Personality: bot.PersonalityProfile{Temperature: 0.1, TiltSensitivity: 1}, Tilt: &bot.Tilt{}}
	cfg.ObserveWinEstimate(0.8)
	cfg.ObserveWinEstimate(0.5)
	want := 0.1 + 0.3/bot.TiltFullDrop*bot.TiltMaxTemperature
	if got := cfg.MoveTemperature(); math.Abs(got-want) > tiltEps {
		t.Fatalf("tilted: temperature %v, want %v", got, want)
	}
}

func TestTilt_BindStartsEachSessionCalm(t *testing.T) {
	var tl bot.Tilt
	tl.Bind("s1")
	observeAll(&tl, 1, 0.8, 0.4)
	before := tl.Level()
	if before == 0 {
		t.Fatal("setup: no tilt")
	}
	tl.Bind("s1")
	if got := tl.Level(); got != before {
		t.Fatalf("rebinding the same session changed the level to %v", got)
	}
	tl.Bind("s2")
	if got := tl.Level(); got != 0 {
		t.Fatalf("new session starts at level %v", got)
	}
	// The first estimate of a session is a baseline, not a drop from the
	// last estimate of the previous one.
	tl.Observe(0.1, 1)
	if got := tl.Level(); got != 0 {
		t.Fatalf("first estimate of a session tilted to %v", got)
	}
}

// DecideMove hands the search the player's own tilt, the same one on every
// call, and BindSession resets it between sessions.
func TestBotPlayer_DecideMove_CarriesTilt(t *testing.T) {
	estimates := []float64{0.8, 0.4}
	var seen []*bot.Tilt
	search := func(ctx context.Context, root bot.BotGameState, pid engine.PlayerID, a bot.BotAdapter, cfg bot.BotConfig) (bot.BotMove, error) {
		seen = append(seen, cfg.Tilt)
		cfg.ObserveWinEstimate(estimates[(len(seen)-1)%len(estimates)])
		return fakeSearchOK(ctx, root, pid, a, cfg)
	}
	bp := newTestPlayer(search)
	bp.Config.Personality.TiltSensitivity = 1
	bp.BindSession("s1")
	for range 2 {
		if _, err := bp.DecideMove(context.Background(), emptyState()); err != nil {
			t.Fatal(err)
		}
	}
	if seen[0] == nil || seen[0] != seen[1] {
		t.Fatalf("search got tilts %p and %p, want the player's own on both calls", seen[0], seen[1])
	}
	if bp.Config.Tilt != nil {
		t.Error("DecideMove wrote the tilt into the player's Config")
	}
	if bp.TiltLevel() == 0 {
		t.Fatal("a drop from 0.8 to 0.4 did not tilt the player")
	}
	bp.BindSession("s2")
	if got := bp.TiltLevel(); got != 0 {
		t.Fatalf("new session starts at level %v", got)
	}
}
