package api

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// bodilessRoutes are the write routes that read no request body, so they
// need no schema. Every other POST, PUT, PATCH or DELETE route must carry
// the validate middleware (CLAUDE.md, JSON Schema & Zod).
var bodilessRoutes = []string{
	"POST /api/v1/queue",
	"DELETE /api/v1/queue",
	"DELETE /api/v1/queue/players/{id}/state",
}

func TestBodyRoutesAreValidated(t *testing.T) {
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := NewRouter(nil, noopAuth, schemas, nil, nil)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	missing, stale := sharedmw.RoutesWithoutBodyValidation(routes, bodilessRoutes)
	for _, k := range missing {
		t.Errorf("%s has no validate middleware: add a request schema, or list it in bodilessRoutes if it reads no body", k)
	}
	for _, k := range stale {
		t.Errorf("bodilessRoutes lists %s, which is not an unvalidated write route", k)
	}
}
