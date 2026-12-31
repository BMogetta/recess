package handler

import (
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// The rating API is read-only today. A write route with a body added later
// must carry the validate middleware (CLAUDE.md, JSON Schema & Zod).
func TestBodyRoutesAreValidated(t *testing.T) {
	r := chi.NewRouter()
	New(nil, slog.Default(), nil).RegisterRoutes(r)

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	missing, _ := sharedmw.RoutesWithoutBodyValidation(routes, nil)
	for _, k := range missing {
		t.Errorf("%s has no validate middleware: add a request schema", k)
	}
}
