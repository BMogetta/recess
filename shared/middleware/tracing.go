package middleware

import (
	"net/http"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// RouteFunc returns the route pattern that matched r (for chi,
// chi.RouteContext(r.Context()).RoutePattern()), or "" when none matched.
// The tracing middleware calls it after the handler ran, when the router
// has finished matching. It is a parameter so this module does not depend
// on a router.
type RouteFunc func(r *http.Request) string

// untracedPaths are probe and scrape endpoints: a span per Kubernetes probe
// or Prometheus scrape would bury the request traces.
var untracedPaths = map[string]bool{
	"/healthz": true,
	"/readyz":  true,
	"/metrics": true,
}

// Tracing starts a server span for every request, as the child of the
// trace context in the incoming traceparent header (the browser sends one),
// so the handler, its database queries and the events it publishes join
// the caller's trace. The span is named "<method> <route pattern>" once the
// router has matched, never after the raw path, which carries ids.
//
// WebSocket upgrades are not traced: the span would last as long as the
// connection.
//
// Mount it first on the service's root router, after the panic recoverer,
// so every handler and middleware below runs inside the span.
func Tracing(service string, route RouteFunc) func(http.Handler) http.Handler {
	otelMW := otelhttp.NewMiddleware(service,
		// otelhttp calls the formatter when the request starts (no route
		// matched yet, so the name is the method) and again once the handler
		// returns when the router set r.Pattern (chi does).
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return spanName(r, route(r))
		}),
		otelhttp.WithFilter(func(r *http.Request) bool {
			return !untracedPaths[r.URL.Path] && !isWebSocketUpgrade(r)
		}),
	)
	return func(next http.Handler) http.Handler {
		named := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
			pattern := route(r)
			if pattern == "" {
				return
			}
			span := trace.SpanFromContext(r.Context())
			span.SetName(spanName(r, pattern))
			routeAttr := attribute.String("http.route", pattern)
			span.SetAttributes(routeAttr)
			if labeler, ok := otelhttp.LabelerFromContext(r.Context()); ok {
				labeler.Add(routeAttr)
			}
		})
		return otelMW(named)
	}
}

// spanName is "<method> <route pattern>", or the method alone when no route
// matched: the raw path carries ids and would make every span name unique.
func spanName(r *http.Request, pattern string) string {
	if pattern == "" {
		return r.Method
	}
	return r.Method + " " + pattern
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}
