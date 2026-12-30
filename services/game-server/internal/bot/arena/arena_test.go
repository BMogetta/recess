package arena_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

func fixedMove(m bot.BotMove) bot.SearchFunc {
	return func(context.Context, bot.BotGameState, engine.PlayerID, bot.BotAdapter, bot.BotConfig) (bot.BotMove, error) {
		return m, nil
	}
}

func players(t *testing.T, search bot.SearchFunc) (engine.GameState, map[engine.PlayerID]*bot.BotPlayer) {
	t.Helper()
	cfg := bot.BotConfig{Iterations: 50, ExplorationC: 1.41}
	a := bot.NewBotPlayer("tictactoe", tictactoe.NewAdapter(), cfg, search)
	b := bot.NewBotPlayer("tictactoe", tictactoe.NewAdapter(), cfg, search)
	ia, ib := engine.PlayerID(a.ID.String()), engine.PlayerID(b.ID.String())
	state, err := (&tictactoe.TicTacToe{}).Init([]engine.Player{{ID: ia}, {ID: ib}})
	if err != nil {
		t.Fatal(err)
	}
	return state, map[engine.PlayerID]*bot.BotPlayer{ia: a, ib: b}
}

func TestPlay_RejectsIllegalMoves(t *testing.T) {
	// Both bots always pick cell 0: the second pick is illegal.
	state, bots := players(t, fixedMove(`{"cell":0}`))
	_, err := arena.Play(context.Background(), &tictactoe.TicTacToe{}, state, bots, arena.Options{})
	if err == nil || !strings.Contains(err.Error(), "illegal") {
		t.Fatalf("want an illegal-move error, got %v", err)
	}
}

func TestPlay_StopsAtTheMoveLimit(t *testing.T) {
	state, bots := players(t, nil)
	for id := range bots {
		bots[id].Search = func(ctx context.Context, r bot.BotGameState, p engine.PlayerID, a bot.BotAdapter, c bot.BotConfig) (bot.BotMove, error) {
			return a.ValidMoves(r)[0], nil
		}
	}
	out, err := arena.Play(context.Background(), &tictactoe.TicTacToe{}, state, bots, arena.Options{MaxMoves: 2})
	if !errors.Is(err, arena.ErrTooLong) || out.Moves != 2 {
		t.Fatalf("want ErrTooLong after 2 moves, got %v after %d", err, out.Moves)
	}
}

func TestPlay_FinishesAGame(t *testing.T) {
	state, bots := players(t, nil)
	for id := range bots {
		bots[id].Search = func(ctx context.Context, r bot.BotGameState, p engine.PlayerID, a bot.BotAdapter, c bot.BotConfig) (bot.BotMove, error) {
			return a.ValidMoves(r)[0], nil
		}
	}
	out, err := arena.Play(context.Background(), &tictactoe.TicTacToe{}, state, bots, arena.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if over, _ := (&tictactoe.TicTacToe{}).IsOver(out.State); !over {
		t.Fatal("the returned state is not terminal")
	}
}
