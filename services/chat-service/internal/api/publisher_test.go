package api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	sharedws "github.com/recess/shared/ws"
)

func newTestPublisher(t *testing.T) (*Publisher, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewPublisher(rdb), rdb
}

func subscribe(t *testing.T, rdb *redis.Client, channel string, fn func()) string {
	t.Helper()
	ctx := context.Background()
	sub := rdb.Subscribe(ctx, channel)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	fn()
	msg, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	return msg.Payload
}

func TestPublishRoomEvent(t *testing.T) {
	pub, rdb := newTestPublisher(t)
	roomID := uuid.New()
	channel := "ws:room:" + roomID.String()

	payload := map[string]any{"text": "hello"}
	msg := subscribe(t, rdb, channel, func() {
		pub.PublishRoomEvent(context.Background(), roomID, eventChatMessage, payload)
	})

	// Outer envelope: filteredEnvelope{S: false, Data: ...}
	var env filteredEnvelope
	if err := json.Unmarshal([]byte(msg), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.S {
		t.Error("S should be false (deliver to all)")
	}

	// Inner event
	var evt event
	if err := json.Unmarshal(env.Data, &evt); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	if evt.Type != eventChatMessage {
		t.Errorf("type: got %q, want %q", evt.Type, eventChatMessage)
	}
}

func TestPublishPlayerEvent(t *testing.T) {
	pub, rdb := newTestPublisher(t)
	playerID := uuid.New()
	channel := "ws:player:" + playerID.String()

	payload := map[string]any{"from": "alice"}
	msg := subscribe(t, rdb, channel, func() {
		pub.PublishPlayerEvent(context.Background(), playerID, eventDMReceived, payload)
	})

	// ws-gateway forwards player-channel messages to the client verbatim, so
	// the message itself must be the event, with a top-level type.
	var evt struct {
		Type    eventType      `json:"type"`
		Payload map[string]any `json:"payload"`
		D       any            `json:"d"`
	}
	if err := json.Unmarshal([]byte(msg), &evt); err != nil {
		t.Fatal(err)
	}
	if evt.Type != eventDMReceived {
		t.Errorf("type: got %q, want %q (raw: %s)", evt.Type, eventDMReceived, msg)
	}
	if evt.D != nil || evt.Payload["from"] != "alice" {
		t.Errorf("player event must not be wrapped in an envelope: %s", msg)
	}
}

func TestPublisher_NilRedis_NoPanic(t *testing.T) {
	pub := &Publisher{rdb: nil}
	// Should not panic.
	pub.PublishRoomEvent(context.Background(), uuid.New(), eventChatMessage, "test")
}

// With a span in ctx, the player event carries the trace in the leading
// "_trace" key that ws-gateway strips, and what the client gets is still the
// bare event with a top-level type.
func TestPublishPlayerEvent_CarriesTraceForGateway(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	pub, rdb := newTestPublisher(t)
	playerID := uuid.New()
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1},
		SpanID:     trace.SpanID{2},
		TraceFlags: trace.FlagsSampled,
	})
	ctx := trace.ContextWithSpanContext(context.Background(), sc)

	msg := subscribe(t, rdb, "ws:player:"+playerID.String(), func() {
		pub.PublishPlayerEvent(ctx, playerID, eventDMReceived, map[string]any{"from": "alice"})
	})

	client, carrier := sharedws.DecodePlayerMessage([]byte(msg))
	if carrier["traceparent"] == "" {
		t.Errorf("no trace carried on the player channel: %s", msg)
	}
	var evt event
	if err := json.Unmarshal(client, &evt); err != nil {
		t.Fatal(err)
	}
	if evt.Type != eventDMReceived {
		t.Errorf("client event type = %q, want %q (client bytes: %s)", evt.Type, eventDMReceived, client)
	}
}
