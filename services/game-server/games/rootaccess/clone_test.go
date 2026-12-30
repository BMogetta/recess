package rootaccess_test

import (
	"context"
	"fmt"
	"math/rand"
	"testing"

	botadapter "github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// randomStates plays random legal moves at 2 to 5 seats and returns every
// state reached, in each shape a bot can be handed: as the engine produced
// it, JSON round-tripped (reloaded from Postgres), filtered for the player
// to move (the bot-runner's view) and determinized (the search's worlds).
func randomStates(t testing.TB, games int) []engine.GameState {
	t.Helper()
	a := botadapter.New()
	rng := rand.New(rand.NewSource(11))
	var out []engine.GameState
	for i := 0; i < games; i++ {
		n := 2 + i%4
		ps := make([]engine.Player, n)
		for j := range ps {
			ps[j] = engine.Player{ID: engine.PlayerID(fmt.Sprintf("p%d", j))}
		}
		st, err := game.Init(ps)
		if err != nil {
			t.Fatal(err)
		}
		for ply := 0; ply < 200; ply++ {
			view := game.FilterState(st, st.CurrentPlayerID)
			out = append(out, st, arena.JSONRoundTrip(t, st), view,
				a.Determinize(bot.NewBotState(view), st.CurrentPlayerID).EngineState())
			moves := a.ValidMoves(bot.NewBotState(st))
			if len(moves) == 0 {
				break
			}
			payload, _ := moves[rng.Intn(len(moves))].Payload()
			if st, err = game.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: payload}); err != nil {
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
	n := 24
	if arena.Light() {
		n = 8
	}
	for _, st := range randomStates(t, n) {
		arena.CheckEngineClone(t, st)
	}
}

// searchRoot is a 3-player position a few moves in, filtered for the player
// to move as the bot-runner receives it.
func searchRoot(t testing.TB) engine.GameState {
	t.Helper()
	st, err := game.Init(players("p1", "p2", "p3"))
	if err != nil {
		t.Fatal(err)
	}
	a := botadapter.New()
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 4; i++ {
		moves := a.ValidMoves(bot.NewBotState(st))
		payload, _ := moves[rng.Intn(len(moves))].Payload()
		next, err := game.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: payload})
		if err != nil {
			t.Fatal(err)
		}
		if over, _ := game.IsOver(next); over {
			break
		}
		st = next
	}
	return arena.JSONRoundTrip(t, game.FilterState(st, st.CurrentPlayerID))
}

func BenchmarkClone(b *testing.B) {
	s := bot.NewBotState(searchRoot(b))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}

func BenchmarkSearchHard(b *testing.B) {
	root := searchRoot(b)
	p := bot.Profiles["hard"]
	cfg := bot.BotConfig{Iterations: p.Iterations, Determinizations: p.Determinizations, ExplorationC: p.ExplorationC, Personality: p}
	a := botadapter.NewWithProfile(p)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mcts.Search(context.Background(), bot.NewBotState(root), root.CurrentPlayerID, a, cfg); err != nil {
			b.Fatal(err)
		}
	}
}
