package api

import (
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/ownershiptest"
)

// openPlayerRoutes are the {playerID} routes another player may call, with
// the reason. Every other one must answer 403 when the caller is not
// {playerID} (CLAUDE.md, Ownership checks).
var openPlayerRoutes = map[string]string{}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	r := chi.NewRouter()
	New(nil, nil, noopExecutor{}, slog.Default()).RegisterRoutes(r)

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
