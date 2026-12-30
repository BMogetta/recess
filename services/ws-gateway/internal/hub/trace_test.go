package hub

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	sharedws "github.com/recess/shared/ws"
)

func installTracing(t *testing.T) (*tracetest.SpanRecorder, trace.Tracer) {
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
	return rec, tp.Tracer("test")
}

func newRedisHub(t *testing.T) *Hub {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return New(rdb)
}

// stopListener cancels a channel listener without touching the client
// indexes. Unsubscribe* would mutate the per-channel client set that a
// fan-out may still be iterating (fanout reads it after dropping the lock),
// which the race detector flags; that pre-existing hazard is out of scope here.
func stopListener(h *Hub, cancels map[uuid.UUID]context.CancelFunc, id uuid.UUID) {
	h.mu.Lock()
	h.pmu.Lock()
	cancel := cancels[id]
	h.pmu.Unlock()
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// waitSubscribed waits until the hub's listener holds a subscription on channel.
func waitSubscribed(t *testing.T, h *Hub, channel string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n, err := h.rdb.PubSubNumSub(context.Background(), channel).Result()
		if err == nil && n[channel] > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("listener never subscribed to %s", channel)
}

func waitFanoutSpan(t *testing.T, rec *tracetest.SpanRecorder, name string, traceID trace.TraceID) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, s := range rec.Ended() {
			if s.Name() == name && s.SpanKind() == trace.SpanKindConsumer {
				if s.SpanContext().TraceID() != traceID {
					t.Fatalf("%s trace = %s, want %s", name, s.SpanContext().TraceID(), traceID)
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s consumer span", name)
}

func TestPlayerChannel_TraceContinuesAndIsStrippedForClients(t *testing.T) {
	rec, tr := installTracing(t)
	h := newRedisHub(t)
	playerID := uuid.New()
	c := newTestClient(h, uuid.Nil, playerID, false)
	h.SubscribePlayer(playerID, c)
	t.Cleanup(func() { stopListener(h, h.playerCancels, playerID) })
	waitSubscribed(t, h, sharedws.PlayerChannelKey(playerID))

	ctx, span := tr.Start(context.Background(), "publisher")
	event := Event{Type: sharedws.EventDMReceived, Payload: map[string]string{"x": "y"}}
	h.PublishToPlayer(ctx, playerID, event)
	span.End()

	select {
	case got := <-c.send:
		want, _ := json.Marshal(event)
		if string(got) != string(want) {
			t.Fatalf("client got %s, want %s", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client got nothing")
	}
	waitFanoutSpan(t, rec, "process ws:player", span.SpanContext().TraceID())
}

func TestRoomChannel_TraceContinues(t *testing.T) {
	rec, tr := installTracing(t)
	h := newRedisHub(t)
	roomID := uuid.New()
	c := newTestClient(h, roomID, uuid.New(), false)
	h.SubscribeRoom(roomID, c)
	t.Cleanup(func() { stopListener(h, h.roomCancels, roomID) })
	waitSubscribed(t, h, sharedws.RoomChannelKey(roomID))

	ctx, span := tr.Start(context.Background(), "publisher")
	event := Event{Type: sharedws.EventMoveApplied, Payload: map[string]int{"n": 1}}
	h.Publish(ctx, roomID, event)
	span.End()

	select {
	case got := <-c.send:
		want, _ := json.Marshal(event)
		if string(got) != string(want) {
			t.Fatalf("client got %s, want %s", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client got nothing")
	}
	waitFanoutSpan(t, rec, "process ws:room", span.SpanContext().TraceID())
}

func TestPlayerChannel_UntracedMessageDeliveredAsIs(t *testing.T) {
	rec, _ := installTracing(t)
	h := newRedisHub(t)
	playerID := uuid.New()
	c := newTestClient(h, uuid.Nil, playerID, false)
	h.SubscribePlayer(playerID, c)
	t.Cleanup(func() { stopListener(h, h.playerCancels, playerID) })
	waitSubscribed(t, h, sharedws.PlayerChannelKey(playerID))

	raw := `{"type":"queue_joined","payload":null}`
	if err := h.rdb.Publish(context.Background(), sharedws.PlayerChannelKey(playerID), raw).Err(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-c.send:
		if string(got) != raw {
			t.Fatalf("client got %s, want %s", got, raw)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client got nothing")
	}
	for _, s := range rec.Ended() {
		if s.SpanKind() == trace.SpanKindConsumer {
			t.Fatalf("untraced message should not start a span, got %q", s.Name())
		}
	}
}
