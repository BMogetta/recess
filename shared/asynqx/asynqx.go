// Package asynqx holds the Asynq glue shared by every service that enqueues
// or processes Asynq tasks: trace propagation through task headers and a
// Prometheus collector for queue depth and latency.
//
// Trace context travels in asynq task headers (map[string]string), not in
// the payload, so payload contracts are unchanged. Tasks enqueued by older
// builds have no headers; the middleware then starts a new trace.
package asynqx

import (
	"context"

	"github.com/hibiken/asynq"
	"go.opentelemetry.io/otel/attribute"

	"github.com/recess/shared/tracing"
)

const messagingSystem = "asynq"

// Span attribute keys specific to Asynq.
const (
	AttrTaskType  = attribute.Key("asynq.task.type")
	AttrTaskRetry = attribute.Key("asynq.task.retry_count")
)

// NewTask is asynq.NewTask plus the W3C trace context of ctx in the task
// headers. The consumer span started by Middleware becomes a child of the
// span active in ctx (for scheduled tasks, even if that span has ended).
func NewTask(ctx context.Context, typename string, payload []byte, opts ...asynq.Option) *asynq.Task {
	headers := tracing.Inject(ctx)
	if len(headers) == 0 {
		return asynq.NewTask(typename, payload, opts...)
	}
	return asynq.NewTaskWithHeaders(typename, payload, headers, opts...)
}

// Middleware returns an asynq.MiddlewareFunc that runs every handler inside
// a consumer span named "process <queue>", continuing the trace found in the
// task headers. Register it once per server with mux.Use(asynqx.Middleware()).
func Middleware() asynq.MiddlewareFunc {
	return func(next asynq.Handler) asynq.Handler {
		return asynq.HandlerFunc(func(ctx context.Context, t *asynq.Task) (err error) {
			queue, _ := asynq.GetQueueName(ctx)
			if queue == "" {
				queue = "default"
			}
			attrs := []attribute.KeyValue{AttrTaskType.String(t.Type())}
			if id, ok := asynq.GetTaskID(ctx); ok {
				attrs = append(attrs, tracing.AttrMessagingMessageID.String(id))
			}
			if n, ok := asynq.GetRetryCount(ctx); ok {
				attrs = append(attrs, AttrTaskRetry.Int(n))
			}
			ctx, span := tracing.StartConsumer(ctx, t.Headers(), messagingSystem, queue, attrs...)
			defer func() { tracing.EndSpan(span, err) }()
			return next.ProcessTask(ctx, t)
		})
	}
}
