package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"

	"github.com/recess/shared/schemas"
)

// SchemaRegistry holds pre-compiled JSON schemas keyed by name
// (e.g. "create_room.request", "apply_move.request").
type SchemaRegistry struct {
	compiled map[string]*jsonschema.Schema
}

// NewSchemaRegistry compiles all embedded JSON schemas from shared/schemas/.
// Defs are loaded first so $ref resolution works across files.
func NewSchemaRegistry() (*SchemaRegistry, error) {
	return newSchemaRegistry(false)
}

// NewContractSchemaRegistry is NewSchemaRegistry with "format" asserted
// (date-time, uuid, ...). Under draft 2020-12 format is only an annotation
// unless asserted, while the generated Zod schemas reject a bad format, so
// response contract tests use this registry to fail where the frontend would.
func NewContractSchemaRegistry() (*SchemaRegistry, error) {
	return newSchemaRegistry(true)
}

func newSchemaRegistry(assertFormat bool) (*SchemaRegistry, error) {
	compiler := jsonschema.NewCompiler()
	compiler.Draft = jsonschema.Draft2020
	compiler.AssertFormat = assertFormat

	// Load all JSON files (defs + endpoint schemas) into the compiler.
	if err := fs.WalkDir(schemas.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		data, err := schemas.FS.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(path, "defs/") {
			if data, err = withoutID(data); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		return compiler.AddResource(path, bytes.NewReader(data))
	}); err != nil {
		return nil, err
	}

	// Compile only endpoint schemas (root-level .json files, not defs/).
	reg := &SchemaRegistry{compiled: make(map[string]*jsonschema.Schema)}
	entries, err := schemas.FS.ReadDir(".")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		schema, err := compiler.Compile(e.Name())
		if err != nil {
			return nil, err
		}
		// "create_room.request.json" → "create_room.request"
		name := strings.TrimSuffix(e.Name(), ".json")
		reg.compiled[name] = schema
	}
	return reg, nil
}

// withoutID drops a def's "$id". Defs declare "$id": "defs/<name>.json",
// which the compiler resolves against the file's own URL (already under
// defs/) and so would rebase the def to defs/defs/. Without it, a def's base
// is its file, and a def refers to a sibling def by file name
// ("$ref": "avatar_spec.json"), as gen-schema-zod.mjs also reads it.
func withoutID(data []byte) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	delete(doc, "$id")
	return json.Marshal(doc)
}

// ValidateBody returns chi middleware that validates the request body against
// the named schema. Returns 400 with structured errors on validation failure.
// The body is buffered and restored so the handler can decode it normally.
func (sr *SchemaRegistry) ValidateBody(name string) func(http.Handler) http.Handler {
	schema, ok := sr.compiled[name]
	if !ok {
		panic("validate: unknown schema " + name)
	}
	return func(next http.Handler) http.Handler {
		return &validatingHandler{schema: schema, next: next}
	}
}

// ValidateJSON validates a JSON document against the named schema. Tests use
// it to check that a handler's real response matches its response schema,
// the contract the frontend's generated Zod schema enforces.
func (sr *SchemaRegistry) ValidateJSON(name string, data []byte) error {
	schema, ok := sr.compiled[name]
	if !ok {
		return fmt.Errorf("validate: unknown schema %s", name)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("validate: invalid JSON: %w", err)
	}
	return schema.Validate(v)
}

// validatingHandler is what ValidateBody wraps around a handler. It is a
// named type so IsBodyValidator can recognize the middleware in a route's
// chain.
type validatingHandler struct {
	schema *jsonschema.Schema
	next   http.Handler
}

func (h *validatingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil {
		writeValidationError(w, http.StatusBadRequest, "failed to read request body", nil)
		return
	}

	// Restore body for the handler.
	r.Body = io.NopCloser(bytes.NewReader(body))

	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		writeValidationError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}

	if containsNUL(v) {
		writeValidationError(w, http.StatusBadRequest, "validation failed", []string{nulMessage})
		return
	}

	if err := h.schema.Validate(v); err != nil {
		var ve *jsonschema.ValidationError
		if !errors.As(err, &ve) {
			writeValidationError(w, http.StatusBadRequest, err.Error(), nil)
			return
		}
		details := flattenErrors(ve)
		writeValidationError(w, http.StatusBadRequest, "validation failed", details)
		return
	}

	h.next.ServeHTTP(w, r)
}

// IsBodyValidator reports whether mw is a ValidateBody middleware.
func IsBodyValidator(mw func(http.Handler) http.Handler) bool {
	_, ok := mw(http.NotFoundHandler()).(*validatingHandler)
	return ok
}

// Route is one registered route with its middleware chain, as a router walk
// (chi.Walk) reports it.
type Route struct {
	Method      string
	Pattern     string
	Middlewares []func(http.Handler) http.Handler
}

// RouteList collects routes from a router walk: pass its Add method as the
// walk function, as in chi.Walk(r, routes.Add).
type RouteList []Route

// Add records one route. Its signature matches chi.WalkFunc.
func (l *RouteList) Add(method, pattern string, _ http.Handler, mws ...func(http.Handler) http.Handler) error {
	*l = append(*l, Route{Method: method, Pattern: pattern, Middlewares: mws})
	return nil
}

// RouteKey is how RoutesWithoutBodyValidation names a route: "POST /path".
func RouteKey(method, pattern string) string { return method + " " + pattern }

// RoutesWithoutBodyValidation returns, sorted, the POST, PUT, PATCH and
// DELETE routes that have no ValidateBody middleware and are not listed in
// bodiless (keys as RouteKey builds them, for routes that read no body).
// stale lists the bodiless entries that match no such unvalidated route, so
// the allowlist cannot outlive the routes it excuses.
func RoutesWithoutBodyValidation(routes []Route, bodiless []string) (missing, stale []string) {
	allowed := make(map[string]bool, len(bodiless))
	for _, k := range bodiless {
		allowed[k] = false
	}
	for _, rt := range routes {
		switch rt.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			continue
		}
		if slices.ContainsFunc(rt.Middlewares, IsBodyValidator) {
			continue
		}
		key := RouteKey(rt.Method, rt.Pattern)
		if _, ok := allowed[key]; ok {
			allowed[key] = true
			continue
		}
		missing = append(missing, key)
	}
	for k, used := range allowed {
		if !used {
			stale = append(stale, k)
		}
	}
	slices.Sort(missing)
	slices.Sort(stale)
	return missing, stale
}

type validationErrorResponse struct {
	Error   string   `json:"error"`
	Details []string `json:"details,omitempty"`
}

func writeValidationError(w http.ResponseWriter, status int, msg string, details []string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so a failed body write (client gone) can
	// only be logged.
	if err := json.NewEncoder(w).Encode(validationErrorResponse{
		Error:   msg,
		Details: details,
	}); err != nil {
		slog.Warn("validate: write error response", "error", err)
	}
}

// flattenErrors extracts human-readable messages from nested validation errors.
func flattenErrors(ve *jsonschema.ValidationError) []string {
	var msgs []string
	if ve.Message != "" {
		prefix := ve.InstanceLocation
		if prefix == "" {
			prefix = "/"
		}
		msgs = append(msgs, prefix+": "+ve.Message)
	}
	for _, cause := range ve.Causes {
		msgs = append(msgs, flattenErrors(cause)...)
	}
	return msgs
}
