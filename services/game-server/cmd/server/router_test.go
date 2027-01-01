package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	router := api.NewRouter(nil, nil, nil, nil, nil, nil, nil, nil, nil)
	profilingtest.AssertNotServed(t, newHandler(router, nil, nil, nil, nil, http.NotFoundHandler()))
}

// Writes from a page on another origin (a sibling subdomain included) are
// refused before any handler runs (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	h := newHandler(api.NewRouter(nil, nil, nil, nil, nil, nil, nil, nil, nil), nil, nil, nil, nil, http.NotFoundHandler())
	sameorigintest.AssertRefusesCrossSite(t, h, "/api/v1/rooms", "/api/v1/rooms/join")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/api/v1/rooms", "/api/v1/rooms/join")
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	h := newHandler(api.NewRouter(nil, nil, nil, nil, nil, nil, nil, nil, nil), nil, nil, nil, nil, http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/rooms?q=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
