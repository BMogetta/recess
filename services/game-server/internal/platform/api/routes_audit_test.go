package api_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/recess/game-server/internal/platform/api"
	sharedmw "github.com/recess/shared/middleware"
)

// unauditedAdminWrites lists admin write routes that need no audit record,
// each with the reason. Every other admin write route must carry
// sharedmw.Audited.
var unauditedAdminWrites = map[string]string{}

// An admin route is anything under /admin/ or behind requireRole.
func isAdminRoute(rt sharedmw.Route) bool {
	return sharedmw.IsAdminPath(rt.Pattern) || slices.ContainsFunc(rt.Middlewares, api.IsRoleGate)
}

func TestAdminWriteRoutesAreAudited(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the debug routes too
	r, _ := newTestRouter(t)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	var admin int
	for _, rt := range routes {
		if isAdminRoute(rt) && rt.Method != http.MethodGet {
			admin++
		}
	}
	if admin == 0 {
		t.Fatal("found no admin write routes: the route walk or isAdminRoute is broken")
	}
	missing, stale := sharedmw.RoutesWithoutAudit(routes, isAdminRoute, unauditedAdminWrites)
	for _, k := range missing {
		t.Errorf("%s is an admin write route without sharedmw.Audited: record the action, or list it in unauditedAdminWrites with the reason", k)
	}
	for _, k := range stale {
		t.Errorf("unauditedAdminWrites lists %s, which is not an unaudited admin write route", k)
	}
}
