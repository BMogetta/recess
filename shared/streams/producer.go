package streams

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/trace"

	"github.com/recess/shared/tracing"
)

// messagingSystem is the messaging.system attribute on stream spans.
const messagingSystem = "redis_streams"

const defaultMaxLen int64 = 10000

// Producer publishes JSON-marshaled payloads to a Redis Stream.
//
// MaxLen uses approximate trimming (~) — Redis is allowed to keep slightly
// more entries than the cap when it lets the radix-tree node split happen
// at a natural boundary. Performance gain is significant; the overshoot
// is bounded.
type Producer struct {
	rdb    *redis.Client
	maxLen int64
}

// ProducerOption configures a Producer.
type ProducerOption func(*Producer)

// WithMaxLen overrides the per-stream MAXLEN cap (default 10000).
func WithMaxLen(n int64) ProducerOption {
	return func(p *Producer) { p.maxLen = n }
}

// NewProducer wires a Producer to the given Redis client.
func NewProducer(rdb *redis.Client, opts ...ProducerOption) *Producer {
	p := &Producer{rdb: rdb, maxLen: defaultMaxLen}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Publish JSON-marshals payload and XADDs it to stream. Returns the
// assigned stream ID (e.g. "1717254000000-0").
//
// When ctx carries a span, Publish starts a producer span and writes its
// W3C trace context as extra entry fields ("traceparent", "tracestate")
// next to "payload", so the consumer span joins the same trace. Without a
// span the entry holds only "payload", as before.
func (p *Producer) Publish(ctx context.Context, stream string, payload any) (id string, err error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal: %w", err)
	}
	values := map[string]any{fieldPayload: data}
	if trace.SpanContextFromContext(ctx).IsValid() {
		var span trace.Span
		ctx, span = tracing.StartProducer(ctx, messagingSystem, stream)
		defer func() {
			if err == nil {
				span.SetAttributes(tracing.AttrMessagingMessageID.String(id))
			}
			tracing.EndSpan(span, err)
		}()
		for k, v := range tracing.Inject(ctx) {
			values[k] = v
		}
	}
	id, err = p.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		MaxLen: p.maxLen,
		Approx: true,
		Values: values,
	}).Result()
	if err != nil {
		return "", fmt.Errorf("xadd %s: %w", stream, err)
	}
	return id, nil
}
