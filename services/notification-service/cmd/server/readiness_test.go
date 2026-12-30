package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/recess/shared/health"
	"github.com/recess/shared/testutil"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func probeReady(t *testing.T, h http.Handler) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, health.Path, nil))
	return w.Code, w.Body.String()
}

func TestReadyChecks(t *testing.T) {
	const timeout = 500 * time.Millisecond

	t.Run("ready when postgres and redis answer", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb)...))
		if code != http.StatusOK {
			t.Fatalf("got %d %s, want 200", code, body)
		}
	})

	t.Run("not ready when postgres is down", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{err: errors.New("refused")}, rdb)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["postgres"]`) {
			t.Fatalf("got %d %s, want 503 failing postgres", code, body)
		}
	})

	t.Run("not ready when redis is down", func(t *testing.T) {
		rdb, mr := testutil.NewTestRedis(t)
		mr.Close()
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["redis"]`) {
			t.Fatalf("got %d %s, want 503 failing redis", code, body)
		}
	})
}
