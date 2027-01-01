package rootaccess

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// Harder profiles must beat easier ones. Bots see the filtered state, as the
// bot-runner does, so the ladder also proves the adapter plays from what a
// seat may see.
func TestTournament_HarderProfilesWin(t *testing.T) {
	arena.RunLadder(t, arena.Series{
		Game: &RootAccess{},
		Deal: func(seed int64, players []engine.Player) (engine.GameState, error) {
			return newGame(players, dealrand.SecretFromSeed(seed))
		},
		NewAdapter: func(p bot.PersonalityProfile) bot.BotAdapter { return NewWithProfile(p) },
		Pairs:      10,
		Parallel:   4,
		Options:    arena.Options{Filtered: true},
	})
}
