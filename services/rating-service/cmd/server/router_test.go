package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	httphandler "github.com/recess/rating-service/internal/handler"
	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := newRouter("rating-service-test", nil, http.NotFoundHandler(), noopAuth,
		httphandler.New(nil, slog.Default(), nil))
	profilingtest.AssertNotServed(t, r)
}

// Writes from a page on another origin (a sibling subdomain included) are
// refused before any handler runs (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("rating-service-test", nil, http.NotFoundHandler(), noopAuth, httphandler.New(nil, slog.Default(), nil))
	sameorigintest.AssertRefusesCrossSite(t, h, "/api/v1/players/p1/ratings/tictactoe")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/api/v1/players/p1/ratings/tictactoe")
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("rating-service-test", nil, http.NotFoundHandler(), noopAuth, httphandler.New(nil, slog.Default(), nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/players/p1/ratings/tictactoe?q=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
