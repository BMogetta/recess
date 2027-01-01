package health_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	promtest "github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/recess/shared/health"
)

func TestCollector_AllPassingIsReady(t *testing.T) {
	c := health.NewCollector(testTimeout, ok("postgres"), ok("redis"))
	want := `
# HELP recess_readiness_check 1 when the readiness check of a dependency passes, 0 when it fails or times out.
# TYPE recess_readiness_check gauge
recess_readiness_check{dependency="postgres"} 1
recess_readiness_check{dependency="redis"} 1
# HELP recess_ready 1 when every readiness check passes (/readyz answers 200), 0 otherwise.
# TYPE recess_ready gauge
recess_ready 1
`
	if err := promtest.CollectAndCompare(c, strings.NewReader(want)); err != nil {
		t.Fatal(err)
	}
}

func TestCollector_FailingCheckIsNotReady(t *testing.T) {
	c := health.NewCollector(testTimeout, ok("postgres"), failing("redis"))
	want := `
# HELP recess_readiness_check 1 when the readiness check of a dependency passes, 0 when it fails or times out.
# TYPE recess_readiness_check gauge
recess_readiness_check{dependency="postgres"} 1
recess_readiness_check{dependency="redis"} 0
# HELP recess_ready 1 when every readiness check passes (/readyz answers 200), 0 otherwise.
# TYPE recess_ready gauge
recess_ready 0
`
	if err := promtest.CollectAndCompare(c, strings.NewReader(want)); err != nil {
		t.Fatal(err)
	}
}

// A dependency that hangs fails its check at the timeout, so a scrape never
// waits longer than one /readyz probe.
func TestCollector_HangingCheckFailsAtTimeout(t *testing.T) {
	hang := health.Check{Name: "postgres", Probe: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	c := health.NewCollector(50*time.Millisecond, hang)
	want := `
# HELP recess_ready 1 when every readiness check passes (/readyz answers 200), 0 otherwise.
# TYPE recess_ready gauge
recess_ready 0
`
	start := time.Now()
	if err := promtest.CollectAndCompare(c, strings.NewReader(want), health.MetricReady); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("scrape took %v, want about the 50ms timeout", d)
	}
}

// The collector registers on a registry next to the other collectors of a
// service without clashing.
func TestCollector_Registers(t *testing.T) {
	reg := prometheus.NewPedanticRegistry()
	if err := reg.Register(health.NewCollector(testTimeout, ok("redis"))); err != nil {
		t.Fatalf("register: %v", err)
	}
	if n, err := promtest.GatherAndCount(reg, health.MetricReady, health.MetricCheck); err != nil || n != 2 {
		t.Fatalf("gathered %d series (err %v), want 2", n, err)
	}
}
