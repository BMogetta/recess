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
	"POST /api/v1/players/{playerID}/dm": "{playerID} is the receiver; the sender comes from the token and user-service gates the DM (handleSendDM)",
}

func TestPlayerRoutesCheckOwnership(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := NewRouter(nil, nil, noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	ownershiptest.AssertPlayerRoutesForbidden(t, r, routes, openPlayerRoutes)
}
