package games_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/games/borderwatch"
	_ "github.com/recess/game-server/games/bureaucracy"
	"github.com/recess/game-server/games/centralyard"
	_ "github.com/recess/game-server/games/containmentprotocol"
	_ "github.com/recess/game-server/games/forgedprovenance"
	_ "github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// dealingGames are the games that shuffle from a deal secret. fixedDeal
// marks a game whose opening deal is the same in every game (Forged
// Provenance hands out the same tiles; its randomness comes later).
// settings pick the mode with the most random choices (Central Yard's
// standard match deals several rounds).
var dealingGames = []struct {
	id        string
	fixedDeal bool
	settings  map[string]string
}{
	{id: "borderwatch", settings: map[string]string{borderwatch.SettingGameMode: borderwatch.ModeOrders}},
	{id: "bureaucracy"},
	{id: "centralyard", settings: map[string]string{centralyard.SettingMatchMode: centralyard.ModeStandard}},
	{id: "containmentprotocol"},
	{id: "forgedprovenance", fixedDeal: true},
	{id: "rootaccess"},
}

// seats returns n players with distinct ids.
func seats(n int) []engine.Player {
	out := make([]engine.Player, n)
	for i := range out {
		out[i] = engine.Player{ID: engine.PlayerID(fmt.Sprintf("seat-%d", i))}
	}
	return out
}

// initGame creates a game as the lobby does.
func initGame(t *testing.T, g engine.Game, players []engine.Player, settings map[string]string) engine.GameState {
	t.Helper()
	var st engine.GameState
	var err error
	if si, ok := g.(engine.SettingsInitializer); ok {
		st, err = si.InitWithSettings(players, settings)
	} else {
		st, err = g.Init(players)
	}
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	return roundtrip(t, st)
}

// roundtrip returns st as the runtime reloads it from Postgres.
func roundtrip(t *testing.T, st engine.GameState) engine.GameState {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var out engine.GameState
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func encode(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func secretOf(t *testing.T, st engine.GameState) string {
	t.Helper()
	s, _ := st.Data[dealrand.StateKey].(string)
	if len(s) != 64 {
		t.Fatalf("state holds deal secret %q, want 64 hex characters", s)
	}
	return s
}

// playRandom plays up to plies random legal moves from start and returns
// every move applied and every state after one.
func playRandom(t *testing.T, g engine.Game, adapter bot.BotAdapter, start engine.GameState, plies int, rng *rand.Rand) ([]engine.Move, []engine.GameState) {
	t.Helper()
	var moves []engine.Move
	var states []engine.GameState
	st := start
	for range plies {
		if over, _ := g.IsOver(st); over {
			break
		}
		movers := engine.SimultaneousPlayers(g, st)
		if len(movers) == 0 {
			movers = []engine.PlayerID{st.CurrentPlayerID}
		}
		for _, p := range movers {
			view := st
			view.CurrentPlayerID = p
			legal := adapter.ValidMoves(bot.NewBotState(view))
			if len(legal) == 0 {
				return moves, states
			}
			payload, err := legal[rng.IntN(len(legal))].Payload()
			if err != nil {
				t.Fatal(err)
			}
			m := engine.Move{PlayerID: p, Payload: payload}
			if st, err = g.ApplyMove(st, m); err != nil {
				t.Fatalf("apply %v: %v", payload, err)
			}
			st = roundtrip(t, st)
			moves = append(moves, m)
			states = append(states, st)
		}
	}
	return moves, states
}

// TestDealSecret covers every game that shuffles from a deal secret: each
// new game draws its own secret and deal, no filtered view carries the
// secret, and the stored initial state plus the moves replay every deal.
func TestDealSecret(t *testing.T) {
	for _, dg := range dealingGames {
		t.Run(dg.id, func(t *testing.T) {
			g, err := games.Get(dg.id)
			if err != nil {
				t.Fatal(err)
			}
			spec, err := bench.Lookup(dg.id)
			if err != nil {
				t.Fatal(err)
			}
			filter, ok := g.(engine.StateFilter)
			if !ok {
				t.Fatal("a game with a deal secret must implement engine.StateFilter")
			}
			players := seats(min(max(g.MinPlayers(), 3), g.MaxPlayers()))
			settings := spec.Settings
			if dg.settings != nil {
				settings = dg.settings
			}

			a := initGame(t, g, players, settings)
			b := initGame(t, g, players, settings)
			if secretOf(t, a) == secretOf(t, b) {
				t.Fatal("two new games share a deal secret")
			}
			if !dg.fixedDeal && encode(t, dealrand.Strip(a)) == encode(t, dealrand.Strip(b)) {
				t.Fatal("two new games dealt the same cards")
			}

			secret := secretOf(t, a)
			viewers := []engine.PlayerID{"", "outsider"}
			for _, p := range players {
				viewers = append(viewers, p.ID)
			}
			adapter := spec.NewAdapter(bot.BotConfig{}, nil, 1)
			moves, states := playRandom(t, g, adapter, a, 400, rand.New(rand.NewPCG(1, 2))) //nolint:gosec // G404: reproducible test moves
			if len(moves) == 0 {
				t.Fatal("no move was played")
			}
			for i, st := range append([]engine.GameState{a}, states...) {
				for _, v := range viewers {
					view := encode(t, filter.FilterState(st, v))
					if strings.Contains(view, dealrand.StateKey) || strings.Contains(view, secret) {
						t.Fatalf("state %d: viewer %q receives the deal secret", i, v)
					}
				}
			}

			// Replay: the stored initial state and the move log give the
			// same states, later deals included.
			st := roundtrip(t, a)
			for i, m := range moves {
				if st, err = g.ApplyMove(st, m); err != nil {
					t.Fatalf("replay move %d: %v", i, err)
				}
				st = roundtrip(t, st)
				if encode(t, st) != encode(t, states[i]) {
					t.Fatalf("replay diverges at move %d", i)
				}
			}
		})
	}
}
