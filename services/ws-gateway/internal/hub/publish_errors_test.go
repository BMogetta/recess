package hub

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/trace"
)

// traceLogs records each log message with the trace id of the context it was
// logged with.
type traceLogs struct {
	mu   sync.Mutex
	logs map[string]trace.TraceID
}

func (h *traceLogs) Enabled(context.Context, slog.Level) bool { return true }
func (h *traceLogs) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *traceLogs) WithGroup(string) slog.Handler            { return h }
func (h *traceLogs) Handle(ctx context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logs[r.Message] = trace.SpanContextFromContext(ctx).TraceID()
	return nil
}

func (h *traceLogs) traceOf(msg string) (trace.TraceID, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id, ok := h.logs[msg]
	return id, ok
}

func captureTraceLogs(t *testing.T) *traceLogs {
	t.Helper()
	h := &traceLogs{logs: map[string]trace.TraceID{}}
	prev := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return h
}

// A failed publish is logged with the caller's trace, so the error line
// links to the request that produced the event.
func TestPublishFailuresAreLoggedWithTheCallerTrace(t *testing.T) {
	logs := captureTraceLogs(t)
	_, tracer := installTracing(t)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	h := New(rdb)
	mr.Close()

	ctx, span := tracer.Start(context.Background(), "request")
	defer span.End()
	want := span.SpanContext().TraceID()

	h.Publish(ctx, uuid.New(), Event{Type: "move_applied"})
	h.PublishToPlayer(ctx, uuid.New(), Event{Type: "notification"})
	h.PublishToPlayer(ctx, uuid.New(), Event{Type: "bad", Payload: make(chan int)})

	for _, msg := range []string{"hub: redis publish room", "hub: redis publish player", "hub: marshal player event"} {
		got, ok := logs.traceOf(msg)
		if !ok {
			t.Errorf("%q not logged", msg)
			continue
		}
		if got != want {
			t.Errorf("%q logged with trace %s, want %s", msg, got, want)
		}
	}

	delete(logs.logs, "hub: redis publish room")
	h.PublishParticipants(ctx, uuid.New(), Event{Type: "hand"})
	if got, ok := logs.traceOf("hub: redis publish room"); !ok || got != want {
		t.Errorf("participants publish failure not logged with the caller trace")
	}
}
