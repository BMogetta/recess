package health

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLivenessURL(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{":8080", "http://127.0.0.1:8080/healthz"},
		{"0.0.0.0:8081", "http://127.0.0.1:8081/healthz"},
		{"[::]:8082", "http://127.0.0.1:8082/healthz"},
		{"127.0.0.1:8083", "http://127.0.0.1:8083/healthz"},
		{"10.0.0.5:8084", "http://10.0.0.5:8084/healthz"},
		{"[::1]:8085", "http://[::1]:8085/healthz"},
		{"localhost:8086", "http://localhost:8086/healthz"},
	}
	for _, c := range cases {
		got, err := LivenessURL(c.addr)
		if err != nil {
			t.Errorf("LivenessURL(%q) error: %v", c.addr, err)
			continue
		}
		if got != c.want {
			t.Errorf("LivenessURL(%q) = %q, want %q", c.addr, got, c.want)
		}
	}
}

func TestLivenessURLRejectsAddressWithoutPort(t *testing.T) {
	for _, addr := range []string{"", "8080", "localhost", "localhost:"} {
		if got, err := LivenessURL(addr); err == nil {
			t.Errorf("LivenessURL(%q) = %q, want error", addr, got)
		}
	}
}

// listenAddr returns the server's port as a wildcard listen address, the
// shape services pass (":8080"), when the server is on IPv4 loopback (where
// the wildcard maps). On a host without it httptest binds [::1], so the
// explicit address is returned instead.
func listenAddr(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	hostPort := strings.TrimPrefix(srv.URL, "http://")
	host, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		t.Fatalf("split %q: %v", srv.URL, err)
	}
	if host != "127.0.0.1" {
		return hostPort
	}
	return ":" + port
}

func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckLivenessOK(t *testing.T) {
	var gotPath, gotMethod string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		_, _ = w.Write([]byte("ok"))
	})

	if err := CheckLiveness(context.Background(), srv.Client(), listenAddr(t, srv)); err != nil {
		t.Fatalf("CheckLiveness: %v", err)
	}
	if gotPath != LivenessPath || gotMethod != http.MethodGet {
		t.Errorf("request = %s %s, want GET %s", gotMethod, gotPath, LivenessPath)
	}
}

func TestCheckLivenessFailsOnNon200(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	err := CheckLiveness(context.Background(), srv.Client(), listenAddr(t, srv))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("CheckLiveness error = %v, want status 503", err)
	}
}

func TestCheckLivenessFailsWhenNothingListens(t *testing.T) {
	// Port 1 (tcpmux) is reserved and never served here; a freed ephemeral
	// port could be reused by a parallel test process.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := CheckLiveness(ctx, http.DefaultClient, "127.0.0.1:1"); err == nil {
		t.Fatal("CheckLiveness succeeded with no listener")
	}
}

func TestCheckLivenessHonoursContextDeadline(t *testing.T) {
	release := make(chan struct{})
	srv := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := CheckLiveness(ctx, srv.Client(), listenAddr(t, srv)); err == nil {
		t.Fatal("CheckLiveness succeeded against a hung server")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("CheckLiveness took %v, want it bounded by the context", elapsed)
	}
}

func TestRunHealthcheckExitCodes(t *testing.T) {
	ok := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	if code := runHealthcheck(listenAddr(t, ok)); code != 0 {
		t.Errorf("healthy server: exit code %d, want 0", code)
	}

	down := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if code := runHealthcheck(listenAddr(t, down)); code != 1 {
		t.Errorf("failing server: exit code %d, want 1", code)
	}

	if code := runHealthcheck("not-an-address"); code != 1 {
		t.Errorf("bad address: exit code %d, want 1", code)
	}
}
