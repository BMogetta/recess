package tictactoe_test

import (
	"testing"

	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// The frontend builds every move in testdata/moves.json with the renderer's
// move builders and requires exactly that payload; here the engine must
// offer each one as a legal move and apply it.
func TestMoveFixtures_EngineAppliesThem(t *testing.T) {
	game := &tictactoe.TicTacToe{}
	arena.CheckMoveFixtures(t, arena.MoveFixtureSearch{
		Game: game,
		Deal: func(int64) (engine.GameState, error) {
			return game.Init([]engine.Player{p1, p2})
		},
		Adapter: tictactoe.NewAdapter(),
	}, arena.LoadMoveFixtures(t))
}
