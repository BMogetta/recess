package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/services/chat-service/internal/api"
	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := api.NewRouter(nil, nil, noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil)
	profilingtest.AssertNotServed(t, newHandler(router, nil, nil, nil, http.NotFoundHandler()))
}

// Writes from a page on another origin (a sibling subdomain included) are
// refused before any handler runs (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newHandler(api.NewRouter(nil, nil, noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil), nil, nil, nil, http.NotFoundHandler())
	sameorigintest.AssertRefusesCrossSite(t, h, "/api/v1/rooms/r1/messages", "/api/v1/players/p1/dm")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/api/v1/rooms/r1/messages", "/api/v1/players/p1/dm")
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newHandler(api.NewRouter(nil, nil, noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil), nil, nil, nil, http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/rooms/r1/messages?q=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
