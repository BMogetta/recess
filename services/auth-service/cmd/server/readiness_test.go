package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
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
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb, nil)...))
		if code != http.StatusOK {
			t.Fatalf("got %d %s, want 200", code, body)
		}
	})

	t.Run("not ready when postgres is down", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{err: errors.New("refused")}, rdb, nil)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["postgres"]`) {
			t.Fatalf("got %d %s, want 503 failing postgres", code, body)
		}
	})

	t.Run("not ready when redis is down", func(t *testing.T) {
		rdb, mr := testutil.NewTestRedis(t)
		mr.Close()
		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb, nil)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["redis"]`) {
			t.Fatalf("got %d %s, want 503 failing redis", code, body)
		}
	})

	t.Run("openbao is probed only with the transit signer", func(t *testing.T) {
		rdb, _ := testutil.NewTestRedis(t)
		if n := len(readyChecks(fakeDB{}, rdb, nil)); n != 2 {
			t.Fatalf("local signer: %d checks, want 2", n)
		}
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		verifier, err := sharedmw.NewTokenVerifier([]ed25519.PublicKey{pub})
		if err != nil {
			t.Fatal(err)
		}
		api := &fakeTransit{key: openbao.TransitKey{
			Type: "ed25519", LatestVersion: 1, SupportsSigning: true,
			PublicKeys: map[int]ed25519.PublicKey{1: pub},
		}}
		signer := authjwt.NewTransitSigner(api, "recess-jwt", verifier)

		code, body := probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb, signer)...))
		if code != http.StatusOK {
			t.Fatalf("got %d %s, want 200", code, body)
		}
		api.err = errors.New("connection refused")
		code, body = probeReady(t, health.Readiness(timeout, readyChecks(fakeDB{}, rdb, signer)...))
		if code != http.StatusServiceUnavailable || !strings.Contains(body, `"failing":["openbao"]`) {
			t.Fatalf("got %d %s, want 503 failing openbao", code, body)
		}
	})
}

// fakeTransit answers ReadTransitKey with key, or err.
type fakeTransit struct {
	key openbao.TransitKey
	err error
}

func (f *fakeTransit) ReadTransitKey(context.Context, string) (openbao.TransitKey, error) {
	return f.key, f.err
}

func (f *fakeTransit) SignTransit(context.Context, string, int, []byte) ([]byte, error) {
	return nil, errors.New("not used")
}
