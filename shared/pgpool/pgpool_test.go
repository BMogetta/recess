package pgpool_test

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/testutil"
)

func TestNew_QueriesProduceSpans(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	connStr := testutil.NewTestDB(t)
	pool, err := pgpool.New(context.Background(), connStr)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(pool.Close)

	ctx, span := tp.Tracer("t").Start(context.Background(), "parent")
	var one int
	if err := pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
		t.Fatalf("query: %v", err)
	}
	span.End()

	for _, s := range rec.Ended() {
		if s.Parent().SpanID() == span.SpanContext().SpanID() && s.Name() != "parent" {
			return
		}
	}
	t.Fatalf("no DB child span recorded; got %d spans", len(rec.Ended()))
}

func TestNew_BadURL(t *testing.T) {
	if _, err := pgpool.New(context.Background(), "postgres://%zz"); err == nil {
		t.Fatal("expected parse error")
	}
}
