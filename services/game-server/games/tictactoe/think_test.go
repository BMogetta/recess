package tictactoe_test

import (
	"context"
	"testing"

	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	botmcts "github.com/recess/game-server/internal/bot/mcts"
)

// TestAdapter_SearchFitsThinkCap checks every profile's iteration budget
// fits its think cap on the opening position, the one with the most moves
// to search (see arena.CheckThinkBudget).
func TestAdapter_SearchFitsThinkCap(t *testing.T) {
	root := newBotState()
	for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
		p := bot.Profiles[name]
		t.Run(name, func(t *testing.T) {
			arena.CheckThinkBudget(t, p, func(ctx context.Context, cfg bot.BotConfig) error {
				_, err := botmcts.Search(ctx, root, playerX, tictactoe.NewAdapter(), cfg)
				return err
			})
		})
	}
}
