package api

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// rateLimitExempt are the write routes with no per-caller rate limit, each
// with the reason. Every other POST, PUT, PATCH or DELETE route must carry
// an ActorLimiter middleware (docs/security.md, Rate Limiting).
var rateLimitExempt = map[string]string{
	"DELETE /api/v1/queue/players/{id}/state": "test-only reset, answers 404 unless TEST_MODE=true",
}

func TestWriteRoutesAreRateLimited(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := NewRouter(nil, noopAuth, nil, nil, nil)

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
