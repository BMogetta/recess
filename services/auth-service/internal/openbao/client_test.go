package openbao_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/auth-service/internal/openbao/openbaotest"
	"github.com/recess/shared/config"
)

func newClient(t *testing.T, cfg config.OpenBaoTransitConfig) *openbao.Client {
	t.Helper()
	c, err := openbao.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestReadAndSign(t *testing.T) {
	fake := openbaotest.New(t)
	fake.Rotate(t)
	c := newClient(t, fake.Config())

	key, err := c.ReadTransitKey(context.Background(), openbaotest.Key)
	if err != nil {
		t.Fatal(err)
	}
	if key.Type != "ed25519" || key.LatestVersion != 2 || !key.SupportsSigning || len(key.PublicKeys) != 2 {
		t.Fatalf("key = %+v", key)
	}
	if got := key.Versions(); len(got) != 2 || got[0] != 2 || got[1] != 1 {
		t.Fatalf("versions = %v, want newest first", got)
	}
	if !key.PublicKeys[1].Equal(fake.PublicKey(1)) {
		t.Fatal("version 1 public key differs")
	}

	sig, err := c.SignTransit(context.Background(), openbaotest.Key, 1, []byte("header.payload"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != 64 {
		t.Fatalf("signature is %d bytes", len(sig))
	}
}

// A token the platform rewrites in the mounted file is used on the next
// request, without a new client.
func TestTokenFileIsReadPerRequest(t *testing.T) {
	fake := openbaotest.New(t)
	c := newClient(t, fake.Config())
	if _, err := c.ReadTransitKey(context.Background(), openbaotest.Key); err != nil {
		t.Fatal(err)
	}
	fake.SetToken(t, "second-token", true)
	if _, err := c.ReadTransitKey(context.Background(), openbaotest.Key); err != nil {
		t.Fatalf("after rotation: %v", err)
	}
}

func TestTokenFileErrorsNameTheFileOnly(t *testing.T) {
	fake := openbaotest.New(t)
	dir := t.TempDir()
	for name, content := range map[string]string{
		"empty":     "  \n",
		"two lines": "secret-one\nsecret-two\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-"))
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := fake.Config()
			cfg.TokenFile = path
			_, err := newClient(t, cfg).ReadTransitKey(context.Background(), openbaotest.Key)
			if err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "secret-") {
				t.Fatalf("err = %v", err)
			}
		})
	}
	cfg := fake.Config()
	cfg.TokenFile = filepath.Join(dir, "missing")
	if _, err := newClient(t, cfg).ReadTransitKey(context.Background(), openbaotest.Key); err == nil {
		t.Fatal("missing token file accepted")
	}
}

// The token travels in X-Vault-Token, which Go would forward on a redirect
// to another host; the client never follows one.
func TestRedirectIsNotFollowed(t *testing.T) {
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Token") != "" {
			leaked.Store(true)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"type": "ed25519"}})
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.RedirectHandler(target.URL+"/v1/transit/keys/recess-jwt", http.StatusTemporaryRedirect))
	defer redirector.Close()

	cfg := openbaotest.New(t).Config()
	cfg.Addr = redirector.URL
	_, err := newClient(t, cfg).ReadTransitKey(context.Background(), openbaotest.Key)
	var se *openbao.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusTemporaryRedirect {
		t.Fatalf("err = %v, want a 307 status error", err)
	}
	if leaked.Load() {
		t.Fatal("token sent to the redirect target")
	}
}

func TestErrorsKeepOnlyOpenBaoMessages(t *testing.T) {
	long := strings.Repeat("x", 500)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []string{long}, "echo": "header.payload"})
	}))
	defer srv.Close()
	cfg := openbaotest.New(t).Config()
	cfg.Addr = srv.URL
	_, err := newClient(t, cfg).SignTransit(context.Background(), openbaotest.Key, 1, []byte("header.payload"))
	if err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "header.payload") || len(err.Error()) > 300 {
		t.Fatalf("error carries the body or is not capped: %d bytes", len(err.Error()))
	}
}

func TestSignRefusesWrongVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"signature": "vault:v2:AAAA"}})
	}))
	defer srv.Close()
	cfg := openbaotest.New(t).Config()
	cfg.Addr = srv.URL
	if _, err := newClient(t, cfg).SignTransit(context.Background(), openbaotest.Key, 1, []byte("x")); err == nil {
		t.Fatal("signature of another version accepted")
	}
}

func TestCABundle(t *testing.T) {
	fake := openbaotest.New(t)
	tlsSrv := httptest.NewTLSServer(fake.Server.Config.Handler)
	defer tlsSrv.Close()
	dir := t.TempDir()
	cfg := fake.Config()
	cfg.Addr = tlsSrv.URL

	// Without the bundle the test server's certificate is not trusted.
	if _, err := newClient(t, cfg).ReadTransitKey(context.Background(), openbaotest.Key); err == nil {
		t.Fatal("untrusted certificate accepted")
	}

	bundle := filepath.Join(dir, "ca.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tlsSrv.Certificate().Raw})
	if err := os.WriteFile(bundle, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.CACertFile = bundle
	if _, err := newClient(t, cfg).ReadTransitKey(context.Background(), openbaotest.Key); err != nil {
		t.Fatalf("with the CA bundle: %v", err)
	}

	notPEM := filepath.Join(dir, "bad.pem")
	if err := os.WriteFile(notPEM, []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.CACertFile = notPEM
	if _, err := openbao.New(cfg); err == nil {
		t.Fatal("bundle without certificates accepted")
	}
	cfg.CACertFile = filepath.Join(dir, "missing.pem")
	if _, err := openbao.New(cfg); err == nil {
		t.Fatal("missing bundle accepted")
	}
}
