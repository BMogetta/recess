package borderwatch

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
		// The offset picks deals whose random play reaches every fixture
		// within the default 200 games (a Scout draw from the Order Deck is
		// rare). It was found by trying offsets in steps of 1000; a change to
		// the deal may need a new one, and the failure names the fixture.
		Deal: func(seed int64) (engine.GameState, error) {
			return newGame(twoPlayers(), ModeOrders, dealrand.SecretFromSeed(seed+107000))
		},
		Adapter: newSeededAdapter(bot.PersonalityProfile{}, 1),
	}, arena.LoadMoveFixtures(t))
}
