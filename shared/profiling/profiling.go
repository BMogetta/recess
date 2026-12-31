// Package profiling serves net/http/pprof on a listener of its own, apart
// from a service's main router, for a continuous profiler (Pyroscope) to
// scrape inside the cluster.
//
// The listener is internal only. It binds loopback by default; a deployment
// that runs a profiler opens it with PPROF_ADDR, which requires a network
// policy that lets only the profiler reach the port. Its port is never routed
// by Traefik and never published by Docker Compose. Never mount Handler on a
// service's main router.
package profiling

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"time"

	"github.com/recess/shared/config"
)

// PathPrefix is where the profiles are served on the profiling listener.
const PathPrefix = "/debug/pprof/"

const (
	readHeaderTimeout = 5 * time.Second
	// writeTimeout must exceed the longest CPU profile or trace a scraper asks
	// for (?seconds=N): pprof refuses a duration past the server's write
	// timeout. Pyroscope asks for about one scrape interval (15s by default).
	writeTimeout    = 65 * time.Second
	idleTimeout     = 60 * time.Second
	shutdownTimeout = 5 * time.Second
)

// Handler returns a mux that serves only the pprof endpoints, under
// PathPrefix. The handlers are registered explicitly on this private mux
// rather than relying on the http.DefaultServeMux registration that the
// net/http/pprof import performs, which no service serves.
//
// /debug/pprof/cmdline is left out on purpose: it prints the process
// arguments and no profiler needs it.
func Handler() http.Handler {
	mux := http.NewServeMux()
	// Index also serves every named runtime profile (heap, allocs, goroutine,
	// mutex, block, threadcreate) as PathPrefix + name.
	mux.HandleFunc(PathPrefix, pprof.Index)
	mux.HandleFunc(PathPrefix+"profile", pprof.Profile)
	mux.HandleFunc(PathPrefix+"symbol", pprof.Symbol)
	mux.HandleFunc(PathPrefix+"trace", pprof.Trace)
	mux.Handle(PathPrefix+"cmdline", http.NotFoundHandler())
	return mux
}

// Serve starts the profiling listener described by cfg and returns its bound
// address, or nil without listening when cfg is disabled. The server stops
// when ctx is done.
func Serve(ctx context.Context, cfg config.ProfilingConfig) (net.Addr, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", cfg.Addr, err)
	}
	srv := &http.Server{
		Handler:           Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "pprof serve", "error", err)
		}
	}()
	return lis.Addr(), nil
}

// Start is Serve for a service's main: it logs the outcome and never fails
// the service, since profiling is optional. Call it once, right after the
// signal context is created.
func Start(ctx context.Context, cfg config.ProfilingConfig) {
	addr, err := Serve(ctx, cfg)
	switch {
	case err != nil:
		slog.WarnContext(ctx, "pprof listener failed, continuing without it", "error", err)
	case addr == nil:
		slog.InfoContext(ctx, "pprof disabled (PPROF_ENABLED=false)")
	default:
		slog.InfoContext(ctx, "pprof listening", "addr", addr.String())
	}
}
