package tictactoe_test

import (
	"context"
	"math/rand"
	"testing"

	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	botmcts "github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// randomStates plays random games and returns every state reached, both as
// the engine produced it and after a JSON round-trip (the shape the runtime
// reloads from Postgres), so the clone is checked on both value shapes.
func randomStates(t testing.TB, games int) []engine.GameState {
	t.Helper()
	g := &tictactoe.TicTacToe{}
	a := tictactoe.NewAdapter()
	rng := rand.New(rand.NewSource(7))
	var out []engine.GameState
	for i := 0; i < games; i++ {
		st, err := g.Init([]engine.Player{{ID: playerX}, {ID: playerO}})
		if err != nil {
			t.Fatal(err)
		}
		for {
			out = append(out, st, arena.JSONRoundTrip(t, st))
			moves := a.ValidMoves(bot.NewBotState(st))
			if len(moves) == 0 {
				break
			}
			payload, _ := moves[rng.Intn(len(moves))].Payload()
			if st, err = g.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: payload}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out
}

// TestClone_MatchesJSONAndSharesNothing checks the hand-written clone that
// replaced the JSON round-trip: on random reachable states it must give the
// exact JSON result, and mutating the clone must never reach the original.
func TestClone_MatchesJSONAndSharesNothing(t *testing.T) {
	n := 40
	if arena.Light() {
		n = 10
	}
	for _, st := range randomStates(t, n) {
		arena.CheckEngineClone(t, st)
	}
}

func BenchmarkClone(b *testing.B) {
	st := randomStates(b, 1)[5]
	s := bot.NewBotState(st)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}

func BenchmarkSearchHard(b *testing.B) {
	p := bot.Profiles["hard"]
	cfg := bot.BotConfig{Iterations: p.Iterations, Determinizations: p.Determinizations, ExplorationC: p.ExplorationC, Personality: p}
	root := newBotState()
	a := tictactoe.NewAdapter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := botmcts.Search(context.Background(), root, playerX, a, cfg); err != nil {
			b.Fatal(err)
		}
	}
}
