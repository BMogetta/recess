package ownershiptest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/recess/shared/middleware"
)

// recorder is a testing.TB that keeps the errors instead of failing.
type recorder struct {
	testing.TB
	errs []string
}

func (r *recorder) Helper()             {}
func (r *recorder) Logf(string, ...any) {}
func (r *recorder) Errorf(format string, a ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, a...))
}

func TestAssertPlayerRoutesForbidden(t *testing.T) {
	mux := http.NewServeMux()
	// Checks ownership the canonical way.
	mux.HandleFunc("PUT /api/v1/players/{playerID}/settings", func(w http.ResponseWriter, r *http.Request) {
		caller, _ := middleware.PlayerIDFromContext(r.Context())
		if caller.String() != r.PathValue("playerID") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	// Serves anyone.
	mux.HandleFunc("GET /api/v1/players/{id}/inbox", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /api/v1/players/{id}/profile", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	routes := []middleware.Route{
		{Method: http.MethodPut, Pattern: "/api/v1/players/{playerID}/settings"},
		{Method: http.MethodGet, Pattern: "/api/v1/players/{id}/inbox"},
		{Method: http.MethodGet, Pattern: "/api/v1/players/{id}/profile"},
		{Method: http.MethodGet, Pattern: "/api/v1/games/{gameID}"},
	}
	exempt := map[string]string{
		"GET /api/v1/players/{id}/profile": "public",
		"GET /api/v1/players/{id}/gone":    "stale",
	}

	rec := &recorder{TB: t}
	AssertPlayerRoutesForbidden(rec, mux, routes, exempt)

	if len(rec.errs) != 2 {
		t.Fatalf("got %d errors, want 2: %q", len(rec.errs), rec.errs)
	}
	if !strings.HasPrefix(rec.errs[0], "GET /api/v1/players/{id}/inbox answered 200") {
		t.Errorf("first error = %q, want the unchecked inbox route", rec.errs[0])
	}
	if !strings.Contains(rec.errs[1], "GET /api/v1/players/{id}/gone") {
		t.Errorf("second error = %q, want the stale exempt entry", rec.errs[1])
	}
}
