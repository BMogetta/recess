package health

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Prometheus metric names exported by Collector. Part of the monitoring
// contract (the ServiceNotReady alert references them); rename only
// together with it. Documented in shared/contracts.md.
const (
	MetricReady = "recess_ready"
	MetricCheck = "recess_readiness_check"
)

// Collector is a prometheus.Collector that runs the readiness checks at
// scrape time and reports each one (1 passing, 0 failing, by dependency)
// and the overall result (1 when every check passes): the answer /readyz
// gives. It probes on its own instead of recording /readyz calls because
// nothing calls /readyz under Docker Compose (healthchecks use /healthz),
// so recorded results would never exist there.
//
// Register it with the same checks as the /readyz handler:
// prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, checks...)).
type Collector struct {
	timeout time.Duration
	checks  []Check

	ready *prometheus.Desc
	check *prometheus.Desc
}

// NewCollector builds a collector for checks, each scrape bounded by
// timeout like one /readyz probe.
func NewCollector(timeout time.Duration, checks ...Check) *Collector {
	return &Collector{
		timeout: timeout,
		checks:  checks,
		ready: prometheus.NewDesc(MetricReady,
			"1 when every readiness check passes (/readyz answers 200), 0 otherwise.",
			nil, nil),
		check: prometheus.NewDesc(MetricCheck,
			"1 when the readiness check of a dependency passes, 0 when it fails or times out.",
			[]string{"dependency"}, nil),
	}
}

// Describe implements prometheus.Collector.
func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.ready
	ch <- c.check
}

// Collect implements prometheus.Collector.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	ready := 1.0
	for i, err := range runAll(ctx, c.checks) {
		v := 1.0
		if err != nil {
			v, ready = 0, 0
			slog.WarnContext(ctx, "readiness check failed", "dependency", c.checks[i].Name, "error", err)
		}
		ch <- prometheus.MustNewConstMetric(c.check, prometheus.GaugeValue, v, c.checks[i].Name)
	}
	ch <- prometheus.MustNewConstMetric(c.ready, prometheus.GaugeValue, ready)
}
