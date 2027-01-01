// Package sameorigintest holds the test helper every service uses to prove
// its main handler refuses cross-site writes (middleware.SameOrigin).
package sameorigintest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// crossSite are browser header sets a page on another origin sends: another
// site, and a sibling subdomain of the app (same-site, not same-origin).
var crossSite = []map[string]string{
	{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"},
	{"Origin": "https://grafana.app.example", "Sec-Fetch-Site": "same-site"},
	{"Origin": "https://evil.example"},
	{"Origin": "null", "Sec-Fetch-Site": "cross-site"},
}

// AssertRefusesCrossSite fails t unless h answers every POST, PUT, PATCH and
// DELETE to each path with 403 when the request carries cross-site browser
// headers. The requests go to host app.example and are refused before any
// handler runs, so h may be built with nil dependencies.
func AssertRefusesCrossSite(t testing.TB, h http.Handler, paths ...string) {
	t.Helper()
	for _, p := range paths {
		for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			for _, hdr := range crossSite {
				req := httptest.NewRequestWithContext(t.Context(), m, "http://app.example"+p, strings.NewReader("{}"))
				for k, v := range hdr {
					req.Header.Set(k, v)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden {
					t.Errorf("%s %s with %v: status %d, want 403", m, p, hdr, rec.Code)
				}
			}
		}
	}
}

// AssertAllowsSameOrigin fails t when h answers a same-origin or header-less
// POST to any of the paths with 403, so wiring that refuses every write fails
// the service's tests instead of the app. The handler may still fail the
// request for other reasons (nil dependencies, an empty body): only 403
// counts.
func AssertAllowsSameOrigin(t testing.TB, h http.Handler, paths ...string) {
	t.Helper()
	sameOrigin := []map[string]string{
		{"Origin": "http://app.example", "Sec-Fetch-Site": "same-origin"},
		{"Origin": "https://app.example"},
		{},
	}
	for _, p := range paths {
		for _, hdr := range sameOrigin {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://app.example"+p, strings.NewReader("{}"))
			for k, v := range hdr {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code == http.StatusForbidden {
				t.Errorf("POST %s with %v: status 403, want it past the origin check", p, hdr)
			}
		}
	}
}
