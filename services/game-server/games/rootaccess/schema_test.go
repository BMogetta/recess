package rootaccess

import (
	"encoding/json"
	"math/rand"
	"slices"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/schemas"
)

// TestFilterState_MatchesSharedSchema guards against drift between the
// filtered state and shared/schemas/defs/rootaccess_state.json, which the
// frontend types are generated from: every key the server sends is declared,
// every required key is sent, and the phase enum lists exactly the phases the
// engine sets.
func TestFilterState_MatchesSharedSchema(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/rootaccess_state.json")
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
	var phase struct {
		Enum []string `json:"enum"`
	}
	if err := json.Unmarshal(schema.Properties["phase"], &phase); err != nil {
		t.Fatalf("decode phase: %v", err)
	}
	enginePhases := []string{phasePlaying, phaseDebuggerPending, phaseGameOver}
	if !slices.Equal(slices.Sorted(slices.Values(phase.Enum)), slices.Sorted(slices.Values(enginePhases))) {
		t.Fatalf("schema phases %v, engine phases %v", phase.Enum, enginePhases)
	}

	g := &RootAccess{}
	rng := rand.New(rand.NewSource(1))
	for _, n := range []int{2, 3, 5} {
		ids := []string{"p1", "p2", "p3", "p4", "p5"}[:n]
		pl := make([]engine.Player, n)
		for i, id := range ids {
			pl[i] = engine.Player{ID: engine.PlayerID(id)}
		}
		st, err := g.Init(pl)
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		for step := 0; step < 400; step++ {
			for _, viewer := range append([]string{""}, ids...) {
				b, err := json.Marshal(g.FilterState(st, engine.PlayerID(viewer)).Data)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				var data map[string]any
				if err := json.Unmarshal(b, &data); err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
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
				if p, _ := data["phase"].(string); !slices.Contains(phase.Enum, p) {
					t.Fatalf("phase %q missing from the schema enum", p)
				}
			}
			if over, _ := g.IsOver(st); over {
				break
			}
			moves := standardMoves(st)
			if getString(st.Data, "phase") == phaseDebuggerPending {
				moves = debuggerResolveMoves(st)
			}
			if len(moves) == 0 {
				t.Fatalf("no legal moves at step %d", step)
			}
			payload, err := moves[rng.Intn(len(moves))].Payload()
			if err != nil {
				t.Fatalf("decode move: %v", err)
			}
			st, err = g.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: payload})
			if err != nil {
				t.Fatalf("ApplyMove: %v", err)
			}
		}
	}
}
