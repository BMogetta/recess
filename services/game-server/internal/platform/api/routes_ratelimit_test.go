package api_test

import (
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// rateLimitExempt are the write routes with no per-caller rate limit, each
// with the reason. Every other POST, PUT, PATCH or DELETE route must carry
// an ActorLimiter middleware (docs/security.md, Rate Limiting).
var rateLimitExempt = map[string]string{
	"POST /api/v1/sessions/{sessionID}/move":                "per-IP move limit (rl:move:{ip}, 60 per minute) on top of the global per-IP limit; turns pace moves",
	"POST /api/v1/sessions/{sessionID}/debug/load-state":    "debug route, mounted only with TEST_MODE or ALLOW_DEBUG_SCENARIOS",
	"POST /api/v1/sessions/{sessionID}/debug/load-scenario": "debug route, mounted only with TEST_MODE or ALLOW_DEBUG_SCENARIOS",
}

func TestWriteRoutesAreRateLimited(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the debug routes too
	r, _ := newTestRouter(t)

	var routes sharedmw.RouteList
	if err := chi.Walk(r.(chi.Routes), routes.Add); err != nil {
		t.Fatal(err)
	}
	missing, stale := sharedmw.RoutesWithoutRateLimit(routes, rateLimitExempt)
	for _, k := range missing {
		t.Errorf("%s has no rate limit: add a limiter middleware (sharedmw.PlayerRateLimit or AdminRateLimit), or list it in rateLimitExempt with the reason", k)
	}
	for _, k := range stale {
		t.Errorf("rateLimitExempt lists %s, which is not an unlimited write route", k)
	}
}
