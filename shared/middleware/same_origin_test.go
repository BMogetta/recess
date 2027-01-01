package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/shared/config"
	"github.com/recess/shared/middleware/sameorigintest"
)

func TestSameOrigin(t *testing.T) {
	allowed := config.ParseOrigins("https://play.example")
	cases := []struct {
		name   string
		method string
		host   string
		hdr    map[string]string
		ok     bool
	}{
		{"GET cross-site", http.MethodGet, "app.example", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, true},
		{"HEAD cross-site", http.MethodHead, "app.example", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		{"OPTIONS cross-site", http.MethodOptions, "app.example", map[string]string{"Origin": "https://evil.example"}, true},
		{"no headers", http.MethodPost, "app.example", nil, true},
		{"fetch same-origin", http.MethodPost, "app.example", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://app.example"}, true},
		{"fetch none", http.MethodPost, "app.example", map[string]string{"Sec-Fetch-Site": "none"}, true},
		{"origin same host https", http.MethodPost, "app.example", map[string]string{"Origin": "https://app.example"}, true},
		{"origin same host http LAN", http.MethodDelete, "192.168.1.20", map[string]string{"Origin": "http://192.168.1.20"}, true},
		{"origin host case", http.MethodPut, "App.Example", map[string]string{"Origin": "https://app.example"}, true},
		{"origin allowed list", http.MethodPost, "api.example", map[string]string{"Origin": "https://play.example", "Sec-Fetch-Site": "cross-site"}, true},
		{"sibling subdomain", http.MethodPost, "app.example", map[string]string{"Origin": "https://grafana.app.example", "Sec-Fetch-Site": "same-site"}, false},
		{"other site", http.MethodPatch, "app.example", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, false},
		{"other site no fetch metadata", http.MethodPost, "app.example", map[string]string{"Origin": "https://evil.example"}, false},
		{"other port", http.MethodPost, "app.example", map[string]string{"Origin": "https://app.example:8443"}, false},
		{"null origin", http.MethodPost, "app.example", map[string]string{"Origin": "null"}, false},
		{"malformed origin", http.MethodPost, "app.example", map[string]string{"Origin": "::"}, false},
		{"fetch cross-site no origin", http.MethodPost, "app.example", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"fetch same-site no origin", http.MethodPost, "app.example", map[string]string{"Sec-Fetch-Site": "same-site"}, false},
	}
	h := SameOrigin(allowed)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), c.method, "/api/v1/x", nil)
			req.Host = c.host
			for k, v := range c.hdr {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if c.ok {
				if rec.Code != http.StatusNoContent {
					t.Fatalf("status %d, want the request to pass", rec.Code)
				}
				return
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status %d, want 403", rec.Code)
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body["error"] != "forbidden" {
				t.Fatalf("body = %v (%v), want {\"error\":\"forbidden\"}", body, err)
			}
		})
	}
}

func TestSameOriginHelper(t *testing.T) {
	h := SameOrigin(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	sameorigintest.AssertRefusesCrossSite(t, h, "/api/v1/anything")
	sameorigintest.AssertAllowsSameOrigin(t, h, "/api/v1/anything")
}
