package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/recess/shared/logsafe"
)

// Recoverer is a chi-compatible middleware that recovers from panics,
// logs the stack trace via slog, and returns a generic 500 JSON error.
// Unlike chi's built-in Recoverer, it never exposes internal details to clients.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer recoverPanic(w, r)
		next.ServeHTTP(w, r)
	})
}

// recoverPanic must be deferred directly: recover only stops a panic when
// called by the deferred function itself.
func recoverPanic(w http.ResponseWriter, r *http.Request) {
	rv := recover()
	if rv == nil {
		return
	}
	slog.ErrorContext(r.Context(), "panic recovered",
		"error", logsafe.Value(fmt.Sprint(rv)),
		"method", r.Method,
		"path", logsafe.Value(r.URL.Path),
		"stack", string(debug.Stack()),
	)

	if r.Header.Get("Connection") != "Upgrade" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal error"}`))
	}
}
