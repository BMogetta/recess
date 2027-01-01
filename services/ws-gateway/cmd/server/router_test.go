package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r := newRouter("ws-gateway-test", nil, ok, noopAuth, routeHandlers{presence: ok, room: ok, player: ok})
	profilingtest.AssertNotServed(t, r)
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r := newRouter("ws-gateway-test", nil, ok, noopAuth, routeHandlers{presence: ok, room: ok, player: ok})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/presence?ids=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

// ws-gateway has only GET routes today; a write route added later is refused
// cross-site like everywhere else (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r := newRouter("ws-gateway-test", nil, ok, noopAuth, routeHandlers{presence: ok, room: ok, player: ok})
	sameorigintest.AssertRefusesCrossSite(t, r, "/api/v1/presence")
	sameorigintest.AssertAllowsSameOrigin(t, r, "/api/v1/presence")
}
