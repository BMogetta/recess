package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
)

// Audited declares that the route takes the admin action named action (one
// of the shared/audit Action constants) and writes an audit record for it.
// The handler calls MarkAuditRecorded once the
// record is written (or committed to the outbox); a request that succeeds
// (status below 400) without that call is logged as an unaudited admin
// action. Route tests find the declaration with IsAudited.
func Audited(action string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return &auditedHandler{action: action, next: next}
	}
}

// auditedHandler is a named type so IsAudited can recognize the middleware in
// a route's chain.
type auditedHandler struct {
	action string
	next   http.Handler
}

type auditRecordedKey struct{}

// mark is set by MarkAuditRecorded on the request the middleware wraps.
type auditMark struct{ recorded bool }

func (h *auditedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m := &auditMark{}
	sw := &auditStatusWriter{ResponseWriter: w, status: http.StatusOK}
	h.next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), auditRecordedKey{}, m)))
	if sw.status < http.StatusBadRequest && !m.recorded {
		slog.ErrorContext(r.Context(), "audit: admin action succeeded without an audit record",
			"action", h.action, "method", r.Method, "status", sw.status)
	}
}

// MarkAuditRecorded tells the Audited middleware of this request that the audit
// record was written. It does nothing outside an Audited route.
func MarkAuditRecorded(ctx context.Context) {
	if m, ok := ctx.Value(auditRecordedKey{}).(*auditMark); ok {
		m.recorded = true
	}
}

type auditStatusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *auditStatusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *auditStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// IsAudited reports whether mw is an Audited middleware.
func IsAudited(mw func(http.Handler) http.Handler) bool {
	_, ok := mw(http.NotFoundHandler()).(*auditedHandler)
	return ok
}

// IsAdminPath reports whether pattern is under an /admin/ path segment.
func IsAdminPath(pattern string) bool {
	return strings.Contains(pattern, "/admin/")
}

// RoutesWithoutAudit returns, sorted, the POST, PUT, PATCH and DELETE routes
// that isAdmin flags and that carry no Audited middleware, unless exempt
// lists them (keys as RouteKey builds them, values the reason the
// route needs no audit record). stale lists the exempt entries that match no
// such route, so the allowlist cannot outlive the routes it excuses.
func RoutesWithoutAudit(routes []Route, isAdmin func(Route) bool, exempt map[string]string) (missing, stale []string) {
	used := make(map[string]bool, len(exempt))
	for _, rt := range routes {
		switch rt.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			continue
		}
		if !isAdmin(rt) || slices.ContainsFunc(rt.Middlewares, IsAudited) {
			continue
		}
		key := RouteKey(rt.Method, rt.Pattern)
		if _, ok := exempt[key]; ok {
			used[key] = true
			continue
		}
		missing = append(missing, key)
	}
	for k := range exempt {
		if !used[k] {
			stale = append(stale, k)
		}
	}
	slices.Sort(missing)
	slices.Sort(stale)
	return missing, stale
}
