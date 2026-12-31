package bot

import (
	"fmt"
	"strconv"
	"time"

	"github.com/recess/shared/config"
)

// PersonalityProfile is a named preset that controls bot strength and style.
// The MCTS parameters determine search depth, Temperature how often the bot
// strays from its best move, and the personality weights its style: in the
// adapter's heuristics and, with StyleMargin, at the final move choice.
type PersonalityProfile struct {
	// Name is the unique identifier for this profile (e.g. "easy", "hard").
	Name string

	// MCTS parameters. Iterations caps the search. Determinizations is how
	// many worlds (samples of the hidden information) it draws and cycles
	// through: fewer worlds give a coarser picture of what opponents may
	// hold. ExplorationC is the UCB1 exploration constant.
	Iterations       int
	Determinizations int
	ExplorationC     float64

	// Personality weights in [0.0, 1.0]. Adapters may read them in their
	// rollout and pruning heuristics. The search also applies them at the
	// final move choice when StyleMargin is above zero: 0.5 is neutral on
	// both axes.
	Aggressiveness float64 // 0.0 = passive, 1.0 = aggressive
	RiskAversion   float64 // 0.0 = risk-loving, 1.0 = risk-averse

	// Temperature samples the final move from the root statistics instead
	// of always playing the best one, in expected-result points: a move
	// whose value is d below the best is picked exp(-d/Temperature) times
	// as often. 0 plays the most visited move, as the search always did.
	// See mcts.Search for the full rule.
	Temperature float64

	// StyleMargin is the most expected result (0 to 1) the final choice
	// gives up for style: Aggressiveness and RiskAversion pick among the
	// moves within this margin of the best, using the adapter's per-move
	// style signals (bot.Styler). 0 turns root-level style off.
	// DefaultStyleMargin is the suggested value.
	StyleMargin float64

	// Forgetting is the memory and inference axis, in [0.0, 1.0]: the
	// share of what the public history tells about hidden cards that the
	// bot ignores when it samples a world. Each game's Determinize draws,
	// per world and per inferable fact (a played or discarded card, a card
	// an opponent is known to hold from its plays, deck tops the bot put
	// back itself; a game may draw once for a group), whether that fact is
	// forgotten; a forgotten card counts as still possibly in a hand or
	// the deck. The zero value uses all of it, exactly as a bot without
	// the axis, and draws nothing extra from the adapter's random source.
	// The benchmark exposes it as memory = 1 - Forgetting.
	Forgetting float64

	// TiltSensitivity is the tilt axis, in [0.0, 1.0]: how fast the bot's
	// tilt rises when its own win estimate drops between its decisions.
	// Tilt adds to Temperature, capped at TiltMaxTemperature, and decays
	// when the estimate improves; see Tilt for the rule. Tilt lives on the
	// BotPlayer, one per session. 0 never tilts, exactly as a bot without
	// the axis.
	TiltSensitivity float64

	// Response-time envelope used by the bot-runner to pace moves so humans
	// perceive the bot as thinking rather than reacting instantly. Total
	// delay is drawn from [MinMoveDelay, MinMoveDelay+MoveDelayJitter] and
	// MCTS compute time counts against it — fast MCTS fills the rest with
	// sleep, slow MCTS submits immediately.
	//
	// Consumers that don't care about pacing (integrated server-side bot,
	// benchmarks) can ignore these fields.
	MinMoveDelay    time.Duration
	MoveDelayJitter time.Duration

	// MaxThinkTime caps how long one search may run. It is a UX limit, not
	// a strength setting: strength comes from Iterations and
	// Determinizations, and each cap leaves room for the profile's full
	// budget (the per-game think-budget tests check it, in full with
	// BOT_FULL_TESTS), so it only bites on a slow or overloaded host.
	MaxThinkTime time.Duration
}

// DefaultStyleMargin is the suggested StyleMargin: 4 points of expected
// result, about the noise of a root value at the built-in budgets, so style
// only decides between moves the search cannot tell apart.
const DefaultStyleMargin = 0.04

// Forgets reports whether one inferable fact is forgotten in a world, given
// u, a uniform draw in [0, 1) from the adapter's seeded source. Callers draw
// u only when Forgetting is above zero, so a bot with full memory keeps its
// random stream unchanged.
func (p PersonalityProfile) Forgets(u float64) bool { return u < p.Forgetting }

