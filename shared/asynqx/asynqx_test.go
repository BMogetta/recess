package asynqx_test

import (
	"context"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/testutil"
)

func installTracing(t *testing.T) {
	t.Helper()
	tp := sdktrace.NewTracerProvider()
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(context.Background())
	})
}

func redisOpt(t *testing.T) asynq.RedisClientOpt {
	t.Helper()
	rdb := testutil.NewTestRedisContainer(t)
	return asynq.RedisClientOpt{Addr: rdb.Options().Addr, DB: rdb.Options().DB}
}

// runServer starts an asynq server on queue "q" whose handler reports the
// span context it ran under.
func runServer(t *testing.T, opt asynq.RedisClientOpt) <-chan trace.SpanContext {
	t.Helper()
	got := make(chan trace.SpanContext, 4)
	mux := asynq.NewServeMux()
	mux.Use(asynqx.Middleware())
	mux.HandleFunc("test:task", func(ctx context.Context, _ *asynq.Task) error {
		got <- trace.SpanContextFromContext(ctx)
		return nil
	})
	srv := asynq.NewServer(opt, asynq.Config{
		Concurrency: 1,
		Queues:      map[string]int{"q": 1},
		LogLevel:    asynq.ErrorLevel,
	})
	if err := srv.Start(mux); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(srv.Shutdown)
	return got
}

func TestPropagation_EnqueueToHandlerKeepsTraceID(t *testing.T) {
	installTracing(t)
	opt := redisOpt(t)
	got := runServer(t, opt)

	client := asynq.NewClient(opt)
	t.Cleanup(func() { _ = client.Close() })

	ctx, span := otel.Tracer("test").Start(context.Background(), "http request")
	task := asynqx.NewTask(ctx, "test:task", []byte(`{}`))
	span.End()
	if task.Headers()["traceparent"] == "" {
		t.Fatalf("task headers lack traceparent: %v", task.Headers())
	}
	if _, err := client.Enqueue(task, asynq.Queue("q")); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	select {
	case sc := <-got:
		if sc.TraceID() != span.SpanContext().TraceID() {
			t.Fatalf("handler trace %s, want %s", sc.TraceID(), span.SpanContext().TraceID())
		}
		if sc.SpanID() == span.SpanContext().SpanID() {
			t.Fatal("handler should run inside its own consumer span")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("handler never called")
	}
}

func TestPropagation_TaskWithoutHeadersStillProcessed(t *testing.T) {
	installTracing(t)
	opt := redisOpt(t)
	got := runServer(t, opt)

	client := asynq.NewClient(opt)
	t.Cleanup(func() { _ = client.Close() })

	// Shaped like a task from an older build: no headers.
	if _, err := client.Enqueue(asynq.NewTask("test:task", []byte(`{}`)), asynq.Queue("q")); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case sc := <-got:
		if !sc.IsValid() {
			t.Fatal("handler should still get a (new root) consumer span")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("handler never called")
	}
}

func TestNewTask_NoSpanHasNoHeaders(t *testing.T) {
	installTracing(t)
	task := asynqx.NewTask(context.Background(), "test:task", nil)
	if len(task.Headers()) != 0 {
		t.Fatalf("headers = %v, want none", task.Headers())
	}
}

func gauge(t *testing.T, reg *prometheus.Registry, name string, labels map[string]string) float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, mf := range mfs {
		if mf.GetName() != name {
			continue
		}
	metrics:
		for _, m := range mf.GetMetric() {
			have := map[string]string{}
			for _, lp := range m.GetLabel() {
				have[lp.GetName()] = lp.GetValue()
			}
			for k, v := range labels {
				if have[k] != v {
					continue metrics
				}
			}
			if m.Gauge != nil {
				return m.GetGauge().GetValue()
			}
			return m.GetCounter().GetValue()
		}
	}
	t.Fatalf("series %s%v not found", name, labels)
	return 0
}

func TestQueueCollector_ReportsDepthByState(t *testing.T) {
	opt := redisOpt(t)
	client := asynq.NewClient(opt)
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspector(opt)
	t.Cleanup(func() { _ = inspector.Close() })

	reg := prometheus.NewRegistry()
	reg.MustRegister(asynqx.NewQueueCollector(inspector, "work", "never-used"))

	// A queue nobody has enqueued to yet is reported as empty.
	if v := gauge(t, reg, asynqx.MetricQueueSize, map[string]string{"queue": "never-used", "state": asynqx.StatePending}); v != 0 {
		t.Fatalf("never-used pending = %v", v)
	}

	for range 3 {
		if _, err := client.Enqueue(asynq.NewTask("t", nil), asynq.Queue("work")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.Enqueue(asynq.NewTask("t", nil), asynq.Queue("work"), asynq.ProcessIn(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if v := gauge(t, reg, asynqx.MetricQueueSize, map[string]string{"queue": "work", "state": asynqx.StatePending}); v != 3 {
		t.Fatalf("pending = %v, want 3", v)
	}
	if v := gauge(t, reg, asynqx.MetricQueueSize, map[string]string{"queue": "work", "state": asynqx.StateScheduled}); v != 1 {
		t.Fatalf("scheduled = %v, want 1", v)
	}
	time.Sleep(1100 * time.Millisecond)
	if v := gauge(t, reg, asynqx.MetricQueueLatency, map[string]string{"queue": "work"}); v < 1 {
		t.Fatalf("latency = %v, want >= 1s", v)
	}
	if v := gauge(t, reg, asynqx.MetricQueuePaused, map[string]string{"queue": "work"}); v != 0 {
		t.Fatalf("paused = %v", v)
	}
	if err := inspector.PauseQueue("work"); err != nil {
		t.Fatal(err)
	}
	if v := gauge(t, reg, asynqx.MetricQueuePaused, map[string]string{"queue": "work"}); v != 1 {
		t.Fatalf("paused after pause = %v", v)
	}
}
