package containmentprotocol

import (
	"math/rand"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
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
			return newGame(players, settings[SettingVariant], seed)
		},
		NewAdapter: func(_ bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return &Adapter{game: &Protocol{}, rng: rand.New(rand.NewSource(seed))}
		},
	})
}
