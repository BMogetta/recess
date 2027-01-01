package ratelimit_test

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/platform/ratelimit"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/tokentest"
)

// countingRunner is a sliding window stand-in: it admits limit requests
// per key and records every key it was asked about.
type countingRunner struct {
	limit int
	used  map[string]int
}

func (c *countingRunner) Run(_ context.Context, a ratelimit.ScriptArgs) ([]int64, error) {
	if c.used[a.Key] >= c.limit {
		return []int64{0, 0}, nil
	}
	c.used[a.Key]++
	return []int64{1, int64(c.limit - c.used[a.Key])}, nil
}

func TestClientIP(t *testing.T) {
	trusted, err := ratelimit.ParseTrustedProxies(ratelimit.DefaultTrustedProxies)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		cf   string
		xff  []string
		want string
	}{
		{"no header uses the peer", "", nil, "10.0.0.5"},
		{"Cf-Connecting-Ip wins", "203.0.113.4", []string{"198.51.100.9"}, "203.0.113.4"},
		{"an invalid Cf-Connecting-Ip is ignored", "nope", []string{"198.51.100.9"}, "198.51.100.9"},
		{"the entry Traefik appended", "", []string{"198.51.100.9"}, "198.51.100.9"},
		{"forged entries left of the client are ignored", "", []string{"1.1.1.1, 198.51.100.9"}, "198.51.100.9"},
		{"trusted proxies on the right are skipped", "", []string{"1.1.1.1, 198.51.100.9, 172.18.0.3, 10.1.2.3"}, "198.51.100.9"},
		{"entries split across header lines", "", []string{"1.1.1.1", "198.51.100.9"}, "198.51.100.9"},
		{"all entries trusted use the rightmost", "", []string{"192.168.1.20, 172.18.0.1"}, "172.18.0.1"},
		{"an entry that is not an address is skipped", "", []string{"unknown"}, "10.0.0.5"},
		{"IPv6 entries", "", []string{"2001:db8::1"}, "2001:db8::1"},
		{"IPv4-mapped IPv6 entries", "", []string{"::ffff:198.51.100.9"}, "198.51.100.9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "10.0.0.5:4242"
			if tc.cf != "" {
				req.Header.Set("Cf-Connecting-Ip", tc.cf)
			}
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			if got := ratelimit.ClientIP(req, trusted); got != tc.want {
				t.Fatalf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientIP_PeerWithoutPort(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.5"
	if got := ratelimit.ClientIP(req, nil); got != "10.0.0.5" {
		t.Fatalf("ClientIP = %q", got)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	got, err := ratelimit.ParseTrustedProxies(" 10.0.0.0/8, ,fc00::/7")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := ratelimit.ParseTrustedProxies("10.0.0.0"); err == nil {
		t.Fatal("a prefix without a length must fail")
	}
}

// Players behind the same proxy address have separate budgets: one player
// spending theirs does not refuse the other. Requests without a valid
// session share the client address's budget.
func TestByCaller_SeparateBudgetsBehindOneProxy(t *testing.T) {
	issuer := tokentest.New(t)
	verifier, err := sharedmw.NewTokenVerifier([]ed25519.PublicKey{issuer.PublicKey()})
	if err != nil {
		t.Fatal(err)
	}
	runner := &countingRunner{limit: 2, used: map[string]int{}}
	l := ratelimit.NewWithDeps(runner, fakeClock{t: time.Unix(1000, 0)}, 2, time.Minute, ratelimit.ByCaller(verifier, nil))
	h := l.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	serve := func(token string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/x/move", nil)
		req.RemoteAddr = "10.0.0.2:5555" // Traefik
		req.Header.Set("X-Forwarded-For", "198.51.100.9")
		if token != "" {
			req.AddCookie(&http.Cookie{Name: sharedmw.CookieName, Value: token})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	alice, bob := uuid.New(), uuid.New()
	aliceTok := issuer.Sign(t, tokentest.Claims(alice, sharedmw.RolePlayer))
	bobTok := issuer.Sign(t, tokentest.Claims(bob, sharedmw.RolePlayer))

	for range 2 {
		if code := serve(aliceTok); code != http.StatusOK {
			t.Fatalf("alice within budget: got %d", code)
		}
	}
	if code := serve(aliceTok); code != http.StatusTooManyRequests {
		t.Fatalf("alice over budget: got %d, want 429", code)
	}
	if code := serve(bobTok); code != http.StatusOK {
		t.Fatalf("bob behind the same proxy: got %d, want 200", code)
	}
	if runner.used[ratelimit.CallerKeyspace+":"+alice.String()] != 2 || runner.used[ratelimit.CallerKeyspace+":"+bob.String()] != 1 {
		t.Fatalf("per-player buckets = %v", runner.used)
	}

	// No token, or one that does not verify, spends the client address.
	serve("")
	serve("not-a-token")
	if n := runner.used[ratelimit.IPKeyspace+":198.51.100.9"]; n != 2 {
		t.Fatalf("client address bucket = %d, want 2 (buckets %v)", n, runner.used)
	}
}

func TestByCaller_NilVerifierUsesClientAddress(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "198.51.100.9")
	req.AddCookie(&http.Cookie{Name: sharedmw.CookieName, Value: "anything"})
	ks, id := ratelimit.ByCaller(nil, nil)(req)
	if ks != ratelimit.IPKeyspace || id != "198.51.100.9" {
		t.Fatalf("key = %s:%s", ks, id)
	}
}
