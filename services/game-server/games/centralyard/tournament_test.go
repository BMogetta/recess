package centralyard

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// Harder profiles must beat easier ones over Quick matches dealt from fixed
// seeds. Bots see the filtered state, as the bot-runner does.
func TestTournament_HarderProfilesWin(t *testing.T) {
	arena.RunLadder(t, arena.Series{
		Game: &CentralYard{},
		Deal: func(seed int64, players []engine.Player) (engine.GameState, error) {
			return newMatch(players, ModeQuick, dealrand.SecretFromSeed(seed))
		},
		NewAdapter: func(p bot.PersonalityProfile) bot.BotAdapter { return NewAdapterWithProfile(p) },
		Pairs:      10,
		Parallel:   4,
		Options:    arena.Options{Filtered: true},
	})
}
