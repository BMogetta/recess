package signerwatch

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/auth-service/internal/openbao/openbaotest"
	"github.com/recess/shared/middleware"
)

const tick = 5 * time.Millisecond

// fakeChecker fails while err is set and counts its checks.
type fakeChecker struct {
	mu     sync.Mutex
	err    error
	checks int
}

func (f *fakeChecker) Check(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks++
	return f.err
}

func (f *fakeChecker) set(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeChecker) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks
}

// syncBuffer is a log sink safe for the loop's goroutine.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func waitGauge(t *testing.T, g prometheus.Gauge, want float64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for testutil.ToFloat64(g) != want {
		if time.Now().After(deadline) {
			t.Fatalf("gauge = %v, want %v", testutil.ToFloat64(g), want)
		}
		time.Sleep(time.Millisecond)
	}
}

// waitChecks waits until c has run n more checks than it had at the call.
func waitChecks(t *testing.T, c *fakeChecker, n int) {
	t.Helper()
	target := c.count() + n
	deadline := time.Now().Add(5 * time.Second)
	for c.count() < target {
		if time.Now().After(deadline) {
			t.Fatalf("checks = %d, want %d", c.count(), target)
		}
		time.Sleep(time.Millisecond)
	}
}

func runLoop(t *testing.T, c Checker, g prometheus.Gauge, log *slog.Logger) (cancel func(), done <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan struct{})
	go func() {
		Run(ctx, c, tick, g, log)
		close(ch)
	}()
	t.Cleanup(func() {
		cancel()
		<-ch
	})
	return cancel, ch
}

func TestRun_SetsGaugeAndLogsStateChangesOnce(t *testing.T) {
	c := &fakeChecker{}
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: "test_available"})
	var logs syncBuffer
	runLoop(t, c, g, slog.New(slog.NewTextHandler(&logs, nil)))

	waitGauge(t, g, 1)
	if strings.Contains(logs.String(), "signer") {
		t.Fatalf("logged while healthy: %s", logs.String())
	}

	c.set(errors.New("openbao: connection refused"))
	waitGauge(t, g, 0)
	waitChecks(t, c, 3)
	if n := strings.Count(logs.String(), "token signer unavailable"); n != 1 {
		t.Fatalf("unavailable logged %d times, want 1: %s", n, logs.String())
	}

	c.set(nil)
	waitGauge(t, g, 1)
	waitChecks(t, c, 3)
	if n := strings.Count(logs.String(), "token signer available again"); n != 1 {
		t.Fatalf("recovery logged %d times, want 1: %s", n, logs.String())
	}
}

func TestRun_StopsOnCancel(t *testing.T) {
	c := &fakeChecker{}
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: "test_available"})
	cancel, done := runLoop(t, c, g, slog.New(slog.DiscardHandler))
	waitChecks(t, c, 2)

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	after := c.count()
	time.Sleep(10 * tick)
	if c.count() != after {
		t.Fatalf("checks went on after Run returned: %d -> %d", after, c.count())
	}
}

// cancelChecker cancels the loop's context during its check and fails, as
// an OpenBao call cut short by shutdown does.
type cancelChecker struct{ cancel context.CancelFunc }

func (c cancelChecker) Check(context.Context) error {
	c.cancel()
	return context.Canceled
}

func TestRun_CheckCutShortByShutdownKeepsGauge(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: "test_available"})
	g.Set(1)
	Run(ctx, cancelChecker{cancel: cancel}, tick, g, slog.New(slog.DiscardHandler))
	if v := testutil.ToFloat64(g); v != 1 {
		t.Fatalf("gauge = %v after a canceled check, want 1", v)
	}
}

func TestStart_LocalSignerStartsNoLoop(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	local, err := authjwt.NewLocalSigner(priv)
	if err != nil {
		t.Fatal(err)
	}
	reg := prometheus.NewRegistry()
	if Start(t.Context(), local, tick, reg, slog.New(slog.DiscardHandler)) {
		t.Fatal("Start watched the local signer")
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	if len(families) != 0 {
		t.Fatalf("local signer registered %d metric families, want none", len(families))
	}
}

// With the transit signer, the gauge follows OpenBao without any sign-in:
// it drops to 0 within a check interval of OpenBao going away.
func TestStart_TransitSignerReportsOutage(t *testing.T) {
	fake := openbaotest.New(t)
	verifier, err := middleware.NewTokenVerifier([]ed25519.PublicKey{fake.PublicKey(1)})
	if err != nil {
		t.Fatal(err)
	}
	client, err := openbao.New(fake.Config())
	if err != nil {
		t.Fatal(err)
	}
	signer := authjwt.NewTransitSigner(client, openbaotest.Key, verifier)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	reg := prometheus.NewRegistry()
	if !Start(ctx, signer, tick, reg, slog.New(slog.DiscardHandler)) {
		t.Fatal("Start did not watch the transit signer")
	}
	value := func() float64 {
		t.Helper()
		families, err := reg.Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range families {
			if f.GetName() == MetricName {
				return f.GetMetric()[0].GetGauge().GetValue()
			}
		}
		return -1
	}
	waitValue := func(want float64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for value() != want {
			if time.Now().After(deadline) {
				t.Fatalf("%s = %v, want %v", MetricName, value(), want)
			}
			time.Sleep(time.Millisecond)
		}
	}

	waitValue(1)
	fake.Server.Close()
	waitValue(0)
}
