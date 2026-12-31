package api_test

import (
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/ownershiptest"
)

// openPlayerRoutes are the {playerID} routes another player may call, with
// the reason. Every other one must answer 403 when the caller is not
// {playerID} (CLAUDE.md, Ownership checks).
var openPlayerRoutes = map[string]string{
	"GET /api/v1/players/{playerID}/stats":       "stats are public, opponents view each other's history (handleGetPlayerStats)",
	"GET /api/v1/players/{playerID}/stats/games": "per game stats are public like the totals (handleListPlayerGameStats)",
	"GET /api/v1/players/{playerID}/matches":     "match history is public, opponents view each other's history (handleListPlayerMatches)",
}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the debug routes too
	r, _ := newTestRouter(t)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
