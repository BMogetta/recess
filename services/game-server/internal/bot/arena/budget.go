package arena

import (
	"context"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot"
)

// LightBudgetDivisor is how much the light think-budget check shrinks the
// iteration count. The cap stays the same, which leaves room for the race
// detector's slowdown and a busy CI runner while still catching a search
// that got an order of magnitude slower.
const LightBudgetDivisor = 20

// SearchRun runs one search with cfg and returns once it is done.
type SearchRun func(ctx context.Context, cfg bot.BotConfig) error

// CheckThinkBudget fails if a search with profile's iteration and
// determinization budget does not finish within profile.MaxThinkTime, the
// cap that would otherwise cut it short. With BOT_FULL_TESTS set it runs the
// full budget; otherwise (plain, -short and -race runs) it runs
// 1/LightBudgetDivisor of the iterations against the same cap. The search
// itself gets no deadline, so the check measures how long the budget takes
// rather than how much of it a deadline allowed.
func CheckThinkBudget(t *testing.T, profile bot.PersonalityProfile, run SearchRun) {
	t.Helper()
	cfg := bot.BotConfig{
		Iterations:       profile.Iterations,
		Determinizations: profile.Determinizations,
		ExplorationC:     profile.ExplorationC,
		MaxThinkTime:     profile.MaxThinkTime,
		Personality:      profile,
	}
	if !Full() {
		cfg.Iterations = max(1, cfg.Iterations/LightBudgetDivisor)
		cfg.Determinizations = min(cfg.Determinizations, cfg.Iterations)
	}
	// A safety net so a pathological search fails instead of hanging.
	ctx, cancel := context.WithTimeout(context.Background(), 10*profile.MaxThinkTime)
	defer cancel()
	start := time.Now()
	if err := run(ctx, cfg); err != nil {
		t.Fatalf("%s search: %v", profile.Name, err)
	}
	elapsed := time.Since(start)
	t.Logf("%s: %d iterations, %d worlds in %v (%v per iteration, cap %v)",
		profile.Name, cfg.Iterations, cfg.Determinizations, elapsed,
		elapsed/time.Duration(cfg.Iterations), profile.MaxThinkTime)
	if elapsed > profile.MaxThinkTime {
		t.Errorf("%s: %d iterations took %v, over the %v think cap", profile.Name, cfg.Iterations, elapsed, profile.MaxThinkTime)
	}
}
