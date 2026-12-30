package streams

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Prometheus metrics exported by every Worker. Names are part of the
// monitoring contract (dashboards and alert rules reference them); rename
// only together with those. Documented in shared/contracts.md.
//
// Label values: stream is the source stream (e.g. "game.session.finished"),
// group is the consumer group (one per consuming service).
const (
	MetricMessagesProcessed = "recess_stream_messages_processed_total"
	MetricHandlerDuration   = "recess_stream_handler_duration_seconds"
	MetricGroupPending      = "recess_stream_group_pending"
	MetricGroupLag          = "recess_stream_group_lag"
	MetricOldestPendingAge  = "recess_stream_group_oldest_pending_age_seconds"
	MetricDLQLength         = "recess_stream_dlq_length"
)

// Values of the result label on MetricMessagesProcessed.
const (
	ResultOK        = "ok"        // handler succeeded, entry acked
	ResultRetry     = "retry"     // handler failed, entry left pending for reclaim
	ResultDLQ       = "dlq"       // handler failed MaxRetries times, entry moved to the DLQ
	ResultSkipped   = "skipped"   // handler returned ErrSkipAck
	ResultMalformed = "malformed" // entry had no payload field, acked and dropped
)

var (
	messagesProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: MetricMessagesProcessed,
		Help: "Stream entries handled by a consumer group, by outcome.",
	}, []string{"stream", "group", "result"})

	handlerDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    MetricHandlerDuration,
		Help:    "Time spent in the stream handler per entry.",
		Buckets: prometheus.DefBuckets,
	}, []string{"stream", "group"})

	groupPending = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricGroupPending,
		Help: "Entries delivered to the group but not acked yet (XINFO GROUPS pending).",
	}, []string{"stream", "group"})

	groupLag = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricGroupLag,
		Help: "Entries in the stream not yet delivered to the group (XINFO GROUPS lag). -1 when Redis cannot compute it.",
	}, []string{"stream", "group"})

	oldestPendingAge = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricOldestPendingAge,
		Help: "Seconds since the oldest pending (unacked) entry of the group was produced (stream ID timestamp, not delivery time). 0 when nothing is pending.",
	}, []string{"stream", "group"})

	dlqLength = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricDLQLength,
		Help: "Entries in the dead-letter stream of a source stream (XLEN {stream}.dlq).",
	}, []string{"stream", "dlq"})
)

// sampleGauges refreshes the group and DLQ gauges from Redis. Errors are
// logged and the affected gauges keep their previous value.
func (w *Worker) sampleGauges(ctx context.Context, now time.Time) {
	groups, err := w.rdb.XInfoGroups(ctx, w.stream).Result()
	if err != nil {
		w.log.WarnContext(ctx, "streams: metrics xinfo groups",
			"stream", w.stream, "group", w.group, "error", err)
	} else {
		for _, g := range groups {
			if g.Name != w.group {
				continue
			}
			groupPending.WithLabelValues(w.stream, w.group).Set(float64(g.Pending))
			groupLag.WithLabelValues(w.stream, w.group).Set(float64(g.Lag))
		}
	}

	pending, err := w.rdb.XPending(ctx, w.stream, w.group).Result()
	if err != nil {
		w.log.WarnContext(ctx, "streams: metrics xpending",
			"stream", w.stream, "group", w.group, "error", err)
	} else {
		age := 0.0
		if pending.Count > 0 {
			if ts, ok := streamIDTime(pending.Lower); ok && now.After(ts) {
				age = now.Sub(ts).Seconds()
			}
		}
		oldestPendingAge.WithLabelValues(w.stream, w.group).Set(age)
	}

	n, err := w.rdb.XLen(ctx, w.dlqStream).Result()
	if err != nil {
		w.log.WarnContext(ctx, "streams: metrics xlen dlq",
			"dlq", w.dlqStream, "error", err)
	} else {
		dlqLength.WithLabelValues(w.stream, w.dlqStream).Set(float64(n))
	}
}

func (w *Worker) metricsLoop(ctx context.Context) {
	if w.metricsInterval <= 0 {
		return
	}
	w.sampleGauges(ctx, time.Now())
	ticker := time.NewTicker(w.metricsInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			w.sampleGauges(ctx, now)
		}
	}
}

// streamIDTime returns the wall-clock time encoded in a stream entry ID
// ("<unix-ms>-<seq>").
func streamIDTime(id string) (time.Time, bool) {
	msPart, _, _ := strings.Cut(id, "-")
	ms, err := strconv.ParseInt(msPart, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.UnixMilli(ms), true
}
