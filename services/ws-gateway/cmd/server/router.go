package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/recess/shared/config"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
)

// routeHandlers are the authenticated endpoints of the main router.
type routeHandlers struct {
	presence http.Handler
	room     http.Handler
	player   http.Handler
}

// newRouter builds the main HTTP router, the one Traefik routes to. pprof is
// never mounted here: it has its own internal listener (shared/profiling).
func newRouter(serviceName string, flags featureflags.Checker, ready http.Handler, authMW func(http.Handler) http.Handler, hs routeHandlers) chi.Router {
	r := chi.NewRouter()
	r.Use(sharedmw.Recoverer)
	r.Use(sharedmw.Tracing(serviceName, func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.RequestLog(func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.SameOrigin(config.AllowedOrigins()))
	r.Use(sharedmw.RejectNUL)
	r.Use(sharedmw.Maintenance(flags))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	r.Method(http.MethodGet, health.Path, ready)
	r.Get("/metrics", promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{},
	).ServeHTTP)

	r.With(authMW).Method(http.MethodGet, "/api/v1/presence", hs.presence)

	r.With(authMW).Method(http.MethodGet, "/ws/rooms/{roomID}", hs.room)
	r.With(authMW).Method(http.MethodGet, "/ws/players/{playerID}", hs.player)
	return r
}
