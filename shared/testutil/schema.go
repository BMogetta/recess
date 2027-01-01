package testutil

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/schemas"
)

// contractRegistry compiles every schema once per test binary, with "format"
// asserted, as the frontend's generated Zod schemas do.
var contractRegistry = sync.OnceValues(sharedmw.NewContractSchemaRegistry)

// CheckResponseSchema fails t unless rec holds a 2xx response whose body
// matches the named response schema ("list_rooms.response"). Call it on the
// recorder of a real handler, so a nil slice, a renamed field or a new enum
// value fails here instead of as a SchemaError in the UI.
// shared/schemas checks that every response schema is named in some call.
func CheckResponseSchema(t testing.TB, schema string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code < 200 || rec.Code > 299 {
		t.Fatalf("%s: expected a 2xx response, got %d: %s", schema, rec.Code, rec.Body.String())
	}
	reg, err := contractRegistry()
	if err != nil {
		t.Fatalf("compile schemas: %v", err)
	}
	body, err := dropNullableRefs(schema, rec.Body.Bytes())
	if err != nil {
		t.Fatalf("%s: %v\nbody: %s", schema, err, rec.Body.String())
	}
	if err := reg.ValidateJSON(schema, body); err != nil {
		t.Errorf("response does not match %s: %v\nbody: %s", schema, err, rec.Body.String())
	}
}

// dropNullableRefs removes the top-level null values the generated Zod
// schema accepts and JSON Schema does not: scripts/gen-schema-zod.mjs makes
// an optional "$ref" property of an endpoint schema nullish, because Go
// writes a nil struct pointer as null.
func dropNullableRefs(schema string, body []byte) ([]byte, error) {
	raw, err := schemas.FS.ReadFile(schema + ".json")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Properties map[string]struct {
			Ref string `json:"$ref"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil {
		return body, nil // not an object: validate as is
	}
	changed := false
	for key, prop := range doc.Properties {
		if prop.Ref != "" && !slices.Contains(doc.Required, key) && string(obj[key]) == "null" {
			delete(obj, key)
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return json.Marshal(obj)
}
