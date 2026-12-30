package centralyard

import (
	"encoding/json"
	"testing"

	"github.com/recess/shared/schemas"
)

// TestFilterState_MatchesSharedSchema guards against drift between the
// filtered state and shared/schemas/defs/centralyard_state.json, which the
// frontend types are generated from.
func TestFilterState_MatchesSharedSchema(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/centralyard_state.json")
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

	mid := midGameStates(t, 8, 30)
	finished := mustApply(t, endRoundState(t, scenario{mode: ModeQuick}, false, false), alice, sell(GoodCigs, 1))
	for _, st := range append(mid, finished) {
		data := roundtrip(t, game.FilterState(st, alice)).Data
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
}
