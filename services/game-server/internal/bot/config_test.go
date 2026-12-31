package bot_test

import (
	"os"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot"
)

func TestDefaultConfig_UsesMedianProfile(t *testing.T) {
	// Clear any env vars that might affect the result.
	_ = os.Unsetenv("BOT_ITERATIONS")
	_ = os.Unsetenv("BOT_DETERMINIZATIONS")
	_ = os.Unsetenv("BOT_MAX_THINK_TIME")
	_ = os.Unsetenv("BOT_EXPLORATION_C")

	cfg := bot.DefaultConfig()

	if cfg.Personality.Name != "medium" {
		t.Errorf("expected medium profile, got %s", cfg.Personality.Name)
	}
	if cfg.Iterations != 500 {
		t.Errorf("expected 500 iterations, got %d", cfg.Iterations)
	}
	if cfg.Determinizations != 10 {
		t.Errorf("expected 10 determinizations, got %d", cfg.Determinizations)
	}
	if cfg.MaxThinkTime != 2*time.Second {
		t.Errorf("expected 2s think time, got %s", cfg.MaxThinkTime)
	}
}

func TestDefaultConfig_EnvVarsOverride(t *testing.T) {
	_ = os.Setenv("BOT_ITERATIONS", "999")
	_ = os.Setenv("BOT_DETERMINIZATIONS", "15")
	_ = os.Setenv("BOT_MAX_THINK_TIME", "3s")
	_ = os.Setenv("BOT_EXPLORATION_C", "1.2")
	defer func() {
		_ = os.Unsetenv("BOT_ITERATIONS")
		_ = os.Unsetenv("BOT_DETERMINIZATIONS")
		_ = os.Unsetenv("BOT_MAX_THINK_TIME")
		_ = os.Unsetenv("BOT_EXPLORATION_C")
	}()

	cfg := bot.DefaultConfig()

	if cfg.Iterations != 999 {
		t.Errorf("expected 999 iterations, got %d", cfg.Iterations)
	}
	if cfg.Determinizations != 15 {
		t.Errorf("expected 15 determinizations, got %d", cfg.Determinizations)
	}
	if cfg.MaxThinkTime != 3*time.Second {
		t.Errorf("expected 3s, got %s", cfg.MaxThinkTime)
	}
	if cfg.ExplorationC != 1.2 {
		t.Errorf("expected 1.2, got %f", cfg.ExplorationC)
	}
}

func TestDefaultConfig_InvalidEnvVarsIgnored(t *testing.T) {
	_ = os.Setenv("BOT_ITERATIONS", "not-a-number")
	_ = os.Setenv("BOT_MAX_THINK_TIME", "not-a-duration")
	defer func() {
		_ = os.Unsetenv("BOT_ITERATIONS")
		_ = os.Unsetenv("BOT_MAX_THINK_TIME")
	}()

	cfg := bot.DefaultConfig()

	// Should fall back to profile defaults.
	if cfg.Iterations != 500 {
		t.Errorf("expected fallback to 500, got %d", cfg.Iterations)
	}
	if cfg.MaxThinkTime != 2*time.Second {
		t.Errorf("expected fallback to 2s, got %s", cfg.MaxThinkTime)
	}
}

func TestConfigFromProfile_KnownProfiles(t *testing.T) {
	_ = os.Unsetenv("BOT_MAX_THINK_TIME")

	profiles := []string{"easy", "medium", "hard", "aggressive"}
	for _, name := range profiles {
		cfg, err := bot.ConfigFromProfile(name)
		if err != nil {
			t.Errorf("ConfigFromProfile(%q): unexpected error: %v", name, err)
			continue
		}
		if cfg.Personality.Name != name {
			t.Errorf("expected profile %q, got %q", name, cfg.Personality.Name)
		}
		if cfg.Iterations <= 0 {
			t.Errorf("profile %q: iterations must be > 0", name)
		}
		if cfg.Determinizations <= 0 {
			t.Errorf("profile %q: determinizations must be > 0", name)
		}
		if cfg.ExplorationC <= 0 {
			t.Errorf("profile %q: exploration constant must be > 0", name)
		}
	}
}

func TestConfigFromProfile_UnknownProfile(t *testing.T) {
	_, err := bot.ConfigFromProfile("legendary")
	if err == nil {
		t.Fatal("expected error for unknown profile")
	}
}

