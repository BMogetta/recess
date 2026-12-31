// Package ownershiptest checks that a service refuses requests on another
// player's {playerID} routes (CLAUDE.md, Ownership checks).
package ownershiptest

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

var (
	// pathParam matches a chi path parameter, with or without a regexp.
	pathParam = regexp.MustCompile(`\{[^}]+\}`)
	// playerParam matches the parameter that names a player: the segment
	// after /players/, whatever the parameter is called ({playerID}, {id}).
	playerParam = regexp.MustCompile(`/players/\{[^}]+\}`)
)

// AssertPlayerRoutesForbidden sends every route in routes with a player
// path parameter (the segment after /players/, called {playerID} below),
// except those in exempt, as a player who is not that {playerID}, and fails
// unless the response is 403. Exempt keys are route
// keys ("GET /path", see middleware.RouteKey) mapped to the reason the route
// is open to other players (a public profile, an admin route, a route that
// takes identity from the token); entries that match no such route fail too,
// so the list cannot outlive the routes it excuses.
//
// The caller is injected before router runs, so pass a router built with a
// pass-through auth middleware. Write routes carry an empty JSON object; build
// the router without schemas so body validation does not answer first. The
// check must come before any store access: a handler that reads first and
// panics on a nil store shows up as a 500.
//
// Any 403 passes, whichever layer sends it: an admin route passes because the
// role gate refuses a plain player. The check proves another player is
// refused, not that the owner is served.
func AssertPlayerRoutesForbidden(t testing.TB, router http.Handler, routes []middleware.Route, exempt map[string]string) {
	t.Helper()
	caller := uuid.New()
	used := make(map[string]bool, len(exempt))
	checked := 0
	for _, rt := range routes {
		if !playerParam.MatchString(rt.Pattern) {
			continue
		}
		key := middleware.RouteKey(rt.Method, rt.Pattern)
		if _, ok := exempt[key]; ok {
			used[key] = true
			continue
		}
		checked++
		req := foreignRequest(t, rt, caller)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s answered %d to another player, want 403: check the caller owns {playerID}, or list the route in exempt with the reason it is public", key, w.Code)
		}
	}
	var stale []string
	for k := range exempt {
		if !used[k] {
			stale = append(stale, k)
		}
	}
	slices.Sort(stale)
	for _, k := range stale {
		t.Errorf("exempt lists %s, which is not a player route", k)
	}
	t.Logf("checked %d player routes, %d exempt", checked, len(used))
}

// foreignRequest builds a request for rt as caller, aimed at another
// player's resource: every path parameter gets a fresh UUID, so {playerID}
// never equals caller.
func foreignRequest(t testing.TB, rt middleware.Route, caller uuid.UUID) *http.Request {
	path := strings.TrimSuffix(rt.Pattern, "/*")
	path = pathParam.ReplaceAllStringFunc(path, func(string) string { return uuid.NewString() })
	var req *http.Request
	switch rt.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		req = httptest.NewRequestWithContext(t.Context(), rt.Method, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
	default:
		req = httptest.NewRequestWithContext(t.Context(), rt.Method, path, nil)
	}
	ctx := middleware.ContextWithPlayer(req.Context(), caller, "ownership-test", middleware.RolePlayer)
	return req.WithContext(ctx)
}
