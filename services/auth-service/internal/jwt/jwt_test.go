package jwt

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

func newTestSigner(t *testing.T) *Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSigner(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSigner_Sign(t *testing.T) {
	s := newTestSigner(t)
	v, err := middleware.NewTokenVerifier([]ed25519.PublicKey{s.PublicKey()})
	if err != nil {
		t.Fatal(err)
	}
	playerID, sid := uuid.New(), uuid.New()
	token, err := s.Sign(playerID, "alice", "player", sid)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	claims, err := v.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.PlayerID != playerID || claims.Username != "alice" || claims.Role != "player" || claims.SessionID != sid.String() {
		t.Errorf("claims = %+v", claims)
	}
	if claims.ID == "" || claims.ExpiresAt == nil {
		t.Error("jti or exp missing")
	}

	parsed, _, err := gojwt.NewParser().ParseUnverified(token, &middleware.Claims{})
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Header["alg"] != "EdDSA" || parsed.Header["kid"] != s.KID() {
		t.Errorf("header = %v", parsed.Header)
	}
	if s.KID() != middleware.KeyID(s.PublicKey()) {
		t.Error("kid is not the public key thumbprint")
	}
}

func TestSigner_OtherKeyDoesNotVerify(t *testing.T) {
	token, err := newTestSigner(t).Sign(uuid.New(), "alice", "player", uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	v, err := middleware.NewTokenVerifier([]ed25519.PublicKey{newTestSigner(t).PublicKey()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(token); err == nil {
		t.Error("token verified with another key")
	}
}

func TestNewSigner_RefusesBadKey(t *testing.T) {
	if _, err := NewSigner(nil); err == nil {
		t.Error("nil key accepted")
	}
}

func TestSetSessionCookie(t *testing.T) {
	w := httptest.NewRecorder()
	SetSessionCookie(w, "my-jwt-token", false)

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	c := cookies[0]
	if c.Name != middleware.CookieName {
		t.Errorf("Name = %q, want %q", c.Name, middleware.CookieName)
	}
	if c.Value != "my-jwt-token" {
		t.Errorf("Value = %q, want %q", c.Value, "my-jwt-token")
	}
	if !c.HttpOnly {
		t.Error("expected HttpOnly = true")
	}
	if c.Secure {
		t.Error("expected Secure = false in dev mode")
	}
	if c.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", c.SameSite)
	}
	if c.MaxAge <= 0 {
		t.Errorf("MaxAge = %d, want > 0", c.MaxAge)
	}
}

func TestSetSessionCookie_Secure(t *testing.T) {
	w := httptest.NewRecorder()
	SetSessionCookie(w, "token", true)

	c := w.Result().Cookies()[0]
	if !c.Secure {
		t.Error("expected Secure = true in production mode")
	}
}

func TestClearSessionCookie(t *testing.T) {
	w := httptest.NewRecorder()
	ClearSessionCookie(w)

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	c := cookies[0]
	if c.Name != middleware.CookieName {
		t.Errorf("Name = %q, want %q", c.Name, middleware.CookieName)
	}
	if c.MaxAge >= 0 {
		t.Errorf("MaxAge = %d, want < 0 (delete cookie)", c.MaxAge)
	}
}
