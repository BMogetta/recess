package handler

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/recess/shared/middleware"
)

// unauditedAdminWrites lists admin write routes that need no audit record,
// each with the reason. auth-service has no admin routes today; one added
// under /admin/ must carry middleware.Audited or be listed here.
var unauditedAdminWrites = map[string]string{}

func TestAdminWriteRoutesAreAudited(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the test-only routes too
	r := chi.NewRouter()
	newHandler(newMockStore()).Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	var routes middleware.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	isAdmin := func(rt middleware.Route) bool { return middleware.IsAdminPath(rt.Pattern) }
	missing, stale := middleware.RoutesWithoutAudit(routes, isAdmin, unauditedAdminWrites)
	for _, k := range missing {
		t.Errorf("%s is an admin write route without middleware.Audited: record the action, or list it in unauditedAdminWrites with the reason", k)
	}
	for _, k := range stale {
		t.Errorf("unauditedAdminWrites lists %s, which is not an unaudited admin write route", k)
	}
}
