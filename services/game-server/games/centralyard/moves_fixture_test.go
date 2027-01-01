package centralyard

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// The frontend builds every move in testdata/moves.json with the renderer's
// move builders and requires exactly that payload; here the engine must
// offer each one as a legal move and apply it.
func TestMoveFixtures_EngineAppliesThem(t *testing.T) {
	arena.CheckMoveFixtures(t, arena.MoveFixtureSearch{
		Game: game,
		Deal: func(seed int64) (engine.GameState, error) {
			return newMatch(twoPlayers(), "", dealrand.SecretFromSeed(seed))
		},
		Adapter: newSeededAdapter(bot.PersonalityProfile{}, 1),
	}, arena.LoadMoveFixtures(t))
}
