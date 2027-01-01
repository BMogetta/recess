package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/auth-service/internal/handler"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := handler.New(nil, nil, "", "", handler.Keys{}, true, nil)
	r := newRouter("auth-service-test", h, noopAuth, schemas, http.NotFoundHandler())
	profilingtest.AssertNotServed(t, r)
}

// Writes from a page on another origin (a sibling subdomain included) are
// refused before any handler runs (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("auth-service-test", handler.New(nil, nil, "", "", handler.Keys{}, true, nil), noopAuth, schemas, http.NotFoundHandler())
	sameorigintest.AssertRefusesCrossSite(t, h, "/auth/logout", "/auth/refresh")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/auth/logout", "/auth/refresh")
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("auth-service-test", handler.New(nil, nil, "", "", handler.Keys{}, true, nil), noopAuth, schemas, http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/logout?q=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
