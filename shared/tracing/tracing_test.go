package tracing_test

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/recess/shared/tracing"
)

func setup(t *testing.T) *tracetest.SpanRecorder {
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

func TestInject_NoSpanReturnsNil(t *testing.T) {
	setup(t)
	if c := tracing.Inject(context.Background()); c != nil {
		t.Fatalf("carrier = %v, want nil", c)
	}
}

func TestProducerConsumer_SameTrace(t *testing.T) {
	rec := setup(t)

	ctx, root := otel.Tracer("t").Start(context.Background(), "root")
	pctx, pspan := tracing.StartProducer(ctx, "test", "dest")
	carrier := tracing.Inject(pctx)
	pspan.End()
	root.End()

	if carrier["traceparent"] == "" {
		t.Fatalf("carrier lacks traceparent: %v", carrier)
	}

	cctx, cspan := tracing.StartConsumer(context.Background(), carrier, "test", "dest")
	tracing.EndSpan(cspan, errors.New("handler failed"))

	got := trace.SpanContextFromContext(cctx)
	if got.TraceID() != root.SpanContext().TraceID() {
		t.Fatalf("consumer trace %s, want %s", got.TraceID(), root.SpanContext().TraceID())
	}

	var consumer sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.SpanKind() == trace.SpanKindConsumer {
			consumer = s
		}
	}
	if consumer == nil {
		t.Fatal("no consumer span recorded")
	}
	if consumer.Parent().SpanID() != pspan.SpanContext().SpanID() {
		t.Fatalf("consumer parent = %s, want producer %s", consumer.Parent().SpanID(), pspan.SpanContext().SpanID())
	}
	if consumer.Status().Code != codes.Error {
		t.Fatalf("status = %v, want error", consumer.Status())
	}
	if consumer.Name() != "process dest" {
		t.Fatalf("name = %q", consumer.Name())
	}
}

func TestStartConsumer_EmptyCarrierStartsNewTrace(t *testing.T) {
	setup(t)
	ctx, span := tracing.StartConsumer(context.Background(), nil, "test", "dest")
	defer span.End()
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		t.Fatal("expected a valid root span")
	}
	if span.(sdktrace.ReadOnlySpan).Parent().IsValid() {
		t.Fatal("expected no parent")
	}
}
