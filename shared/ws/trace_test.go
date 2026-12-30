package ws_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/recess/shared/tracing"
	"github.com/recess/shared/ws"
)

func installTracing(t *testing.T) trace.Tracer {
	t.Helper()
	tp := sdktrace.NewTracerProvider()
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})
	return tp.Tracer("test")
}

func TestPlayerMessage_PubSubRoundTripKeepsTraceAndClientBytes(t *testing.T) {
	tr := installTracing(t)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	ctx := context.Background()
	sub := rdb.Subscribe(ctx, "ws:player:x")
	t.Cleanup(func() { _ = sub.Close() })
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}

	pubCtx, span := tr.Start(ctx, "publish")
	event := ws.Event{Type: ws.EventDMReceived, Payload: map[string]string{"text": `say "_trace"`}}
	msg, err := ws.NewPlayerMessage(pubCtx, event)
	span.End()
	if err != nil {
		t.Fatal(err)
	}
	if err := rdb.Publish(ctx, "ws:player:x", msg).Err(); err != nil {
		t.Fatal(err)
	}
	got, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}

	client, carrier := ws.DecodePlayerMessage([]byte(got.Payload))
	want, _ := json.Marshal(event)
	if string(client) != string(want) {
		t.Fatalf("client bytes\n got %s\nwant %s", client, want)
	}
	cctx, cspan := tracing.StartConsumer(ctx, carrier, "redis_pubsub", "ws:player")
	defer cspan.End()
	if trace.SpanContextFromContext(cctx).TraceID() != span.SpanContext().TraceID() {
		t.Fatal("consumer did not continue the publisher trace")
	}
}

func TestPlayerMessage_NoSpanIsPlainEvent(t *testing.T) {
	installTracing(t)
	event := ws.Event{Type: ws.EventQueueJoined, Payload: nil}
	msg, err := ws.NewPlayerMessage(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(event)
	if string(msg) != string(want) {
		t.Fatalf("got %s, want %s", msg, want)
	}
	client, carrier := ws.DecodePlayerMessage(msg)
	if carrier != nil || string(client) != string(want) {
		t.Fatalf("decode changed an untraced message: %s %v", client, carrier)
	}
}

func TestPlayerMessage_EmptyObject(t *testing.T) {
	tr := installTracing(t)
	ctx, span := tr.Start(context.Background(), "p")
	defer span.End()
	msg, err := ws.NewPlayerMessage(ctx, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(msg) {
		t.Fatalf("invalid json: %s", msg)
	}
	client, carrier := ws.DecodePlayerMessage(msg)
	if string(client) != "{}" || carrier["traceparent"] == "" {
		t.Fatalf("client %s carrier %v", client, carrier)
	}
}

func TestRoomMessage_CarriesTraceAndOldEnvelopesDecode(t *testing.T) {
	tr := installTracing(t)
	ctx, span := tr.Start(context.Background(), "p")
	defer span.End()

	msg, err := ws.NewRoomMessage(ctx, true, ws.Event{Type: ws.EventMoveApplied})
	if err != nil {
		t.Fatal(err)
	}
	env, err := ws.DecodeRoomMessage(msg)
	if err != nil {
		t.Fatal(err)
	}
	if !env.Spectators || env.Trace["traceparent"] == "" || string(env.Data) != `{"type":"move_applied","payload":null}` {
		t.Fatalf("envelope = %+v", env)
	}

	old, err := ws.DecodeRoomMessage([]byte(`{"d":{"type":"x"}}`))
	if err != nil || old.Trace != nil || string(old.Data) != `{"type":"x"}` {
		t.Fatalf("old envelope = %+v, err %v", old, err)
	}
}
