package handler

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/google/uuid"
)

// A session records the visitor's address, not the proxy's: behind the
// tunnel every request reaches auth-service from Traefik, and a client can
// put anything on the left of X-Forwarded-For.
func TestStartFamily_RecordsVisitorAddress(t *testing.T) {
	t.Setenv("TEST_MODE", "true")
	cases := []struct {
		name    string
		trusted []netip.Prefix // nil keeps New's default
		cf      string
		xff     string
		want    string
	}{
		{"Cf-Connecting-Ip behind the tunnel", nil, "203.0.113.4", "203.0.113.4, 172.18.0.5", "203.0.113.4"},
		{"forged X-Forwarded-For entries are ignored", nil, "", "1.1.1.1, 198.51.100.9, 172.18.0.5", "198.51.100.9"},
		{"no proxy headers use the peer", nil, "", "", "10.0.0.5"},
		{"TRUSTED_PROXY_CIDRS narrows the skipped hops", []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}, "", "198.51.100.9, 10.1.2.3, 172.18.0.5", "10.1.2.3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			playerID := uuid.New()
			st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
			h := newHandler(st)
			if tc.trusted != nil {
				h.SetTrustedProxies(tc.trusted)
			}

			req := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id="+playerID.String(), nil)
			req.RemoteAddr = "10.0.0.5:4242"
			if tc.cf != "" {
				req.Header.Set("Cf-Connecting-Ip", tc.cf)
			}
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			w := httptest.NewRecorder()
			h.HandleTestLogin(w, req)

			if w.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", w.Code)
			}
			if len(st.sessionIPs) != 1 || st.sessionIPs[0] != tc.want {
				t.Fatalf("session IPs = %v, want [%s]", st.sessionIPs, tc.want)
			}
		})
	}
}
