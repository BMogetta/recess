package middleware

import (
	"bufio"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/recess/shared/logsafe"
)

// RequestLog logs one line per finished request through the context-aware
// slog call, so the record carries the request's trace_id and span_id and
// reaches Loki over OTLP next to the service's other logs. It replaces a
// router's built-in access logger, which writes to stdout only.
//
// The line has the method, the route pattern (never the raw path, which
// carries ids), the status, the response size in bytes and the duration.
// Everything derived from the request goes through logsafe. Probe and scrape
// endpoints are skipped, like in Tracing. A WebSocket upgrade is logged when
// the connection ends, with status 101.
//
// Mount it right after Tracing so the request context already holds the
// span, and before every middleware that can refuse the request, so refused
// requests (429, 403) are logged too.
func RequestLog(route RouteFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if untracedPaths[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			lw := &logWriter{ResponseWriter: w}
			next.ServeHTTP(lw, r)

			status := lw.status
			if status == 0 {
				status = http.StatusOK
			}
			level := slog.LevelInfo
			if status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			pattern := route(r)
			if pattern == "" {
				pattern = "unmatched"
			}
			slog.Log(r.Context(), level, "http request",
				"method", logsafe.Value(r.Method),
				"route", logsafe.Value(pattern),
				"status", status,
				"bytes", lw.bytes,
				"duration_ms", float64(time.Since(start).Microseconds())/1000,
			)
		})
	}
}

// logWriter remembers the status and the body size of the response.
type logWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (l *logWriter) WriteHeader(code int) {
	// 1xx answers are informational: the final status comes later.
	if l.status == 0 && code >= http.StatusOK {
		l.status = code
	}
	l.ResponseWriter.WriteHeader(code)
}

func (l *logWriter) Write(b []byte) (int, error) {
	if l.status == 0 {
		l.status = http.StatusOK
	}
	n, err := l.ResponseWriter.Write(b)
	l.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (l *logWriter) Unwrap() http.ResponseWriter { return l.ResponseWriter }

// Flush keeps http.Flusher working for handlers that assert it directly.
func (l *logWriter) Flush() {
	if f, ok := l.ResponseWriter.(http.Flusher); ok {
		if l.status == 0 {
			l.status = http.StatusOK
		}
		f.Flush()
	}
}

// Hijack keeps WebSocket upgrades working for libraries that assert
// http.Hijacker directly.
func (l *logWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := l.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("request log: response writer cannot be hijacked")
	}
	conn, rw, err := h.Hijack()
	if err == nil && l.status == 0 {
		l.status = http.StatusSwitchingProtocols
	}
	return conn, rw, err
}
