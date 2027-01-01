package middleware

import (
	"bufio"
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

// captureHandler records the slog records it receives with their context.
type captureHandler struct {
	mu   sync.Mutex
	recs []slog.Record
	ctxs []context.Context
}

func (c *captureHandler) Enabled(context.Context, slog.Level) bool { return true }
func (c *captureHandler) Handle(ctx context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recs = append(c.recs, r)
	c.ctxs = append(c.ctxs, ctx)
	return nil
}
func (c *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *captureHandler) WithGroup(string) slog.Handler      { return c }

func captureLogs(t *testing.T) *captureHandler {
	t.Helper()
	h := &captureHandler{}
	prev := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return h
}

func attrs(r slog.Record) map[string]any {
	m := map[string]any{}
	r.Attrs(func(a slog.Attr) bool {
		m[a.Key] = a.Value.Any()
		return true
	})
	return m
}

func TestRequestLog_LogsMethodRouteStatusBytesAndTrace(t *testing.T) {
	useRecorder(t)
	logs := captureLogs(t)

	h := Tracing("svc", fixedRoute("/api/v1/rooms/{roomID}"))(
		RequestLog(fixedRoute("/api/v1/rooms/{roomID}"))(
			http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("hello"))
			})))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/rooms/0b6f8a0e", nil)
	req.Header.Set("traceparent", testTraceparent)
	h.ServeHTTP(httptest.NewRecorder(), req)

	if len(logs.recs) != 1 {
		t.Fatalf("got %d records, want 1", len(logs.recs))
	}
	got := attrs(logs.recs[0])
	if got["method"] != "POST" || got["route"] != "/api/v1/rooms/{roomID}" {
		t.Errorf("method/route = %v %v", got["method"], got["route"])
	}
	if got["status"] != int64(201) || got["bytes"] != int64(5) {
		t.Errorf("status/bytes = %v %v", got["status"], got["bytes"])
	}
	if _, ok := got["duration_ms"]; !ok {
		t.Error("missing duration_ms")
	}
	if strings.Contains(logs.recs[0].Message, "0b6f8a0e") {
		t.Error("raw path leaked into the message")
	}
	sc := trace.SpanContextFromContext(logs.ctxs[0])
	if !sc.IsValid() || sc.TraceID().String() != testTraceID {
		t.Errorf("log context trace = %v, want %s", sc.TraceID(), testTraceID)
	}
}

func TestRequestLog_SkipsProbesAndMetrics(t *testing.T) {
	logs := captureLogs(t)
	h := RequestLog(fixedRoute("/healthz"))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for _, p := range []string{"/healthz", "/readyz", "/metrics"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, p, nil))
	}
	if len(logs.recs) != 0 {
		t.Fatalf("got %d records, want 0", len(logs.recs))
	}
}

func TestRequestLog_DefaultsToOKAndUnmatchedRoute(t *testing.T) {
	logs := captureLogs(t)
	h := RequestLog(fixedRoute(""))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope", nil))
	got := attrs(logs.recs[0])
	if got["status"] != int64(200) || got["route"] != "unmatched" {
		t.Errorf("status/route = %v %v", got["status"], got["route"])
	}
}

func TestRequestLog_ServerErrorsLogAtError(t *testing.T) {
	logs := captureLogs(t)
	h := RequestLog(fixedRoute("/x"))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	if logs.recs[0].Level != slog.LevelError {
		t.Errorf("level = %v, want ERROR", logs.recs[0].Level)
	}
}

func TestRequestLog_SanitisesRequestDerivedValues(t *testing.T) {
	logs := captureLogs(t)
	h := RequestLog(fixedRoute("/a\nforged=1"))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequest(http.MethodGet, "/a", nil)
	req.Method = "GE\nT"
	h.ServeHTTP(httptest.NewRecorder(), req)
	got := attrs(logs.recs[0])
	for _, k := range []string{"method", "route"} {
		if s, _ := got[k].(string); strings.ContainsAny(s, "\r\n") {
			t.Errorf("%s not sanitised: %q", k, s)
		}
	}
}

type hijackRecorder struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (h *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hijacked = true
	c, _ := net.Pipe()
	return c, bufio.NewReadWriter(bufio.NewReader(&bytes.Buffer{}), bufio.NewWriter(&bytes.Buffer{})), nil
}

func TestRequestLog_KeepsHijackWorkingAndLogsUpgrade(t *testing.T) {
	logs := captureLogs(t)
	rec := &hijackRecorder{ResponseRecorder: httptest.NewRecorder()}
	h := RequestLog(fixedRoute("/ws"))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("writer lost http.Hijacker")
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ws", nil))
	if !rec.hijacked {
		t.Fatal("connection was not hijacked")
	}
	if got := attrs(logs.recs[0])["status"]; got != int64(101) {
		t.Errorf("status = %v, want 101", got)
	}
}

func TestRequestLog_HijackFailsOnPlainWriter(t *testing.T) {
	lw := &logWriter{ResponseWriter: httptest.NewRecorder()}
	if _, _, err := lw.Hijack(); err == nil {
		t.Error("want an error from a writer that cannot hijack")
	}
}
