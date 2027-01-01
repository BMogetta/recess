package rootaccess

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
	game := &RootAccess{}
	ids := []string{"p0", "p1", "p2"}
	seats := make([]engine.Player, len(ids))
	for i, id := range ids {
		seats[i] = engine.Player{ID: engine.PlayerID(id), Username: id}
	}
	arena.CheckMoveFixtures(t, arena.MoveFixtureSearch{
		Game: game,
		// A secret fixed by the seed, so the search is the same on every run.
		Deal: func(seed int64) (engine.GameState, error) {
			return newGame(seats, dealrand.SecretFromSeed(seed))
		},
		Adapter: newSeeded(bot.PersonalityProfile{}, 1),
	}, arena.LoadMoveFixtures(t))
}
