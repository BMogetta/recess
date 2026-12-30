package borderwatch

import (
	"encoding/json"
	"math/rand"
	"testing"

	"github.com/recess/shared/schemas"
)

// TestFilterState_MatchesSharedSchema guards against drift between the
// filtered state and shared/schemas/defs/borderwatch_state.json, which the
// frontend types are generated from.
func TestFilterState_MatchesSharedSchema(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/borderwatch_state.json")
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
	rng := rand.New(rand.NewSource(1))
	for _, mode := range []string{ModeBase, ModeOrders} {
		st := mustNewGame(t, mode, 4)
		for step := 0; step < 300; step++ {
			for _, viewer := range []string{alice, bob, ""} {
				data := roundtrip(t, game.FilterState(st, engineID(viewer))).Data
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
			if over, _ := game.IsOver(st); over {
				break
			}
			tb := tableOf(t, st)
			ms := allLegalMoves(&tb, int(tb.current))
			payload, _ := ms[rng.Intn(len(ms))].Payload()
			st = mustApply(t, st, string(st.CurrentPlayerID), payload)
		}
	}
}
