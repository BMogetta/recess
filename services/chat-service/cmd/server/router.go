package main

import (
	"net/http"

	"github.com/recess/services/chat-service/internal/api"
	"github.com/recess/shared/config"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
)

// newHandler wraps the API router into the handler the HTTP server serves,
// the one Traefik routes to. pprof is never mounted here: it has its own
// internal listener (shared/profiling).
func newHandler(router http.Handler, flags featureflags.Checker, verifier *sharedmw.TokenVerifier, denylist sharedmw.SessionDenylist, ready http.Handler) http.Handler {
	handler := sharedmw.Maintenance(flags,
		sharedmw.WithAdminExemption(verifier, denylist, api.IsModerationRoute))(router)
	handler = sharedmw.RejectNUL(sharedmw.SameOrigin(config.AllowedOrigins())(handler))
	return health.Mount(handler, ready)
}
