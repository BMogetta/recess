// Package profilingtest holds the test helper every service uses to prove
// its main router does not serve the pprof endpoints.
package profilingtest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Paths are pprof endpoints a main router must answer with 404.
var Paths = []string{
	"/debug/pprof/",
	"/debug/pprof/heap",
	"/debug/pprof/allocs",
	"/debug/pprof/goroutine",
	"/debug/pprof/cmdline",
	"/debug/pprof/symbol",
	// A router that served these would block for a second, then fail.
	"/debug/pprof/profile?seconds=1",
	"/debug/pprof/trace?seconds=1",
}

// AssertNotServed fails t unless h answers every path in Paths with 404 and
// without the pprof index page.
func AssertNotServed(t testing.TB, h http.Handler) {
	t.Helper()
	for _, p := range Paths {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s on the main router: status %d, want 404", p, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "Types of profiles available") {
			t.Errorf("GET %s on the main router served the pprof index", p)
		}
	}
}
