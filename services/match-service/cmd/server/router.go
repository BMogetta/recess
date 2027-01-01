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

// newRouter builds the main HTTP router, the one Traefik routes to, with the
// API router mounted at the root. pprof is never mounted here: it has its own
// internal listener (shared/profiling).
func newRouter(serviceName string, flags featureflags.Checker, ready, apiRouter http.Handler) chi.Router {
	r := chi.NewRouter()
	r.Use(sharedmw.Recoverer)
	r.Use(sharedmw.Tracing(serviceName, func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.RequestLog(func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.MaxBodySize(16 << 10)) // 16 KB
	r.Use(sharedmw.SameOrigin(config.AllowedOrigins()))
	r.Use(sharedmw.RejectNUL)
	r.Use(sharedmw.Maintenance(flags))
	r.Get("/metrics", promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{},
	).ServeHTTP)
	r.Method(http.MethodGet, health.Path, ready)

	r.Mount("/", apiRouter)
	return r
}
