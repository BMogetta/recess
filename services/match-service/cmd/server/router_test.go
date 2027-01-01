package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/recess/match-service/internal/api"
	"github.com/recess/shared/middleware/sameorigintest"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := newRouter("match-service-test", nil, http.NotFoundHandler(),
		api.NewRouter(nil, noopAuth, nil, nil, nil))
	profilingtest.AssertNotServed(t, r)
}

// The server span takes the full route pattern across the mounted API
// router and continues the caller's trace.
func TestMainRouterTracesWithRoutePattern(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	api := chi.NewRouter()
	api.Get("/api/v1/queue/{gameID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	r := newRouter("match-service-test", nil, http.NotFoundHandler(), api)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/queue/tictactoe", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	r.ServeHTTP(httptest.NewRecorder(), req)

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	if got, want := spans[0].Name(), "GET /api/v1/queue/{gameID}"; got != want {
		t.Errorf("span name = %q, want %q", got, want)
	}
	if got := spans[0].SpanContext().TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("trace id = %s, want the incoming one", got)
	}
}

// Writes from a page on another origin (a sibling subdomain included) are
// refused before any handler runs (sharedmw.SameOrigin).
func TestMainRouterRefusesCrossSiteWrites(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("match-service-test", nil, http.NotFoundHandler(), api.NewRouter(nil, noopAuth, nil, nil, nil))
	sameorigintest.AssertRefusesCrossSite(t, h, "/api/v1/queue", "/api/v1/queue/accept")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/api/v1/queue", "/api/v1/queue/accept")
}

// A NUL character in the URL is a 400 before any handler runs
// (sharedmw.RejectNUL).
func TestMainRouterRejectsNULInURL(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := newRouter("match-service-test", nil, http.NotFoundHandler(), api.NewRouter(nil, noopAuth, nil, nil, nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/queue?q=a%00b", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
