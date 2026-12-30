package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/recess/shared/health"
	"github.com/recess/shared/testutil"
)

const testTimeout = 500 * time.Millisecond

type body struct {
	Status  string   `json:"status"`
	Failing []string `json:"failing"`
}

func probe(t *testing.T, h http.Handler) (int, body) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, health.Path, nil))
	var b body
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("decode body %q: %v", w.Body.String(), err)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	return w.Code, b
}

func ok(name string) health.Check {
	return health.Check{Name: name, Probe: func(context.Context) error { return nil }}
}

func failing(name string) health.Check {
	return health.Check{Name: name, Probe: func(context.Context) error { return errors.New("down") }}
}

func TestReadiness_AllPass(t *testing.T) {
	code, b := probe(t, health.Readiness(testTimeout, ok("postgres"), ok("redis")))
	if code != http.StatusOK || b.Status != "ready" || len(b.Failing) != 0 {
		t.Fatalf("got %d %+v, want 200 ready", code, b)
	}
}

func TestReadiness_NoChecksIsReady(t *testing.T) {
	code, _ := probe(t, health.Readiness(testTimeout))
	if code != http.StatusOK {
		t.Fatalf("got %d, want 200", code)
	}
}

func TestReadiness_NamesEveryFailingDependencyInOrder(t *testing.T) {
	code, b := probe(t, health.Readiness(testTimeout, failing("postgres"), ok("redis"), failing("rating-service")))
	if code != http.StatusServiceUnavailable || b.Status != "not_ready" {
		t.Fatalf("got %d %+v, want 503 not_ready", code, b)
	}
	if want := []string{"postgres", "rating-service"}; !slices.Equal(b.Failing, want) {
		t.Fatalf("failing = %v, want %v", b.Failing, want)
	}
}

func TestReadiness_HangingDependencyFailsAtTimeout(t *testing.T) {
	hang := health.Check{Name: "postgres", Probe: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	start := time.Now()
	code, b := probe(t, health.Readiness(50*time.Millisecond, hang))
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"postgres"}) {
		t.Fatalf("got %d %+v, want 503 failing postgres", code, b)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("probe took %s, want it bounded by the timeout", elapsed)
	}
}

func TestReadiness_ProbeIgnoringContextStillBoundedByTimeout(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	stuck := health.Check{Name: "redis", Probe: func(context.Context) error {
		<-release
		return nil
	}}
	start := time.Now()
	code, b := probe(t, health.Readiness(50*time.Millisecond, ok("postgres"), stuck))
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"redis"}) {
		t.Fatalf("got %d %+v, want 503 failing redis", code, b)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("probe took %s, want it bounded by the timeout", elapsed)
	}
}

func TestReadiness_PanickingProbeFailsItsCheck(t *testing.T) {
	boom := health.Check{Name: "postgres", Probe: func(context.Context) error { panic("nil pool") }}
	code, b := probe(t, health.Readiness(testTimeout, boom, ok("redis")))
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"postgres"}) {
		t.Fatalf("got %d %+v, want 503 failing postgres", code, b)
	}
}

func TestRedis(t *testing.T) {
	rdb, mr := testutil.NewTestRedis(t)
	h := health.Readiness(testTimeout, health.Redis(rdb))

	if code, _ := probe(t, h); code != http.StatusOK {
		t.Fatalf("redis up: got %d, want 200", code)
	}
	mr.Close()
	code, b := probe(t, h)
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"redis"}) {
		t.Fatalf("redis down: got %d %+v, want 503 failing redis", code, b)
	}
}

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func TestPostgres(t *testing.T) {
	if code, _ := probe(t, health.Readiness(testTimeout, health.Postgres(pinger{}))); code != http.StatusOK {
		t.Fatalf("postgres up: got %d, want 200", code)
	}
	code, b := probe(t, health.Readiness(testTimeout, health.Postgres(pinger{err: errors.New("refused")})))
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"postgres"}) {
		t.Fatalf("postgres down: got %d %+v, want 503 failing postgres", code, b)
	}
}

func dial(t *testing.T, addr string) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestGRPC_PeerUp(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	h := health.Readiness(2*time.Second, health.GRPC("game-server", dial(t, lis.Addr().String())))
	if code, b := probe(t, h); code != http.StatusOK {
		t.Fatalf("got %d %+v, want 200", code, b)
	}
}

func TestGRPC_PeerDown(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()

	h := health.Readiness(testTimeout, health.GRPC("game-server", dial(t, addr)))
	code, b := probe(t, h)
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"game-server"}) {
		t.Fatalf("got %d %+v, want 503 failing game-server", code, b)
	}
}

func TestGRPC_ClosedConnection(t *testing.T) {
	conn := dial(t, "127.0.0.1:1")
	_ = conn.Close()
	code, b := probe(t, health.Readiness(testTimeout, health.GRPC("user-service", conn)))
	if code != http.StatusServiceUnavailable || !slices.Equal(b.Failing, []string{"user-service"}) {
		t.Fatalf("got %d %+v, want 503 failing user-service", code, b)
	}
}

func TestMount(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := health.Mount(next, health.Readiness(testTimeout, failing("redis")))

	cases := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, health.Path, http.StatusServiceUnavailable},
		{http.MethodHead, health.Path, http.StatusTeapot},
		{http.MethodPost, health.Path, http.StatusTeapot},
		{http.MethodGet, "/healthz", http.StatusTeapot},
		{http.MethodGet, "/readyz/extra", http.StatusTeapot},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		if w.Code != c.want {
			t.Errorf("%s %s: got %d, want %d", c.method, c.path, w.Code, c.want)
		}
	}
}
