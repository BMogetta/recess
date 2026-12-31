package api

import (
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// unauditedAdminWrites lists admin write routes that need no audit record,
// each with the reason. notification-service has no admin routes today; one
// added under /admin/ must carry sharedmw.Audited or be listed here.
var unauditedAdminWrites = map[string]string{}

func TestAdminWriteRoutesAreAudited(t *testing.T) {
	r := chi.NewRouter()
	New(nil, nil, noopExecutor{}, slog.Default()).RegisterRoutes(r)

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	isAdmin := func(rt sharedmw.Route) bool { return sharedmw.IsAdminPath(rt.Pattern) }
	missing, stale := sharedmw.RoutesWithoutAudit(routes, isAdmin, unauditedAdminWrites)
	for _, k := range missing {
		t.Errorf("%s is an admin write route without sharedmw.Audited: record the action, or list it in unauditedAdminWrites with the reason", k)
	}
	for _, k := range stale {
		t.Errorf("unauditedAdminWrites lists %s, which is not an unaudited admin write route", k)
	}
}
