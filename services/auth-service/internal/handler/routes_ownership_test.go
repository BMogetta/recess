package handler

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/ownershiptest"
)

// auth-service has no player routes today. One added later must answer 403
// when the caller is not the player in the path, or be listed here with the
// reason it is open (CLAUDE.md, Ownership checks).
var openPlayerRoutes = map[string]string{}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the test-only routes too
	r := chi.NewRouter()
	// Mount needs schemas. A player write route added later would answer 400
	// to the empty body first: make Mount accept nil schemas then.
	newHandler(newMockStore()).Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	var routes middleware.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
