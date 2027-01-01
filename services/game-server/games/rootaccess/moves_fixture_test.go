package rootaccess

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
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
		// Init draws a random game seed; deal again from a fixed one so the
		// search is the same on every run.
		Deal: func(seed int64) (engine.GameState, error) {
			st, err := game.Init(seats)
			if err != nil {
				return st, err
			}
			st.Data["game_seed"] = int(seed)
			return dealRound(st, ids, seats[0].ID), nil
		},
		Adapter: newSeeded(bot.PersonalityProfile{}, 1),
	}, arena.LoadMoveFixtures(t))
}
