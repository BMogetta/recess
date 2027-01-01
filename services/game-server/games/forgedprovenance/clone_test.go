package forgedprovenance

import (
	"encoding/json"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/schemas"
)

// reachable plays bots from a few deals and calls visit on every state.
func reachable(t *testing.T, visit func(st engine.GameState)) {
	t.Helper()
	for seed := int64(0); seed < int64(arena.Sized(6, 2)); seed++ {
		st, err := newSeededGame(players(3+int(seed%4)), seed)
		if err != nil {
			t.Fatal(err)
		}
		a := NewAdapter()
		for steps := 0; steps < arena.Sized(200, 40); steps++ {
			visit(st)
			if over, _ := game.IsOver(st); over {
				break
			}
			p := a.mover(st)
			m, err := a.Decide(bot.NewBotState(st), p)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := m.Payload()
			next, err := game.ApplyMove(st, move(p, payload))
			if err != nil {
				t.Fatal(err)
			}
			st = next
		}
	}
}

// TestClone_MatchesJSONAndSharesNothing checks the state clone on random
// reachable states. The bot decides through bot.Decider, but ApplyMove,
// Determinize and the benchmark anchors still clone, so the copy must equal
// the JSON round-trip and share nothing with its source.
func TestClone_MatchesJSONAndSharesNothing(t *testing.T) {
	a := NewAdapter()
	reachable(t, func(st engine.GameState) {
		p := a.mover(st)
		view := game.FilterState(st, p)
		for _, es := range []engine.GameState{st, roundtrip(t, st), view} {
			arena.CheckEngineClone(t, es)
			arena.CheckJSONClone(t, bot.NewBotState(es))
		}
		arena.CheckJSONClone(t, a.Determinize(bot.NewBotState(st), p))
	})
}

// TestFilterState_MatchesSharedSchema guards against drift between the
// filtered state and shared/schemas/defs/forgedprovenance_state.json, which
// the frontend types are generated from.
func TestFilterState_MatchesSharedSchema(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/forgedprovenance_state.json")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	reachable(t, func(st engine.GameState) {
		for _, viewer := range append(game.SimultaneousPlayers(st), st.CurrentPlayerID, "") {
			data := roundtrip(t, game.FilterState(st, viewer)).Data
			for _, key := range schema.Required {
				if _, ok := data[key]; !ok {
					t.Fatalf("filtered state lacks required key %q", key)
				}
			}
			for key := range data {
				if _, ok := schema.Properties[key]; !ok {
					t.Fatalf("filtered state has key %q missing from the schema", key)
				}
			}
		}
	})
}
