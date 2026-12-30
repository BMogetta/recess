package streams_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

// installTracing swaps the global tracer provider and propagator for the
// duration of a test and returns the span recorder.
func installTracing(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(context.Background())
	})
	return rec
}

func TestTracePropagation_ProducerToWorkerKeepsTraceID(t *testing.T) {
	rec := installTracing(t)
	rdb := testutil.NewTestRedisContainer(t)

	const stream, group = "test.trace", "g"
	got := make(chan trace.SpanContext, 1)
	w := streams.NewWorker(rdb, stream, group, "c1",
		func(ctx context.Context, _ []byte) error {
			got <- trace.SpanContextFromContext(ctx)
			return nil
		},
		streams.WithBlock(100*time.Millisecond),
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = w.Run(ctx) }()
	<-w.Started()

	pubCtx, root := otel.Tracer("test").Start(context.Background(), "http request")
	if _, err := streams.NewProducer(rdb).Publish(pubCtx, stream, map[string]int{"n": 1}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	root.End()

	var sc trace.SpanContext
	select {
	case sc = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("handler never called")
	}
	if sc.TraceID() != root.SpanContext().TraceID() {
		t.Fatalf("consumer trace %s, want %s", sc.TraceID(), root.SpanContext().TraceID())
	}
	if sc.SpanID() == root.SpanContext().SpanID() {
		t.Fatal("handler should run inside its own consumer span")
	}

	// The consumer span ends after the handler returns; wait for it.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, s := range rec.Ended() {
			if s.Name() == "process "+stream {
				if s.SpanKind() != trace.SpanKindConsumer {
					t.Fatalf("kind = %v, want consumer", s.SpanKind())
				}
				if s.Parent().TraceID() != root.SpanContext().TraceID() {
					t.Fatalf("consumer parent trace = %s", s.Parent().TraceID())
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("consumer span never ended")
}

func TestTracePropagation_EntryWithoutTraceFieldsStillHandled(t *testing.T) {
	installTracing(t)
	rdb := testutil.NewTestRedisContainer(t)

	const stream, group = "test.notrace", "g"
	got := make(chan trace.SpanContext, 1)
	w := streams.NewWorker(rdb, stream, group, "c1",
		func(ctx context.Context, payload []byte) error {
			if string(payload) != `{"old":true}` {
				t.Errorf("payload = %s", payload)
			}
			got <- trace.SpanContextFromContext(ctx)
			return nil
		},
		streams.WithBlock(100*time.Millisecond),
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = w.Run(ctx) }()
	<-w.Started()

	// Entry shaped like an older publisher wrote it: payload only.
	if err := rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		Values: map[string]any{"payload": `{"old":true}`},
	}).Err(); err != nil {
		t.Fatalf("xadd: %v", err)
	}

	select {
	case sc := <-got:
		if !sc.IsValid() {
			t.Fatal("handler ctx should still carry a (new root) consumer span")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler never called")
	}
}

// metricValue reads one sample from the default registry. ok is false when
// the series does not exist yet.
func metricValue(t *testing.T, name string, labels map[string]string) (float64, bool) {
	t.Helper()
	mfs, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, mf := range mfs {
		if mf.GetName() != name {
			continue
		}
		for _, m := range mf.GetMetric() {
			if !labelsMatch(m, labels) {
				continue
			}
			switch {
			case m.Gauge != nil:
				return m.GetGauge().GetValue(), true
			case m.Counter != nil:
				return m.GetCounter().GetValue(), true
			case m.Histogram != nil:
				return float64(m.GetHistogram().GetSampleCount()), true
			}
		}
	}
	return 0, false
}

func labelsMatch(m *dto.Metric, want map[string]string) bool {
	have := map[string]string{}
	for _, lp := range m.GetLabel() {
		have[lp.GetName()] = lp.GetValue()
	}
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

func waitMetric(t *testing.T, name string, labels map[string]string, want float64) {
	t.Helper()
	waitMetricFunc(t, name, labels, func(v float64) bool { return v == want }, "== want")
}

func waitMetricAtLeast(t *testing.T, name string, labels map[string]string, min float64) {
	t.Helper()
	waitMetricFunc(t, name, labels, func(v float64) bool { return v >= min }, ">= min")
}

func waitMetricFunc(t *testing.T, name string, labels map[string]string, ok func(float64) bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last float64
	for time.Now().Before(deadline) {
		if v, found := metricValue(t, name, labels); found {
			last = v
			if ok(v) {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("%s%v = %v, condition %s not met", name, labels, last, desc)
}

func TestMetrics_ProcessedRetryDLQAndGauges(t *testing.T) {
	rdb := testutil.NewTestRedisContainer(t)

	// Metrics live in the process-wide default registry, so a unique stream
	// name keeps repeated runs (-count=N) from seeing earlier counts.
	stream := fmt.Sprintf("test.metrics.%d", time.Now().UnixNano())
	const group = "metrics-group"
	sg := map[string]string{"stream": stream, "group": group}
	withResult := func(r string) map[string]string {
		return map[string]string{"stream": stream, "group": group, "result": r}
	}

	release := make(chan struct{})
	w := streams.NewWorker(rdb, stream, group, "c1",
		func(_ context.Context, payload []byte) error {
			switch string(payload) {
			case `"ok"`:
				return nil
			case `"block"`:
				<-release
				return nil
			default:
				return errors.New("poison")
			}
		},
		streams.WithBlock(50*time.Millisecond),
		streams.WithBatch(1),
		streams.WithMaxRetries(2),
		streams.WithClaimMinIdle(50*time.Millisecond),
		streams.WithClaimInterval(50*time.Millisecond),
		streams.WithMetricsInterval(50*time.Millisecond),
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = w.Run(ctx) }()
	<-w.Started()

	// Lag: entries added before anyone reads them. Pause reading by
	// publishing a blocking message first so the consumer is busy.
	prod := streams.NewProducer(rdb)
	if _, err := prod.Publish(ctx, stream, "block"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := prod.Publish(ctx, stream, "ok"); err != nil {
			t.Fatal(err)
		}
	}
	// One entry delivered and pending (the blocked one), three undelivered.
	waitMetric(t, streams.MetricGroupPending, sg, 1)
	waitMetric(t, streams.MetricGroupLag, sg, 3)
	time.Sleep(1100 * time.Millisecond)
	if v, _ := metricValue(t, streams.MetricOldestPendingAge, sg); v < 1 {
		t.Fatalf("oldest pending age = %v, want >= 1s", v)
	}

	close(release)
	// 3 "ok" entries plus the released one (possibly twice: the claim loop
	// may have reclaimed it while it was blocked).
	waitMetricAtLeast(t, streams.MetricMessagesProcessed, withResult(streams.ResultOK), 4)
	waitMetric(t, streams.MetricGroupLag, sg, 0)

	// Poison: fails, retried by the claim loop, then routed to the DLQ.
	if _, err := prod.Publish(ctx, stream, "poison"); err != nil {
		t.Fatal(err)
	}
	waitMetric(t, streams.MetricMessagesProcessed, withResult(streams.ResultDLQ), 1)
	waitMetric(t, streams.MetricDLQLength, map[string]string{"stream": stream, "dlq": stream + ".dlq"}, 1)
	waitMetric(t, streams.MetricGroupPending, sg, 0)
	waitMetric(t, streams.MetricOldestPendingAge, sg, 0)
	if v, _ := metricValue(t, streams.MetricMessagesProcessed, withResult(streams.ResultRetry)); v < 1 {
		// The poison entry fails once before its final, DLQ-routing attempt.
		t.Fatalf("retry count = %v, want >= 1", v)
	}
	if v, _ := metricValue(t, streams.MetricHandlerDuration, sg); v < 5 {
		t.Fatalf("handler duration samples = %v, want >= 5", v)
	}

	// The DLQ entry records which group gave up on it.
	entries, err := rdb.XRange(ctx, stream+".dlq", "-", "+").Result()
	if err != nil || len(entries) != 1 {
		t.Fatalf("dlq entries = %v, err %v", entries, err)
	}
	if entries[0].Values["group"] != group {
		t.Fatalf("dlq group = %v", entries[0].Values["group"])
	}
}

func TestProducer_NoSpanWritesPayloadOnly(t *testing.T) {
	installTracing(t)
	rdb := testutil.NewTestRedisContainer(t)
	ctx := context.Background()
	if _, err := streams.NewProducer(rdb).Publish(ctx, "test.plain", 1); err != nil {
		t.Fatal(err)
	}
	entries, err := rdb.XRange(ctx, "test.plain", "-", "+").Result()
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries %v err %v", entries, err)
	}
	if len(entries[0].Values) != 1 || entries[0].Values["payload"] != "1" {
		t.Fatalf("untraced entry should hold only payload, got %v", entries[0].Values)
	}
}

// A handler that succeeds while the worker is being cancelled must still
// get its entry acked; otherwise it stays pending and runs again later.
func TestWorker_AcksSuccessEvenWhenRunContextCancelled(t *testing.T) {
	rdb := testutil.NewTestRedisContainer(t)
	const stream, group = "test.cancel-ack", "g"

	entered := make(chan struct{})
	release := make(chan struct{})
	w := streams.NewWorker(rdb, stream, group, "c1",
		func(_ context.Context, _ []byte) error {
			close(entered)
			<-release
			return nil
		},
		streams.WithBlock(50*time.Millisecond),
		streams.WithMetricsInterval(0),
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = w.Run(ctx); close(done) }()
	<-w.Started()

	if _, err := streams.NewProducer(rdb).Publish(context.Background(), stream, "x"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("handler never called")
	}
	cancel()
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop")
	}

	pending, err := rdb.XPending(context.Background(), stream, group).Result()
	if err != nil {
		t.Fatalf("xpending: %v", err)
	}
	if pending.Count != 0 {
		t.Fatalf("entry left pending after a successful handler: count=%d", pending.Count)
	}
}
