package bench_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// midGame deals seed and plays up to plies random legal moves, so the
// discard piles and the public knowledge about hands are no longer empty.
func midGame(t *testing.T, g bench.Game, seed int64, plies int) engine.GameState {
	t.Helper()
	st, err := g.Deal(seed, []engine.Player{{ID: "p1"}, {ID: "p2"}}, g.Settings)
	if err != nil {
		t.Fatal(err)
	}
	walker := g.NewAdapter(bot.BotConfig{}, nil, seed)
	rng := rand.New(rand.NewSource(seed))
	for i := 0; i < plies; i++ {
		if over, _ := g.Game.IsOver(st); over {
			break
		}
		moves := walker.ValidMoves(bot.NewBotState(st))
		if len(moves) == 0 {
			break
		}
		p, err := moves[rng.Intn(len(moves))].Payload()
		if err != nil {
			t.Fatal(err)
		}
		if st, err = g.Game.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: p}); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

// worldsHash determinizes each state n times for its current player with
// one adapter and hashes every world.
func worldsHash(t *testing.T, g bench.Game, values bench.Values, seed int64, states []engine.GameState, n int) string {
	t.Helper()
	cfg, err := bench.BotConfig(g, "medium", values)
	if err != nil {
		t.Fatal(err)
	}
	a := g.NewAdapter(cfg, values, seed)
	h := sha256.New()
	for _, st := range states {
		for i := 0; i < n; i++ {
			w := a.Determinize(bot.NewBotState(st), st.CurrentPlayerID).EngineState()
			// Root Access's public last_play was added to the state after
			// these hashes were recorded. It is copied from the observed
			// state, never sampled, so it is left out of the hash.
			delete(w.Data, "last_play")
			b, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// The memory axis must not change a bot with full memory: these hashes
// were recorded before the axis existed (and again when deals moved to the
// deal secret), and memory = 1 (or no memory parameter at all) must sample
// exactly the same worlds from the same seed.
func TestDeterminize_FullMemoryReplaysTheWorldsOfBeforeTheAxis(t *testing.T) {
	golden := map[string]string{
		"borderwatch": "2b00acdb3e3db165493f422f339b208f9aa380f1f4a4ad564a028f9f9f2a2b2d", // gitleaks:allow (world hash, not a secret)
		"centralyard": "fdef5dff673b734749922b7d3d0820aac3ce68a13d2e5ca8977472bbdd24358e", // gitleaks:allow (world hash, not a secret)
		"rootaccess":  "d555f24812ed8388da7074417436fd22ea0e5236838e05a91a318a5a0fca56bf", // gitleaks:allow (world hash, not a secret)
	}
	for game, want := range golden {
		t.Run(game, func(t *testing.T) {
			g := lookup(t, game)
			var states []engine.GameState
			for i, plies := range []int{6, 14, 24} {
				states = append(states, midGame(t, g, int64(40+i), plies))
			}
			for _, values := range []bench.Values{nil, {"memory": 1}} {
				if got := worldsHash(t, g, values, 7, states, 25); got != want {
					t.Errorf("values %v: worlds hash %s, want %s", values, got, want)
				}
			}
		})
	}
}

// A forgetful bot still samples reproducibly: the same seed gives the same
// worlds, so benchmark runs replay. Forgetting changes the worlds.
func TestDeterminize_ForgettingIsSeeded(t *testing.T) {
	for _, game := range []string{"borderwatch", "centralyard", "rootaccess"} {
		t.Run(game, func(t *testing.T) {
			g := lookup(t, game)
			states := []engine.GameState{midGame(t, g, 3, 12), midGame(t, g, 4, 24)}
			half := bench.Values{"memory": 0.5}
			a := worldsHash(t, g, half, 7, states, 25)
			if b := worldsHash(t, g, half, 7, states, 25); a != b {
				t.Fatal("the same seed sampled different worlds")
			}
			if a == worldsHash(t, g, half, 8, states, 25) {
				t.Error("a different seed sampled the same worlds")
			}
			if a == worldsHash(t, g, nil, 7, states, 25) {
				t.Error("memory 0.5 sampled the same worlds as full memory")
			}
		})
	}
}

// Worlds of a bot that forgets everything may hold duplicates of played
// cards; searches and rollouts over them must still return a legal move.
func TestSearch_FullForgettingStillPlays(t *testing.T) {
	for _, game := range []string{"borderwatch", "centralyard", "rootaccess"} {
		t.Run(game, func(t *testing.T) {
			g := lookup(t, game)
			values := bench.Values{"memory": 0, "iterations": 150, "determinizations": 10}
			cfg, err := bench.BotConfig(g, "medium", values)
			if err != nil {
				t.Fatal(err)
			}
			for i, plies := range []int{10, 20, 30} {
				st := midGame(t, g, int64(60+i), plies)
				if over, _ := g.Game.IsOver(st); over {
					continue
				}
				a := g.NewAdapter(cfg, values, int64(i))
				m, err := mcts.Search(context.Background(), bot.NewBotState(st), st.CurrentPlayerID, a, cfg)
				if err != nil {
					t.Fatal(err)
				}
				p, err := m.Payload()
				if err != nil {
					t.Fatal(err)
				}
				if err := g.Game.ValidateMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: p}); err != nil {
					t.Fatalf("plies %d: search returned an illegal move %s: %v", plies, m, err)
				}
			}
		})
	}
}
