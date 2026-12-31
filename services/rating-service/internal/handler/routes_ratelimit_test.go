package handler

import (
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5"
	sharedmw "github.com/recess/shared/middleware"
)

// The rating API is read-only today. A write route added later must carry an
// ActorLimiter middleware (docs/security.md, Rate Limiting).
func TestWriteRoutesAreRateLimited(t *testing.T) {
	r := chi.NewRouter()
	New(nil, slog.Default(), nil).RegisterRoutes(r)

	var routes sharedmw.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	missing, _ := sharedmw.RoutesWithoutRateLimit(routes, nil)
	for _, k := range missing {
		t.Errorf("%s has no rate limit: add a limiter middleware (sharedmw.PlayerRateLimit or AdminRateLimit)", k)
	}
}
