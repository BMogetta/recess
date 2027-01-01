package telemetry

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// Log attribute keys for trace correlation. The stdout handler writes them
// as `trace_id=<32 hex> span_id=<16 hex>` so a stdout log shipper can extract them
// and Grafana can link a log line to its trace in Tempo.
const (
	LogKeyTraceID = "trace_id"
	LogKeySpanID  = "span_id"
)

// traceHandler decorates a slog.Handler and appends trace_id / span_id from
// the span active in the record's context. Records logged without a context
// (slog.Info instead of slog.InfoContext) or outside a span pass through
// unchanged.
//
// The OTel log bridge does not need this: logger.Emit(ctx, ...) already
// stamps the span context onto the OTLP record. This is for text output.
type traceHandler struct {
	next slog.Handler
}

// NewTraceHandler wraps next so every record logged under an active span
// carries trace_id and span_id attributes.
func NewTraceHandler(next slog.Handler) slog.Handler {
	return &traceHandler{next: next}
}

func (h *traceHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r = r.Clone()
		r.AddAttrs(
			slog.String(LogKeyTraceID, sc.TraceID().String()),
			slog.String(LogKeySpanID, sc.SpanID().String()),
		)
	}
	return h.next.Handle(ctx, r)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{next: h.next.WithAttrs(attrs)}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{next: h.next.WithGroup(name)}
}
