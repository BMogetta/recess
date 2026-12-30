package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/recess/game-server/games"
	"github.com/recess/shared/schemas"
)

// The profile "favorite game" field only accepts ids from defs/game_id.json.
// This binary registers every game through its blank imports, so the two
// lists must match: adding or removing a game means updating the schema.
func TestGameIDSchemaMatchesRegistry(t *testing.T) {
	raw, err := schemas.FS.ReadFile("defs/game_id.json")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	var doc struct {
		Enum []string `json:"enum"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse schema: %v", err)
	}

	registered := make([]string, 0)
	for _, g := range games.All() {
		registered = append(registered, g.ID())
	}
	slices.Sort(registered)
	schemaIDs := slices.Clone(doc.Enum)
	slices.Sort(schemaIDs)

	if !slices.Equal(registered, schemaIDs) {
		t.Fatalf("defs/game_id.json lists %v but the server registers %v", schemaIDs, registered)
	}
}
