package handler

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/recess/shared/middleware"
)

// bodilessRoutes are the write routes that read no request body, so they
// need no schema. Every other POST, PUT, PATCH or DELETE route must carry
// the validate middleware (CLAUDE.md, JSON Schema & Zod).
var bodilessRoutes = []string{
	"POST /auth/refresh",        // refresh token cookie
	"POST /auth/logout",         // access and refresh cookies
	"POST /auth/refresh/logout", // access and refresh cookies
}

func TestBodyRoutesAreValidated(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the test-only routes too
	r := chi.NewRouter()
	newHandler(newMockStore()).Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	var routes middleware.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	missing, stale := middleware.RoutesWithoutBodyValidation(routes, bodilessRoutes)
	for _, k := range missing {
		t.Errorf("%s has no validate middleware: add a request schema, or list it in bodilessRoutes if it reads no body", k)
	}
	for _, k := range stale {
		t.Errorf("bodilessRoutes lists %s, which is not an unvalidated write route", k)
	}
}
