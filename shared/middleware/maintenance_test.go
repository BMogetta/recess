package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// stubChecker implements featureflags.Checker so tests control the flag
// state without spinning up an HTTP server.
type stubChecker struct {
	enabled map[string]bool
}

func (s stubChecker) IsEnabled(name string, defaultValue bool) bool {
	v, ok := s.enabled[name]
	if !ok {
		return defaultValue
	}
	return v
}

func mustOK(t *testing.T, method, path string, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func TestMaintenance_Off_AllVerbsPass(t *testing.T) {
	flags := stubChecker{enabled: map[string]bool{"maintenance-mode": false}}
	h := Maintenance(flags)(okHandler())

	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		rec := mustOK(t, method, "/api/things", h)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: want 200 with flag OFF, got %d", method, rec.Code)
		}
	}
}

func TestMaintenance_On_BlocksMutations(t *testing.T) {
	flags := stubChecker{enabled: map[string]bool{"maintenance-mode": true}}
	h := Maintenance(flags)(okHandler())

	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		rec := mustOK(t, method, "/api/things", h)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: want 503 with flag ON, got %d", method, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"error":"maintenance"`) {
			t.Errorf("%s: body missing maintenance marker: %s", method, rec.Body.String())
		}
	}
}

func TestMaintenance_On_AllowsReads(t *testing.T) {
	flags := stubChecker{enabled: map[string]bool{"maintenance-mode": true}}
	h := Maintenance(flags)(okHandler())

	for _, method := range []string{"GET", "HEAD", "OPTIONS"} {
		rec := mustOK(t, method, "/api/things", h)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: reads should pass even in maintenance, got %d", method, rec.Code)
		}
	}
}

func TestMaintenance_On_AllowsHealthEndpoints(t *testing.T) {
	flags := stubChecker{enabled: map[string]bool{"maintenance-mode": true}}
	h := Maintenance(flags)(okHandler())

	for path := range MaintenancePaths {
		rec := mustOK(t, "POST", path, h)
		if rec.Code != http.StatusOK {
			t.Errorf("POST %s should pass allowlist even in maintenance, got %d", path, rec.Code)
		}
	}
}

func TestMaintenance_NilChecker_NeverBlocks(t *testing.T) {
	h := Maintenance(nil)(okHandler())
	rec := mustOK(t, "POST", "/api/things", h)
	if rec.Code != http.StatusOK {
		t.Errorf("nil checker should default to not blocking, got %d", rec.Code)
	}
}

// --- Admin exemption ---------------------------------------------------------

func maintenanceRequest(t *testing.T, method, path string, claims *Claims) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	if claims != nil {
		req.AddCookie(&http.Cookie{Name: CookieName, Value: signToken(t, *claims, testSecret)})
	}
	return req
}

func withRole(role string) *Claims {
	c := validClaims(uuid.New())
	c.Role = role
	return &c
}

func adminRoutes(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/v1/admin/") }

// Admins pass maintenance mode only on admin routes; gameplay and every
// other mutation stay blocked for everyone.
func TestMaintenance_AdminExemption(t *testing.T) {
	dl, _ := newDenylist(t)
	flags := stubChecker{enabled: map[string]bool{"maintenance-mode": true}}
	h := Maintenance(flags, WithAdminExemption(testSecret, dl, adminRoutes))(okHandler())

	cases := []struct {
		name   string
		path   string
		claims *Claims
		want   int
	}{
		{"manager on admin route", "/api/v1/admin/players/x/ban", withRole(RoleManager), http.StatusOK},
		{"owner on admin route", "/api/v1/admin/broadcast", withRole(RoleOwner), http.StatusOK},
		{"player on admin route", "/api/v1/admin/broadcast", withRole(RolePlayer), http.StatusServiceUnavailable},
		{"no cookie on admin route", "/api/v1/admin/broadcast", nil, http.StatusServiceUnavailable},
		{"manager on gameplay route", "/api/v1/rooms", withRole(RoleManager), http.StatusServiceUnavailable},
		{"owner on gameplay route", "/api/v1/sessions/x/move", withRole(RoleOwner), http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, maintenanceRequest(t, http.MethodPost, tc.path, tc.claims))
		if rec.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

// A revoked session, a forged token, a token without sid or an unreadable
// denylist never earns the exemption.
func TestMaintenance_AdminExemptionHonorsVerification(t *testing.T) {
	flags := stubChecker{enabled: map[string]bool{"maintenance-mode": true}}
	dl, _ := newDenylist(t)
	h := Maintenance(flags, WithAdminExemption(testSecret, dl, adminRoutes))(okHandler())

	revoked := withRole(RoleOwner)
	if err := dl.Revoke(context.Background(), revoked.SessionID); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, maintenanceRequest(t, http.MethodPost, "/api/v1/admin/broadcast", revoked))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("revoked session: got %d, want 503", rec.Code)
	}

	noSid := withRole(RoleOwner)
	noSid.SessionID = ""
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, maintenanceRequest(t, http.MethodPost, "/api/v1/admin/broadcast", noSid))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("token without sid: got %d, want 503", rec.Code)
	}

	forged := httptest.NewRequest(http.MethodPost, "/api/v1/admin/broadcast", strings.NewReader("{}"))
	forged.AddCookie(&http.Cookie{Name: CookieName, Value: signToken(t, *withRole(RoleOwner), []byte("other-secret"))})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, forged)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("forged token: got %d, want 503", rec.Code)
	}

	down := Maintenance(flags, WithAdminExemption(testSecret, failingDenylist{}, adminRoutes))(okHandler())
	rec = httptest.NewRecorder()
	down.ServeHTTP(rec, maintenanceRequest(t, http.MethodPost, "/api/v1/admin/broadcast", withRole(RoleOwner)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("denylist down: got %d, want 503", rec.Code)
	}
}
