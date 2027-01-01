// Package health serves the readiness probe (/readyz) every Go service
// exposes next to its static liveness probe (/healthz).
//
// Liveness answers "is the process alive" and never looks at dependencies, so
// an outage of Postgres or Redis does not make the orchestrator restart every
// pod. Readiness answers "can this replica serve traffic right now": it
// probes the dependencies the service cannot work without and fails while
// any of them is down, so the replica is taken out of load balancing instead
// of restarted. Optional dependencies (feature flags, the telemetry
// exporter) never belong in a readiness check.
package health

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
)

// Path is where every service serves its readiness probe.
const Path = "/readyz"

// DefaultTimeout bounds one readiness probe. The orchestrator's probe timeout
// must be longer (Kubernetes defaults to 1s, so set timeoutSeconds to at
// least 3) for a hanging dependency to show up as a 503 naming it instead of
// a probe timeout.
const DefaultTimeout = 2 * time.Second

// Check is one required dependency. Probe returns nil when the dependency
// answers. Readiness stops waiting for a probe at the timeout even if the
// probe ignores ctx (go-redis does unless ContextTimeoutEnabled is set).
type Check struct {
	Name  string
	Probe func(ctx context.Context) error
}

// Pinger is anything that can ping its backend, such as a pgxpool.Pool or a
// service store wrapping one.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Postgres checks the database behind db.
func Postgres(db Pinger) Check {
	return Check{Name: "postgres", Probe: db.Ping}
}

// Redis checks rdb with a PING.
func Redis(rdb redis.UniversalClient) Check {
	return Check{
		Name:  "redis",
		Probe: func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
	}
}

// GRPC checks that conn reaches its peer: the probe passes once the
// connection is READY and fails if it does not get there before ctx ends.
// An idle connection is asked to connect, and one in TRANSIENT_FAILURE has
// its reconnect backoff reset so a peer that came back is noticed on the
// next probe instead of after the backoff (up to two minutes).
func GRPC(name string, conn *grpc.ClientConn) Check {
	return Check{
		Name: name,
		Probe: func(ctx context.Context) error {
			for {
				state := conn.GetState()
				switch state {
				case connectivity.Ready:
					return nil
				case connectivity.Shutdown:
					return errors.New("connection is shut down")
				case connectivity.Idle:
					conn.Connect()
				case connectivity.TransientFailure:
					conn.ResetConnectBackoff()
				case connectivity.Connecting:
				}
				if !conn.WaitForStateChange(ctx, state) {
					return fmt.Errorf("not ready (state %s): %w", state, ctx.Err())
				}
			}
		},
	}
}

// response is the probe body. Failing names dependencies only: error text
// can carry hosts or driver details and goes to the log instead.
type response struct {
	Status  string   `json:"status"`
	Failing []string `json:"failing,omitempty"`
}

// Readiness returns the /readyz handler: 200 {"status":"ready"} when every
// check passes within timeout, 503 {"status":"not_ready","failing":[...]}
// naming the failing dependencies otherwise. Checks run concurrently.
func Readiness(timeout time.Duration, checks ...Check) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		res := response{Status: "ready"}
		for i, err := range runAll(ctx, checks) {
			if err == nil {
				continue
			}
			res.Failing = append(res.Failing, checks[i].Name)
			slog.WarnContext(r.Context(), "readiness check failed", "dependency", checks[i].Name, "error", err)
		}

		status := http.StatusOK
		if len(res.Failing) > 0 {
			res.Status = "not_ready"
			status = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(res)
	})
}

// runAll runs every check concurrently and returns their errors in order.
func runAll(ctx context.Context, checks []Check) []error {
	errs := make([]error, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Go(func() { errs[i] = run(ctx, c) })
	}
	wg.Wait()
	return errs
}

// run waits for c.Probe until it returns or ctx ends, whichever comes first.
// A probe still running at the deadline finishes in the background; its
// result is dropped. A panicking probe fails its check instead of the
// process: it runs outside the request goroutine, where no recoverer sits.
func run(ctx context.Context, c Check) error {
	done := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("probe panicked: %v", p)
			}
		}()
		done <- c.Probe(ctx)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Mount serves GET on Path with ready and passes every other request to
// next. Services whose router is built outside main use it to add the probe
// without threading dependencies into the router; it also keeps probes out
// of the router's middleware (request tracing, rate limiting).
func Mount(next, ready http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == Path && r.Method == http.MethodGet {
			ready.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
