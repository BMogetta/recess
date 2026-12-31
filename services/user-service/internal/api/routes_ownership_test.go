package api

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/ownershiptest"
)

// openPlayerRoutes are the {playerID} routes another player may call, with
// the reason. Every other one must answer 403 when the caller is not
// {playerID} (CLAUDE.md, Ownership checks).
var openPlayerRoutes = map[string]string{
	"GET /api/v1/players/{playerID}/profile":      "public profile fields, shown to other players (handleGetProfile)",
	"GET /api/v1/players/{playerID}/achievements": "achievements are shown on public profiles (handleListAchievements)",
}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := NewRouter(nil, nil, noopAuth, nil, nil)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
