package tictactoe

import (
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
)

// The adapter has no heuristics, so only the search parameters vary.
func init() {
	bench.Register(bench.Game{
		Game: &TicTacToe{},
		Deal: func(_ int64, players []engine.Player, _ map[string]string) (engine.GameState, error) {
			return (&TicTacToe{}).Init(players)
		},
		NewAdapter: func(_ bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter { return newSeededAdapter(seed) },
		Params:     bench.SearchParams(),
	})
}
