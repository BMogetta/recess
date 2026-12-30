package tictactoe

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// Harder profiles must not lose to easier ones. TicTacToe is solved, so
// strong searches draw each other; the ladder only fails when the weaker
// profile wins as often as the stronger one in decisive games.
func TestTournament_HarderProfilesWin(t *testing.T) {
	arena.RunLadder(t, arena.Series{
		Game: &TicTacToe{},
		Deal: func(_ int64, players []engine.Player) (engine.GameState, error) {
			return (&TicTacToe{}).Init(players)
		},
		NewAdapter: func(bot.PersonalityProfile) bot.BotAdapter { return NewAdapter() },
		Pairs:      20,
		Parallel:   4,
	})
}
