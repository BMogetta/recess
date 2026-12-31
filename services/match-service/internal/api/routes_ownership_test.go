package api

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/ownershiptest"
)

// openPlayerRoutes are the player routes another player may call, with the
// reason. Every other one must answer 403 when the caller is not the player
// in the path (CLAUDE.md, Ownership checks).
var openPlayerRoutes = map[string]string{
	"DELETE /api/v1/queue/players/{id}/state": "E2E reset, served only with TEST_MODE=true and 404 otherwise (handleResetPlayer)",
}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := NewRouter(nil, noopAuth, nil, nil, nil)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
