package main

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
	"GET /ws/players/{playerID}": "the socket subscribes the token's player and ignores the path segment (handler.PlayerHandler)",
}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	// The handlers are stubs, so this only guards the route shape: a new
	// player route must be listed in openPlayerRoutes or tested with its real
	// handler.
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r := newRouter("ws-gateway-test", nil, ok, noopAuth, routeHandlers{presence: ok, room: ok, player: ok})

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
