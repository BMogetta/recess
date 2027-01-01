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
