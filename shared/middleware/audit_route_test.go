package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func captureAuditLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// A successful admin action that never marks its record is logged; one that
// marks it, or that fails, is not.
func TestAudited_LogsUnrecordedSuccess(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		wantLog bool
	}{
		{"recorded", func(w http.ResponseWriter, r *http.Request) {
			MarkAuditRecorded(r.Context())
			w.WriteHeader(http.StatusNoContent)
		}, false},
		{"not recorded", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}, true},
		{"implicit 200 not recorded", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}, true},
		{"failed", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := captureAuditLog(t)
			h := Audited("ban_issued")(tc.handler)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/x", nil))
			logged := strings.Contains(buf.String(), "without an audit record")
			if logged != tc.wantLog {
				t.Fatalf("logged = %v, want %v (log: %s)", logged, tc.wantLog, buf.String())
			}
		})
	}
}

func TestMarkAuditRecorded_OutsideAuditedRoute(t *testing.T) {
	MarkAuditRecorded(httptest.NewRequest(http.MethodGet, "/", nil).Context()) // must not panic
}

func TestRoutesWithoutAudit(t *testing.T) {
	noop := func(next http.Handler) http.Handler { return next }
	routes := []Route{
		{Method: http.MethodPost, Pattern: "/api/v1/admin/ban", Middlewares: []func(http.Handler) http.Handler{noop, Audited("ban_issued")}},
		{Method: http.MethodDelete, Pattern: "/api/v1/admin/unaudited"},
		{Method: http.MethodPut, Pattern: "/api/v1/admin/exempt"},
		{Method: http.MethodGet, Pattern: "/api/v1/admin/list"},
		{Method: http.MethodPost, Pattern: "/api/v1/rooms"},
		{Method: http.MethodDelete, Pattern: "/api/v1/sessions/{id}", Middlewares: []func(http.Handler) http.Handler{noop}},
	}
	// The force-close route counts as admin through its chain, not its path.
	isAdmin := func(rt Route) bool {
		return IsAdminPath(rt.Pattern) || rt.Pattern == "/api/v1/sessions/{id}"
	}
	exempt := map[string]string{
		"PUT /api/v1/admin/exempt": "read-only despite the verb",
		"POST /api/v1/admin/gone":  "route was removed",
	}
	missing, stale := RoutesWithoutAudit(routes, isAdmin, exempt)
	if want := []string{"DELETE /api/v1/admin/unaudited", "DELETE /api/v1/sessions/{id}"}; !slices.Equal(missing, want) {
		t.Errorf("missing = %v, want %v", missing, want)
	}
	if want := []string{"POST /api/v1/admin/gone"}; !slices.Equal(stale, want) {
		t.Errorf("stale = %v, want %v", stale, want)
	}
}
