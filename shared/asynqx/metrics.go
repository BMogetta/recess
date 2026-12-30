package asynqx

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
)

// Prometheus metric names exported by QueueCollector. Part of the
// monitoring contract (dashboards and alert rules reference them); rename
// only together with those. Documented in shared/contracts.md.
const (
	MetricQueueSize      = "recess_asynq_queue_size"
	MetricQueueLatency   = "recess_asynq_queue_latency_seconds"
	MetricTasksProcessed = "recess_asynq_tasks_processed_total"
	MetricTasksFailed    = "recess_asynq_tasks_failed_total"
	MetricQueuePaused    = "recess_asynq_queue_paused"
)

// Values of the state label on MetricQueueSize.
const (
	StatePending     = "pending"
	StateActive      = "active"
	StateScheduled   = "scheduled"
	StateRetry       = "retry"
	StateArchived    = "archived"
	StateCompleted   = "completed"
	StateAggregating = "aggregating"
)

// Inspector is the subset of *asynq.Inspector the collector needs.
type Inspector interface {
	GetQueueInfo(queue string) (*asynq.QueueInfo, error)
}

// QueueCollector is a prometheus.Collector that reads queue stats from
// Redis through the Asynq inspector at scrape time.
//
// Register it in the service that owns the queues (the one running the
// asynq.Server for them) and pass those queue names explicitly, so two
// services sharing one Redis do not both report the same queue.
//
// Values come from Redis, so every replica reports the same cluster-wide
// numbers: aggregate with max by (queue), never sum.
type QueueCollector struct {
	inspector Inspector
	queues    []string

	size      *prometheus.Desc
	latency   *prometheus.Desc
	processed *prometheus.Desc
	failed    *prometheus.Desc
	paused    *prometheus.Desc
}

// NewQueueCollector builds a collector for the given queues.
func NewQueueCollector(inspector Inspector, queues ...string) *QueueCollector {
	return &QueueCollector{
		inspector: inspector,
		queues:    queues,
		size: prometheus.NewDesc(MetricQueueSize,
			"Tasks in an Asynq queue, by state.",
			[]string{"queue", "state"}, nil),
		latency: prometheus.NewDesc(MetricQueueLatency,
			"Age of the oldest pending task in the queue (0 when empty).",
			[]string{"queue"}, nil),
		processed: prometheus.NewDesc(MetricTasksProcessed,
			"Tasks processed from the queue, succeeded or failed (cumulative, kept in Redis).",
			[]string{"queue"}, nil),
		failed: prometheus.NewDesc(MetricTasksFailed,
			"Tasks whose handler returned an error (cumulative, kept in Redis).",
			[]string{"queue"}, nil),
		paused: prometheus.NewDesc(MetricQueuePaused,
			"1 when the queue is paused, 0 otherwise.",
			[]string{"queue"}, nil),
	}
}

// Describe implements prometheus.Collector.
func (c *QueueCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.size
	ch <- c.latency
	ch <- c.processed
	ch <- c.failed
	ch <- c.paused
}

// Collect implements prometheus.Collector. A queue that has never seen a
// task does not exist in Redis yet; it is reported as empty rather than
// dropped, so alert expressions always have a series to evaluate.
func (c *QueueCollector) Collect(ch chan<- prometheus.Metric) {
	for _, q := range c.queues {
		info, err := c.inspector.GetQueueInfo(q)
		if err != nil {
			if !isQueueNotFound(err) {
				slog.Warn("asynqx: queue metrics", "queue", q, "error", err)
				continue
			}
			info = &asynq.QueueInfo{Queue: q}
		}
		sizes := []struct {
			state string
			n     int
		}{
			{StatePending, info.Pending},
			{StateActive, info.Active},
			{StateScheduled, info.Scheduled},
			{StateRetry, info.Retry},
			{StateArchived, info.Archived},
			{StateCompleted, info.Completed},
			{StateAggregating, info.Aggregating},
		}
		for _, s := range sizes {
			ch <- prometheus.MustNewConstMetric(c.size, prometheus.GaugeValue, float64(s.n), q, s.state)
		}
		ch <- prometheus.MustNewConstMetric(c.latency, prometheus.GaugeValue, info.Latency.Seconds(), q)
		ch <- prometheus.MustNewConstMetric(c.processed, prometheus.CounterValue, float64(info.ProcessedTotal), q)
		ch <- prometheus.MustNewConstMetric(c.failed, prometheus.CounterValue, float64(info.FailedTotal), q)
		paused := 0.0
		if info.Paused {
			paused = 1
		}
		ch <- prometheus.MustNewConstMetric(c.paused, prometheus.GaugeValue, paused, q)
	}
}

// isQueueNotFound matches asynq's internal QueueNotFoundError, which is not
// exported for errors.As. A queue only exists in Redis once a task was
// enqueued to it.
func isQueueNotFound(err error) bool {
	return errors.Is(err, asynq.ErrQueueNotFound) || strings.Contains(err.Error(), "does not exist")
}
