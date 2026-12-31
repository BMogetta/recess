package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/recess/shared/health"
	"github.com/recess/shared/testutil"
)

// grpcPeer returns a client for a local gRPC server, or for a closed port
// when up is false.
func grpcPeer(t *testing.T, up bool) *grpc.ClientConn {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	if up {
		srv := grpc.NewServer()
		go func() { _ = srv.Serve(lis) }()
		t.Cleanup(srv.Stop)
	} else {
		_ = lis.Close()
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func notDraining() bool { return false }

func TestReadyChecks(t *testing.T) {
	const timeout = time.Second

	probe := func(t *testing.T, checks []health.Check) (int, string) {
		t.Helper()
		w := httptest.NewRecorder()
		health.Readiness(timeout, checks...).ServeHTTP(w, httptest.NewRequest(http.MethodGet, health.Path, nil))
		return w.Code, w.Body.String()
	}

	t.Run("ready when redis and user-service answer", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probe(t, readyChecks(rdb, grpcPeer(t, true), notDraining))
		if code != http.StatusOK {
			t.Fatalf("got %d %s, want 200", code, body)
		}
	})

	t.Run("not ready when redis is down", func(t *testing.T) {
		rdb, mr := testutil.NewTestRedis(t)
		mr.Close()
		code, body := probe(t, readyChecks(rdb, grpcPeer(t, true), notDraining))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["redis"]`) {
			t.Fatalf("got %d %s, want 503 failing redis", code, body)
		}
	})

	t.Run("not ready when user-service is down", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probe(t, readyChecks(rdb, grpcPeer(t, false), notDraining))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["user-service"]`) {
			t.Fatalf("got %d %s, want 503 failing user-service", code, body)
		}
	})

	t.Run("not ready once draining", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probe(t, readyChecks(rdb, grpcPeer(t, true), func() bool { return true }))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["draining"]`) {
			t.Fatalf("got %d %s, want 503 failing draining", code, body)
		}
	})
}
