package handler

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/recess/shared/middleware"
)

// rateLimitExempt are the write routes with no per-caller rate limit, each
// with the reason. Every other POST, PUT, PATCH or DELETE route must carry
// an ActorLimiter middleware (docs/security.md, Rate Limiting).
var rateLimitExempt = map[string]string{
	"POST /auth/refresh":        "no authenticated caller yet (the access token may be expired); Traefik's per-IP auth limit applies",
	"POST /auth/logout":         "no authenticated caller in context (it verifies the token itself); Traefik's per-IP auth limit applies",
	"POST /auth/refresh/logout": "the same logout on the refresh cookie path; Traefik's per-IP auth limit applies",
	"POST /auth/bot-login":      "internal only (not routed by Traefik, refused through a proxy) and gated by the bot service secret",
}

func TestWriteRoutesAreRateLimited(t *testing.T) {
	t.Setenv("TEST_MODE", "true") // mount the test-only routes too
	r := chi.NewRouter()
	newHandler(newMockStore()).Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	var routes middleware.RouteList
	if err := chi.Walk(r, routes.Add); err != nil {
		t.Fatal(err)
	}
	missing, stale := middleware.RoutesWithoutRateLimit(routes, rateLimitExempt)
	for _, k := range missing {
		t.Errorf("%s has no rate limit: add a limiter middleware (sharedmw.PlayerRateLimit or AdminRateLimit), or list it in rateLimitExempt with the reason", k)
	}
	for _, k := range stale {
		t.Errorf("rateLimitExempt lists %s, which is not an unlimited write route", k)
	}
}
