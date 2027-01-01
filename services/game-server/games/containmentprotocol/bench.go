package containmentprotocol

import (
	"math/rand"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// The bot is a convention policy (bot.Decider) that reads no search
// parameter or personality weight, so the game declares no parameters:
// every profile plays the same, and the anchors are what it is measured
// against. Tables are homogeneous; three seats by default.
func init() {
	bench.Register(bench.Game{
		Game:        &Protocol{},
		Cooperative: true,
		TableSize:   3,
		Settings:    map[string]string{SettingVariant: VariantBase},
		Deal: func(seed int64, players []engine.Player, settings map[string]string) (engine.GameState, error) {
			return newGame(players, settings[SettingVariant], dealrand.SecretFromSeed(seed))
		},
		NewAdapter: func(_ bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return &Adapter{game: &Protocol{}, rng: rand.New(rand.NewSource(seed))}
		},
		Metrics: []bench.Metric{
			{Name: "clue_share", Label: "Clues among turns", Num: "clues", Den: "turns", Percent: true},
			{Name: "play_share", Label: "Plays among turns", Num: "plays", Den: "turns", Percent: true},
			{Name: "discard_share", Label: "Discards among turns", Num: "discards", Den: "turns", Percent: true},
			{Name: "turns", Label: "Turns per seat per game", Num: "turns"},
		},
		Count: countMove,
	})
}

// countMove reads the counters of the bench metrics from a move payload.
func countMove(ev arena.MoveEvent) bench.Counts {
	c := map[string]float64{"turns": 1}
	switch ev.Move.Payload["action"] {
	case ActionClue:
		c["clues"] = 1
	case ActionPlay:
		c["plays"] = 1
	case ActionDiscard:
		c["discards"] = 1
	}
	return bench.Counts{Mover: c}
}
