package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/shared/tracing"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const (
	testTraceID     = "4bf92f3577b34da6a3ce929d0e0e4736"
	testParentSpan  = "00f067aa0ba902b7"
	testTraceparent = "00-" + testTraceID + "-" + testParentSpan + "-01"
)

// useRecorder installs a recording tracer provider and the W3C propagator
// (what shared/telemetry.Setup installs) for the duration of the test.
func useRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})
	return rec
}

func fixedRoute(pattern string) RouteFunc {
	return func(*http.Request) string { return pattern }
}

func TestTracing_ContinuesIncomingTraceAndNamesSpanByRoute(t *testing.T) {
	rec := useRecorder(t)

	var handlerCtxSpan trace.SpanContext
	var published map[string]string
	h := Tracing("svc", fixedRoute("/api/v1/rooms/{roomID}"))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCtxSpan = trace.SpanContextFromContext(r.Context())
		// What a handler hands to an event producer.
		published = tracing.Inject(r.Context())
		w.WriteHeader(http.StatusCreated)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/rooms/0b6f8a0e-1c2d-4e5f-8a9b-0c1d2e3f4a5b", nil)
	req.Header.Set("traceparent", testTraceparent)
	h.ServeHTTP(httptest.NewRecorder(), req)

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	s := spans[0]
	if got, want := s.Name(), "POST /api/v1/rooms/{roomID}"; got != want {
		t.Errorf("span name = %q, want %q", got, want)
	}
	if s.SpanKind() != trace.SpanKindServer {
		t.Errorf("span kind = %v, want server", s.SpanKind())
	}
	if got := s.SpanContext().TraceID().String(); got != testTraceID {
		t.Errorf("trace id = %s, want the incoming %s", got, testTraceID)
	}
	if got := s.Parent().SpanID().String(); got != testParentSpan {
		t.Errorf("parent span = %s, want the incoming %s", got, testParentSpan)
	}
	if handlerCtxSpan.SpanID() != s.SpanContext().SpanID() {
		t.Errorf("handler context does not carry the server span")
	}
	var route string
	for _, a := range s.Attributes() {
		if a.Key == "http.route" {
			route = a.Value.AsString()
		}
	}
	if route != "/api/v1/rooms/{roomID}" {
		t.Errorf("http.route = %q", route)
	}
	wantParent := "00-" + testTraceID + "-" + s.SpanContext().SpanID().String() + "-01"
	if published["traceparent"] != wantParent {
		t.Errorf("published traceparent = %q, want %q", published["traceparent"], wantParent)
	}
}

func TestTracing_StartsRootWithoutTraceparent(t *testing.T) {
	rec := useRecorder(t)
	h := Tracing("svc", fixedRoute("/x"))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	if spans[0].Parent().IsValid() {
		t.Errorf("span has a parent without an incoming traceparent")
	}
}

func TestTracing_UnmatchedRouteKeepsMethodName(t *testing.T) {
	rec := useRecorder(t)
	h := Tracing("svc", fixedRoute(""))(http.NotFoundHandler())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/players/123", nil))

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	if got := spans[0].Name(); got != http.MethodGet {
		t.Errorf("span name = %q, want the method only (never the raw path)", got)
	}
}

func TestTracing_SkipsProbesScrapesAndWebSockets(t *testing.T) {
	rec := useRecorder(t)
	called := 0
	h := Tracing("svc", fixedRoute("/ws"))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called++ }))

	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	ws := httptest.NewRequest(http.MethodGet, "/ws", nil)
	ws.Header.Set("Upgrade", "WebSocket")
	h.ServeHTTP(httptest.NewRecorder(), ws)

	if called != 4 {
		t.Fatalf("handler ran %d times, want 4", called)
	}
	if n := len(rec.Ended()); n != 0 {
		t.Fatalf("got %d spans for untraced requests, want 0", n)
	}
}