// Profiles contains the built-in personality presets.
// Keys match the profile Name field. The values come from the bot profile
// sweep (benchmarks/bots/sweeps/835; method and results in
// docs/architecture.md, "Bot profiles"): strength comes from the search
// budget and the move temperature, character from memory and tilt, and
// style only from the aggressive profile's root-level style. easy, medium
// and hard search 10 worlds with the same exploration constant and neutral
// personality weights, so the weights do not also bias their rollouts.
var Profiles = map[string]PersonalityProfile{
	"easy": {
		Name:             "easy",
		Iterations:       100,
		Determinizations: 10,
		ExplorationC:     1.41,
		Aggressiveness:   0.5,
		RiskAversion:     0.5,
		// Strays from its best move now and then, forgets half of what
		// the public history tells about hidden cards, and gets sloppier
		// as it falls behind.
		Temperature:     0.05,
		Forgetting:      0.5,
		TiltSensitivity: 0.5,
		// Beginners hesitate — longer floor, wider jitter so rhythm varies.
		MinMoveDelay:    900 * time.Millisecond,
		MoveDelayJitter: 1200 * time.Millisecond,
		MaxThinkTime:    1 * time.Second,
	},
	"medium": {
		Name:             "medium",
		Iterations:       500,
		Determinizations: 10,
		ExplorationC:     1.41,
		Aggressiveness:   0.5,
		RiskAversion:     0.5,
		Temperature:      0.03,
		TiltSensitivity:  0.5,
		MinMoveDelay:     1500 * time.Millisecond,
		MoveDelayJitter:  1500 * time.Millisecond,
		MaxThinkTime:     2 * time.Second,
	},
	"hard": {
		Name:             "hard",
		Iterations:       2000,
		Determinizations: 10,
		ExplorationC:     1.41,
		Aggressiveness:   0.5,
		RiskAversion:     0.5,
		// Plays its best move with full memory. Tilt keeps it fair: once
		// it is losing, it strays a little more often.
		TiltSensitivity: 0.5,
		// "Thoughtful" feel — slower floor, comparable jitter.
		MinMoveDelay:    2200 * time.Millisecond,
		MoveDelayJitter: 1800 * time.Millisecond,
		MaxThinkTime:    3 * time.Second,
	},
	"aggressive": {
		Name:             "aggressive",
		Iterations:       1000,
		Determinizations: 20,
		ExplorationC:     1.0,
		Aggressiveness:   1.0,
		RiskAversion:     0.2,
		// Its style shows at the final move choice: among the moves
		// within the margin of the best, it takes the attacking, risky one.
		StyleMargin: DefaultStyleMargin,
		// Impulsive — snap decisions, narrow jitter.
		MinMoveDelay:    500 * time.Millisecond,
		MoveDelayJitter: 500 * time.Millisecond,
		MaxThinkTime:    2 * time.Second,
	},
}

// BotConfig holds the runtime configuration for a single bot instance.
// MaxThinkTime is a hard deadline: the bot returns a move before it expires,
// however many MCTS iterations have completed. It comes from the profile.
type BotConfig struct {
	Iterations       int
	Determinizations int
	MaxThinkTime     time.Duration
	ExplorationC     float64
	Personality      PersonalityProfile

	// Tilt is the bot's tilt in the current session. BotPlayer.DecideMove
	// sets it to the player's own; nil (a direct search) never tilts.
	Tilt *Tilt
}

// ObserveWinEstimate feeds the bot's win estimate at a decision to its tilt,
// before the final move choice reads MoveTemperature.
func (c BotConfig) ObserveWinEstimate(estimate float64) {
	c.Tilt.Observe(estimate, c.Personality.TiltSensitivity)
}

// MoveTemperature is the temperature of the final move choice: the
// profile's Temperature plus what tilt adds, so the search reads a single
// value. Without tilt it is exactly the profile's Temperature.
func (c BotConfig) MoveTemperature() float64 {
	return c.Personality.Temperature + c.Tilt.Temperature()
}

// DefaultConfig returns a BotConfig with the "medium" personality and
// values loaded from environment variables (falling back to profile defaults).
//
// Environment variables:
//
//	BOT_ITERATIONS         — overrides Personality.Iterations
//	BOT_DETERMINIZATIONS   — overrides Personality.Determinizations
//	BOT_MAX_THINK_TIME     — overrides Personality.MaxThinkTime, e.g. "2s", "500ms"
//	BOT_EXPLORATION_C      — overrides Personality.ExplorationC
func DefaultConfig() BotConfig {
	profile := Profiles["medium"]
	cfg := BotConfig{
		Iterations:       profile.Iterations,
		Determinizations: profile.Determinizations,
		MaxThinkTime:     profile.MaxThinkTime,
		ExplorationC:     profile.ExplorationC,
		Personality:      profile,
	}

	if v := config.Env("BOT_ITERATIONS", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Iterations = n
		}
	}
	if v := config.Env("BOT_DETERMINIZATIONS", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Determinizations = n
		}
	}
	if v := config.Env("BOT_MAX_THINK_TIME", ""); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.MaxThinkTime = d
		}
	}
	if v := config.Env("BOT_EXPLORATION_C", ""); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			cfg.ExplorationC = f
		}
	}

	return cfg
}

// ConfigFromProfile returns a BotConfig for the named personality profile.
// Returns an error if the profile name is not found in Profiles.
// MaxThinkTime is the profile's cap unless BOT_MAX_THINK_TIME overrides it
// (an operator escape hatch for slow hosts that applies to every profile).
func ConfigFromProfile(profileName string) (BotConfig, error) {
	profile, ok := Profiles[profileName]
	if !ok {
		return BotConfig{}, fmt.Errorf("bot: unknown personality profile %q", profileName)
	}

	cfg := BotConfig{
		Iterations:       profile.Iterations,
		Determinizations: profile.Determinizations,
		MaxThinkTime:     profile.MaxThinkTime,
		ExplorationC:     profile.ExplorationC,
		Personality:      profile,
	}

	if v := config.Env("BOT_MAX_THINK_TIME", ""); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.MaxThinkTime = d
		}
	}

	return cfg, nil
}
