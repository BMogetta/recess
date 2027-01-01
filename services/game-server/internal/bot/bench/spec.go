// Package bench plays bot configurations against each other to measure their
// strength: round robins for head-to-head games, homogeneous tables for
// cooperative ones. It is the library behind cmd/botbench; the statistics
// live in bench/stats and the charts and README in bench/report.
//
// Each game declares what the benchmark may vary through a Game registered
// from its own package (games/<game>/bench.go), next to its bot adapter, so a
// new game or a new adapter parameter needs no change here.
package bench

import (
	"fmt"
	"sort"
	"sync"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// Param is a bot parameter a configuration may set. Values are validated
// against Min, Max and Integer before any game is played.
type Param struct {
	Name     string
	Min, Max float64
	Integer  bool
	// Apply writes the value into the bot configuration. Nil means the
	// adapter reads the value itself from the Values passed to NewAdapter.
	Apply func(cfg *bot.BotConfig, v float64)
}

// Values holds the parameters a configuration sets, by name.
type Values map[string]float64

// SearchParams are the IS-MCTS parameters, for games whose bot searches,
// including the temperature of the final move choice and the tilt
// sensitivity that adds to it.
func SearchParams() []Param {
	return []Param{
		{Name: "iterations", Min: 1, Max: 1_000_000, Integer: true, Apply: func(c *bot.BotConfig, v float64) {
			c.Iterations = int(v)
			c.Personality.Iterations = int(v)
		}},
		{Name: "determinizations", Min: 0, Max: 100_000, Integer: true, Apply: func(c *bot.BotConfig, v float64) {
			c.Determinizations = int(v)
			c.Personality.Determinizations = int(v)
		}},
		{Name: "exploration_c", Min: 0, Max: 100, Apply: func(c *bot.BotConfig, v float64) {
			c.ExplorationC = v
			c.Personality.ExplorationC = v
		}},
		{Name: "temperature", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.Temperature = v }},
		{Name: "tilt", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.TiltSensitivity = v }},
	}
}

// WeightParams are the personality weights of bot.PersonalityProfile, for
// adapters whose heuristics read them, such as heuristic policies
// (bot.Decider) that do not search.
func WeightParams() []Param {
	return []Param{
		{Name: "aggressiveness", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.Aggressiveness = v }},
		{Name: "risk_aversion", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.RiskAversion = v }},
	}
}

// PersonalityParams are the personality weights (WeightParams) and the
// root-level style margin, for adapters whose heuristics read the weights
// and that implement bot.Styler.
func PersonalityParams() []Param {
	return append(WeightParams(),
		Param{Name: "style_margin", Min: 0, Max: 0.5, Apply: func(c *bot.BotConfig, v float64) { c.Personality.StyleMargin = v }},
	)
}

// MemoryParams is the memory and inference axis, for adapters whose
// Determinize reads bot.PersonalityProfile.Forgetting. memory = 1 uses all
// the public history (the default), 0 forgets all of it.
func MemoryParams() []Param {
	return []Param{
		{Name: "memory", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.Forgetting = roundValue(1 - v) }},
	}
}

// Game is what the benchmark needs to play one game.
type Game struct {
	Game engine.Game

	// Cooperative games are played by homogeneous tables of one
	// configuration and report success rate and team score; the others
	// are two-player round robins rated with Bradley-Terry.
	Cooperative bool
	// TableSize is the default number of seats of a cooperative table.
	TableSize int

	// Settings are the default room settings handed to Deal; a run's
	// configuration file can override them, and only them.
	Settings map[string]string

	// Deal builds the starting state from seed, deterministically. players
	// is in seat order and players[0] moves first.
	Deal func(seed int64, players []engine.Player, settings map[string]string) (engine.GameState, error)

	// NewAdapter returns a fresh adapter for one bot in one game. Every
	// random choice it makes (determinization, rollouts) must come from
	// seed, so a game replays identically. values holds the configuration's
	// parameters, including those already applied to cfg.
	NewAdapter func(cfg bot.BotConfig, values Values, seed int64) bot.BotAdapter

	// Params lists the parameters a configuration may set for this game.
	Params []Param

	// Filtered hands each bot the state its seat may see, as the bot-runner
	// receives it (see arena.Options.Filtered).
	Filtered bool
	// MaxMoves cuts off a game that has not ended; zero means the arena
	// default. A cut-off game counts as a draw.
	MaxMoves int

	// Metrics are the game's behaviour metrics, and Count returns the
	// counters they are computed from for each applied move (it sees the
	// full state before and after). Count must be a pure function of the
	// event: it runs concurrently across games.
	Metrics []Metric
	Count   func(ev arena.MoveEvent) Counts
}

// Param returns the declared parameter called name.
func (g Game) Param(name string) (Param, bool) {
	for _, p := range g.Params {
		if p.Name == name {
			return p, true
		}
	}
	return Param{}, false
}

var (
	mu       sync.RWMutex
	registry = map[string]Game{}
)

// Register makes g available to the benchmark under g.Game.ID(). Intended
// for game package init functions; panics on a duplicate or incomplete Game.
func Register(g Game) {
	if g.Game == nil || g.Deal == nil || g.NewAdapter == nil {
		panic("bench: Register needs Game, Deal and NewAdapter")
	}
	id := g.Game.ID()
	if (len(g.Metrics) > 0) != (g.Count != nil) {
		panic(fmt.Sprintf("bench: game %s needs both Metrics and Count, or neither", id))
	}
	if err := validateMetrics(id, g.Metrics); err != nil {
		panic(err.Error())
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := registry[id]; ok {
		panic(fmt.Sprintf("bench: duplicate registration for game %q", id))
	}
	registry[id] = g
}

// Lookup returns the registered Game for id.
func Lookup(id string) (Game, error) {
	mu.RLock()
	defer mu.RUnlock()
	g, ok := registry[id]
	if !ok {
		return Game{}, fmt.Errorf("bench: no benchmark registered for game %q (registered: %v)", id, idsLocked())
	}
	return g, nil
}

// IDs returns the registered game IDs, sorted.
func IDs() []string {
	mu.RLock()
	defer mu.RUnlock()
	return idsLocked()
}

func idsLocked() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
