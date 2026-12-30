// Package tracing carries W3C trace context across the async hops of the
// platform (Redis Streams, Asynq tasks, Redis Pub/Sub and WS fan-out).
//
// Producers call Inject to get a small string map (the "carrier") and put
// it next to the payload: as extra XADD fields, Asynq task headers, or a
// field of the Pub/Sub envelope. Consumers call StartConsumer with that
// map to continue the trace. A missing or empty carrier is valid: the
// consumer span simply starts a new trace, so messages published by older
// builds keep working.
//
// The carrier keys are whatever the global propagator emits. Setup in
// shared/telemetry installs propagation.TraceContext, so in practice the
// keys are "traceparent" and, when set, "tracestate".
package tracing

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const instrumentationName = "github.com/recess/shared/tracing"

// Messaging attribute keys (OpenTelemetry messaging semantic conventions).
const (
	AttrMessagingSystem      = attribute.Key("messaging.system")
	AttrMessagingDestination = attribute.Key("messaging.destination.name")
	AttrMessagingOperation   = attribute.Key("messaging.operation.type")
	AttrMessagingMessageID   = attribute.Key("messaging.message.id")
	AttrMessagingGroup       = attribute.Key("messaging.consumer.group.name")
)

func tracer() trace.Tracer { return otel.Tracer(instrumentationName) }

// Inject returns the trace context of ctx as a string map, or nil when ctx
// carries no valid span context. Returning nil (rather than an empty map)
// lets callers use `omitempty` and keep untraced payloads byte-identical
// to what older builds produced.
func Inject(ctx context.Context) map[string]string {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return nil
	}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	if len(carrier) == 0 {
		return nil
	}
	return carrier
}

// Extract returns ctx with the remote span context found in carrier set as
// parent. An empty or nil carrier returns ctx unchanged.
func Extract(ctx context.Context, carrier map[string]string) context.Context {
	if len(carrier) == 0 {
		return ctx
	}
	return otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(carrier))
}

// Fields lists the carrier keys the global propagator reads and writes.
// Transports that store the carrier as flat fields (Redis Streams) use it
// to pick the trace fields back out of an entry.
func Fields() []string {
	return otel.GetTextMapPropagator().Fields()
}

// StartProducer starts a SpanKindProducer span named "publish <destination>".
// Inject the returned context so consumers become children of this span.
func StartProducer(ctx context.Context, system, destination string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	all := append([]attribute.KeyValue{
		AttrMessagingSystem.String(system),
		AttrMessagingDestination.String(destination),
		AttrMessagingOperation.String("send"),
	}, attrs...)
	return tracer().Start(ctx, "publish "+destination,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(all...),
	)
}

// StartConsumer extracts the remote parent from carrier and starts a
// SpanKindConsumer span named "process <destination>" as its child. With
// an empty carrier the span is the root of a new trace.
//
// ctx should be the consumer's own long-lived context (for cancellation);
// any span already active in it is replaced by the remote parent when one
// is present.
func StartConsumer(ctx context.Context, carrier map[string]string, system, destination string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	ctx = Extract(ctx, carrier)
	all := append([]attribute.KeyValue{
		AttrMessagingSystem.String(system),
		AttrMessagingDestination.String(destination),
		AttrMessagingOperation.String("process"),
	}, attrs...)
	return tracer().Start(ctx, "process "+destination,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(all...),
	)
}

// EndSpan records err on span (if any) and ends it.
func EndSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}
