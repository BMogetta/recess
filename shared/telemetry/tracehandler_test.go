package telemetry

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestTraceHandler_AddsTraceAndSpanIDUnderActiveSpan(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewTraceHandler(slog.NewTextHandler(&buf, nil)))

	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(context.Background(), "op")
	defer span.End()

	logger.InfoContext(ctx, "inside span", "k", "v")

	sc := span.SpanContext()
	out := buf.String()
	if !strings.Contains(out, "trace_id="+sc.TraceID().String()) {
		t.Fatalf("log line lacks trace_id: %q", out)
	}
	if !strings.Contains(out, "span_id="+sc.SpanID().String()) {
		t.Fatalf("log line lacks span_id: %q", out)
	}
	if !strings.Contains(out, "k=v") {
		t.Fatalf("log line lost its own attributes: %q", out)
	}
}

func TestTraceHandler_NoSpanLeavesRecordUnchanged(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewTraceHandler(slog.NewTextHandler(&buf, nil)))

	logger.InfoContext(context.Background(), "no span")
	logger.Info("no context")

	if strings.Contains(buf.String(), "trace_id") {
		t.Fatalf("unexpected trace_id without a span: %q", buf.String())
	}
}

func TestTraceHandler_KeepsWithAttrsAndWorksInsideMultiHandler(t *testing.T) {
	var buf bytes.Buffer
	h := NewMultiHandler(NewTraceHandler(slog.NewTextHandler(&buf, nil)))
	logger := slog.New(h).With("service", "svc")

	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(context.Background(), "op")
	defer span.End()

	logger.WarnContext(ctx, "warn")

	out := buf.String()
	if !strings.Contains(out, "service=svc") || !strings.Contains(out, "trace_id="+span.SpanContext().TraceID().String()) {
		t.Fatalf("missing attrs: %q", out)
	}
}

// captureProcessor is a minimal sdklog.Processor that keeps emitted records.
type captureProcessor struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (p *captureProcessor) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }
func (p *captureProcessor) OnEmit(_ context.Context, r *sdklog.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.records = append(p.records, r.Clone())
	return nil
}
func (p *captureProcessor) Shutdown(context.Context) error   { return nil }
func (p *captureProcessor) ForceFlush(context.Context) error { return nil }

func TestOtelHandler_RecordCarriesSpanContext(t *testing.T) {
	proc := &captureProcessor{}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(proc))
	prev := otel.GetLoggerProvider()
	otel.SetLoggerProvider(lp)
	t.Cleanup(func() { otel.SetLoggerProvider(prev) })

	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(context.Background(), "op")
	defer span.End()

	slog.New(NewOtelHandler("svc", slog.LevelDebug)).ErrorContext(ctx, "boom")

	proc.mu.Lock()
	defer proc.mu.Unlock()
	if len(proc.records) != 1 {
		t.Fatalf("records = %d, want 1", len(proc.records))
	}
	got := proc.records[0]
	want := span.SpanContext()
	if got.TraceID() != want.TraceID() || got.SpanID() != want.SpanID() {
		t.Fatalf("otlp record trace=%s span=%s, want trace=%s span=%s",
			got.TraceID(), got.SpanID(), want.TraceID(), want.SpanID())
	}
	if got.TraceID() == (trace.TraceID{}) {
		t.Fatal("otlp record has empty trace id")
	}
}