func TestProfiles_AllHaveValidParameters(t *testing.T) {
	for name, p := range bot.Profiles {
		if p.Iterations <= 0 {
			t.Errorf("profile %q: iterations must be > 0", name)
		}
		if p.Determinizations <= 0 {
			t.Errorf("profile %q: determinizations must be > 0", name)
		}
		if p.ExplorationC <= 0 {
			t.Errorf("profile %q: exploration constant must be > 0", name)
		}
		if p.Aggressiveness < 0 || p.Aggressiveness > 1 {
			t.Errorf("profile %q: aggressiveness must be in [0,1]", name)
		}
		if p.RiskAversion < 0 || p.RiskAversion > 1 {
			t.Errorf("profile %q: risk aversion must be in [0,1]", name)
		}
	}
}

func TestConfigFromProfile_ThinkCapIsPerProfile(t *testing.T) {
	_ = os.Unsetenv("BOT_MAX_THINK_TIME")
	want := map[string]time.Duration{
		"easy":       time.Second,
		"medium":     2 * time.Second,
		"hard":       3 * time.Second,
		"aggressive": 2 * time.Second,
	}
	for name, limit := range want {
		cfg, err := bot.ConfigFromProfile(name)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.MaxThinkTime != limit {
			t.Errorf("%s: MaxThinkTime = %v, want %v", name, cfg.MaxThinkTime, limit)
		}
	}
}

func TestConfigFromProfile_EnvOverridesEveryThinkCap(t *testing.T) {
	t.Setenv("BOT_MAX_THINK_TIME", "750ms")
	for name := range bot.Profiles {
		cfg, err := bot.ConfigFromProfile(name)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.MaxThinkTime != 750*time.Millisecond {
			t.Errorf("%s: MaxThinkTime = %v, want the 750ms override", name, cfg.MaxThinkTime)
		}
	}
}

// The ladder the sweep chose: each step up searches more, strays less and
// remembers at least as much. Only aggressive uses root-level style, and
// every axis stays in its range.
func TestProfiles_FormALadder(t *testing.T) {
	ladder := []string{"easy", "medium", "hard"}
	for i := 1; i < len(ladder); i++ {
		lo, hi := bot.Profiles[ladder[i-1]], bot.Profiles[ladder[i]]
		if hi.Iterations <= lo.Iterations {
			t.Errorf("%s searches %d iterations, not more than %s's %d", hi.Name, hi.Iterations, lo.Name, lo.Iterations)
		}
		if hi.Temperature > lo.Temperature || hi.Forgetting > lo.Forgetting {
			t.Errorf("%s (T %v, forgetting %v) strays or forgets more than %s (T %v, forgetting %v)",
				hi.Name, hi.Temperature, hi.Forgetting, lo.Name, lo.Temperature, lo.Forgetting)
		}
	}
	for name, p := range bot.Profiles {
		if (p.StyleMargin > 0) != (name == "aggressive") {
			t.Errorf("%s: style margin %v; only aggressive plays with root-level style", name, p.StyleMargin)
		}
		for axis, v := range map[string]float64{"temperature": p.Temperature, "forgetting": p.Forgetting, "tilt": p.TiltSensitivity} {
			if v < 0 || v > 1 {
				t.Errorf("%s: %s %v outside [0, 1]", name, axis, v)
			}
		}
		cfg, err := bot.ConfigFromProfile(name)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.MoveTemperature() != p.Temperature {
			t.Errorf("%s: calm move temperature %v, want the profile's %v", name, cfg.MoveTemperature(), p.Temperature)
		}
	}
	cfg := bot.BotConfig{Personality: bot.PersonalityProfile{Temperature: 0.2}}
	if cfg.MoveTemperature() != 0.2 {
		t.Errorf("MoveTemperature = %v, want the profile's 0.2", cfg.MoveTemperature())
	}
}

func TestForgets_ZeroValueRemembersEverything(t *testing.T) {
	for _, u := range []float64{0, 0.25, 0.999} {
		if (bot.PersonalityProfile{}).Forgets(u) {
			t.Errorf("zero profile forgot at u=%v", u)
		}
		if !(bot.PersonalityProfile{Forgetting: 1}).Forgets(u) {
			t.Errorf("Forgetting 1 remembered at u=%v", u)
		}
	}
	half := bot.PersonalityProfile{Forgetting: 0.5}
	if !half.Forgets(0.49) || half.Forgets(0.5) {
		t.Error("Forgetting 0.5 must forget exactly the draws below 0.5")
	}
}
