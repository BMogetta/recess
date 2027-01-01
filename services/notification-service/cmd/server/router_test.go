package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/notification-service/internal/api"
	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := newRouter("notification-service-test", nil, http.NotFoundHandler(), noopAuth,
		api.New(nil, nil, nil, slog.Default()))
	profilingtest.AssertNotServed(t, r)
}

// Writes from a page on another origin (a sibling subdomain included) are
// refused before any handler runs (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("notification-service-test", nil, http.NotFoundHandler(), noopAuth, api.New(nil, nil, nil, slog.Default()))
	sameorigintest.AssertRefusesCrossSite(t, h, "/api/v1/notifications/n1/read", "/api/v1/notifications/n1/accept")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/api/v1/notifications/n1/read", "/api/v1/notifications/n1/accept")
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("notification-service-test", nil, http.NotFoundHandler(), noopAuth, api.New(nil, nil, nil, slog.Default()))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/notifications/n1/read?q=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
