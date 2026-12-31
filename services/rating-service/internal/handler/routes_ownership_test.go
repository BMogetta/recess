package handler

import (
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/ownershiptest"
)

// openPlayerRoutes are the player routes another player may call, with the
// reason. Every other one must answer 403 when the caller is not the player
// in the path (CLAUDE.md, Ownership checks).
var openPlayerRoutes = map[string]string{
	"GET /api/v1/players/{id}/ratings/{game_id}":         "ratings are public like the leaderboard (handlePlayerRating)",
	"GET /api/v1/players/{id}/ratings/{game_id}/history": "public like the current rating (handleRatingHistory)",
}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	r := chi.NewRouter()
	New(nil, slog.Default(), nil).RegisterRoutes(r)

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
