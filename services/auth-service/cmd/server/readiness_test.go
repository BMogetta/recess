package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/auth-service/internal/handler"
	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/auth-service/internal/keys"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/auth-service/internal/openbao/openbaotest"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/tokentest"
	"github.com/recess/shared/testutil"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func probeReady(t *testing.T, h http.Handler) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, health.Path, nil))
	return w.Code, w.Body.String()
}

func TestReadyChecks(t *testing.T) {
	const timeout = 500 * time.Millisecond

	t.Run("ready when postgres and redis answer", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb)...))
		if code != http.StatusOK {
			t.Fatalf("got %d %s, want 200", code, body)
		}
	})

	t.Run("not ready when postgres is down", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{err: errors.New("refused")}, rdb)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["postgres"]`) {
			t.Fatalf("got %d %s, want 503 failing postgres", code, body)
		}
	})

	t.Run("not ready when redis is down", func(t *testing.T) {
		rdb, mr := testutil.NewTestRedis(t)
		mr.Close()
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["redis"]`) {
			t.Fatalf("got %d %s, want 503 failing redis", code, body)
		}
	})

}

// stubStore answers GetPlayer; any other Store method panics (nil embedded
// interface), so the signing routes below prove they touch no family.
type stubStore struct {
	handler.Store
	player handler.Player
}

func (s stubStore) GetPlayer(context.Context, uuid.UUID) (handler.Player, error) {
	return s.player, nil
}

// With the transit signer wired and OpenBao unreachable, auth-service stays
// ready and serves the routes that do not sign, and sign-in and refresh
// answer 503 signing_unavailable without touching a session family.
func TestOpenBaoDownKeepsServiceReady(t *testing.T) {
	t.Setenv("TEST_MODE", "true")
	rdb, _ := testutil.NewTestRedis(t)
	iss := tokentest.New(t)
	derived, err := keys.Derive([]byte(strings.Repeat("k", 64)))
	if err != nil {
		t.Fatal(err)
	}

	bao := openbaotest.New(t)
	client, err := openbao.New(bao.Config())
	if err != nil {
		t.Fatal(err)
	}
	bao.Server.Close() // OpenBao unreachable from here on.
	transit := authjwt.NewTransitSigner(client, openbaotest.Key, iss.Verifier)

	player := handler.Player{ID: uuid.New(), Username: "alice", Role: "player"}
	h := handler.New(stubStore{player: player}, nil, "", "", handler.Keys{
		Signer: transit, Verifier: iss.Verifier, Refresh: derived.Refresh, OAuthState: derived.OAuthState,
	}, true, nil)
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	authMW := sharedmw.Require(iss.Verifier, sharedmw.NewRedisDenylist(rdb))
	r := newRouter("auth-service-test", h, authMW, schemas,
		health.Readiness(500*time.Millisecond, readyChecks(fakeDB{}, rdb)...))

	serve := func(req *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	if code, body := probeReady(t, r); code != http.StatusOK {
		t.Fatalf("/readyz: %d %s, want 200", code, body)
	}

	me := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	me.AddCookie(&http.Cookie{Name: sharedmw.CookieName, Value: iss.Sign(t, tokentest.Claims(player.ID, "player"))})
	if w := serve(me); w.Code != http.StatusOK {
		t.Fatalf("/auth/me: %d %s", w.Code, w.Body.String())
	}
	if w := serve(httptest.NewRequest(http.MethodGet, handler.JWKSPath, nil)); w.Code != http.StatusOK {
		t.Fatalf("JWKS: %d", w.Code)
	}

	refresh := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
	refresh.AddCookie(&http.Cookie{Name: sharedmw.RefreshCookieName, Value: "some-refresh-token"})
	login := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id="+player.ID.String(), nil)
	for name, req := range map[string]*http.Request{"refresh": refresh, "test-login": login} {
		w := serve(req)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"error":"`+handler.ErrCodeSigningUnavailable+`"`) {
			t.Fatalf("%s: %d %s, want 503 %s", name, w.Code, w.Body.String(), handler.ErrCodeSigningUnavailable)
		}
	}
}
