package borderwatch

import (
	"context"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/mcts"
)

// TestAdapter_SearchFitsThinkCap checks every profile's iteration budget
// fits its think cap on a start-of-turn Orders Mode position, the costliest
// kind of decision (see arena.CheckThinkBudget).
func TestAdapter_SearchFitsThinkCap(t *testing.T) {
	root := searchPosition(t)
	for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
		p := bot.Profiles[name]
		t.Run(name, func(t *testing.T) {
			arena.CheckThinkBudget(t, p, func(ctx context.Context, cfg bot.BotConfig) error {
				_, err := mcts.Search(ctx, toBotState(root), root.CurrentPlayerID, NewAdapterWithProfile(p), cfg)
				return err
			})
		})
	}
}
