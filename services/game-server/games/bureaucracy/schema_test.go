package bureaucracy

import (
	"encoding/json"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/schemas"
)

// TestFilterState_MatchesSharedSchema guards against drift between the
// filtered state and shared/schemas/defs/bureaucracy_state.json, which the
// frontend types are generated from.
func TestFilterState_MatchesSharedSchema(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/bureaucracy_state.json")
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
	start := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
	mid := mustApply(t, start, pid(0), offer(cid(tax, 0), pid(1), tax))
	judged := mustApply(t, mid, pid(1), judge(verdictFalse))
	for _, st := range []engine.GameState{start, mid, judged} {
		for _, viewer := range []engine.PlayerID{pid(0), pid(1), ""} {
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
	}
}
