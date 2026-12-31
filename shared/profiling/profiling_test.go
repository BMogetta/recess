package profiling

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/recess/shared/config"
	"github.com/recess/shared/profiling/profilingtest"
)

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestServe_ServesPprofOnItsOwnListener(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	addr, err := Serve(ctx, config.ProfilingConfig{Enabled: true, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if addr == nil {
		t.Fatal("Serve returned no address while enabled")
	}
	base := "http://" + addr.String()

	code, body := get(t, base+PathPrefix)
	if code != http.StatusOK || !strings.Contains(body, "Types of profiles available") {
		t.Fatalf("GET %s: status %d, want the pprof index", PathPrefix, code)
	}
	for _, p := range []string{"heap", "goroutine", "allocs", "mutex", "block"} {
		if code, _ := get(t, base+PathPrefix+p); code != http.StatusOK {
			t.Errorf("GET %s%s: status %d, want 200", PathPrefix, p, code)
		}
	}
	// The process arguments are not exposed.
	if code, _ := get(t, base+PathPrefix+"cmdline"); code != http.StatusNotFound {
		t.Errorf("GET %scmdline: status %d, want 404", PathPrefix, code)
	}
	// Only pprof lives here: no fallback to http.DefaultServeMux or anything else.
	for _, p := range []string{"/", "/healthz", "/metrics"} {
		if code, _ := get(t, base+p); code != http.StatusNotFound {
			t.Errorf("GET %s on the profiling listener: status %d, want 404", p, code)
		}
	}
}

func TestServe_StopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	addr, err := Serve(ctx, config.ProfilingConfig{Enabled: true, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	cancel()

	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://" + addr.String() + PathPrefix)
		if err != nil {
			return
		}
		_ = resp.Body.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("profiling listener still serving after the context was cancelled")
}

func TestServe_DisabledByEnv(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "false")
	addr, err := Serve(context.Background(), config.LoadProfiling("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	if addr != nil {
		t.Fatalf("Serve listened on %s with PPROF_ENABLED=false", addr)
	}
}

func TestServe_ListenError(t *testing.T) {
	if _, err := Serve(context.Background(), config.ProfilingConfig{Enabled: true, Addr: "not-an-address"}); err == nil {
		t.Fatal("Serve accepted an invalid address")
	}
}

// The net/http/pprof import registers its handlers on http.DefaultServeMux.
// No service serves that mux, and Handler must not depend on it either.
func TestHandler_IsPrivateMux(t *testing.T) {
	if Handler() == http.DefaultServeMux {
		t.Fatal("Handler returned http.DefaultServeMux")
	}
}

func TestAssertNotServed_PassesOnPlainRouter(t *testing.T) {
	profilingtest.AssertNotServed(t, http.NewServeMux())
}

func TestAssertNotServed_CatchesPprof(t *testing.T) {
	ft := &fakeTB{TB: t}
	profilingtest.AssertNotServed(ft, Handler())
	if !ft.failed {
		t.Fatal("AssertNotServed did not flag a router that serves pprof")
	}
}

type fakeTB struct {
	testing.TB
	failed bool
}

func (f *fakeTB) Helper()               {}
func (f *fakeTB) Errorf(string, ...any) { f.failed = true }
