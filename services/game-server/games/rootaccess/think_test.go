package rootaccess_test

import (
	"context"
	"testing"

	botadapter "github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/mcts"
)

// TestAdapter_SearchFitsThinkCap checks every profile's iteration budget
// fits its think cap (see arena.CheckThinkBudget).
func TestAdapter_SearchFitsThinkCap(t *testing.T) {
	root := searchRoot(t)
	for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
		p := bot.Profiles[name]
		t.Run(name, func(t *testing.T) {
			arena.CheckThinkBudget(t, p, func(ctx context.Context, cfg bot.BotConfig) error {
				_, err := mcts.Search(ctx, bot.NewBotState(root), root.CurrentPlayerID, botadapter.NewWithProfile(p), cfg)
				return err
			})
		})
	}
}
