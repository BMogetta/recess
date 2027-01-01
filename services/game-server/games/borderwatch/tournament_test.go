package borderwatch

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// Harder profiles must beat easier ones. Deals alternate between Base Mode
// and Orders Mode so both card pools count. Bots see the filtered state, as
// the bot-runner does.
func TestTournament_HarderProfilesWin(t *testing.T) {
	arena.RunLadder(t, arena.Series{
		Game: &Borderwatch{},
		Deal: func(seed int64, players []engine.Player) (engine.GameState, error) {
			mode := ModeBase
			if seed%2 == 1 {
				mode = ModeOrders
			}
			return newGame(players, mode, dealrand.SecretFromSeed(seed))
		},
		NewAdapter: func(p bot.PersonalityProfile) bot.BotAdapter { return NewAdapterWithProfile(p) },
		Pairs:      10,
		Parallel:   4,
		Options:    arena.Options{Filtered: true},
	})
}
