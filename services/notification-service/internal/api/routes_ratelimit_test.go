package api

import (
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// rateLimitExempt are the write routes with no per-caller rate limit, each
// with the reason. Every other POST, PUT, PATCH or DELETE route must carry
// an ActorLimiter middleware (docs/security.md, Rate Limiting).
var rateLimitExempt = map[string]string{}

func TestWriteRoutesAreRateLimited(t *testing.T) {
	r := chi.NewRouter()
	New(nil, nil, noopExecutor{}, slog.Default()).RegisterRoutes(r)

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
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
