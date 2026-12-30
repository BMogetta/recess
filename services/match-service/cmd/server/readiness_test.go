package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/recess/shared/health"
	"github.com/recess/shared/testutil"
)

func TestReadyChecks(t *testing.T) {
	const timeout = time.Second

	probe := func(t *testing.T, checks []health.Check) (int, string) {
		t.Helper()
		w := httptest.NewRecorder()
		health.Readiness(timeout, checks...).ServeHTTP(w, httptest.NewRequest(http.MethodGet, health.Path, nil))
		return w.Code, w.Body.String()
	}

	t.Run("ready when redis answers", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probe(t, readyChecks(rdb))
		if code != http.StatusOK {
			t.Fatalf("got %d %s, want 200", code, body)
		}
	})

	t.Run("not ready when redis is down", func(t *testing.T) {
		rdb, mr := testutil.NewTestRedis(t)
		mr.Close()
		code, body := probe(t, readyChecks(rdb))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["redis"]`) {
			t.Fatalf("got %d %s, want 503 failing redis", code, body)
		}
	})
}
