package containmentprotocol

import (
	"encoding/json"
	"testing"

	"github.com/recess/shared/schemas"
)

// TestFilterState_MatchesSharedSchema guards against drift between the
// filtered state and shared/schemas/defs/containmentprotocol_state.json,
// which the frontend types are generated from.
func TestFilterState_MatchesSharedSchema(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/containmentprotocol_state.json")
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
	start, _ := newSeededGame(players(3), VariantAdvanced, 11)
	mid := mustApply(t, start, pid(0), valueClue(pid(1), int(tableOf(t, start).Hands[1][0].Value)))
	mid = mustApply(t, mid, pid(1), play(tableOf(t, mid).Hands[1][0].ID))
	for _, st := range []map[string]any{start.Data, mid.Data} {
		data := roundtrip(t, game.FilterState(stateFromData(st), pid(0))).Data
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
