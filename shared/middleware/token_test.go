package middleware

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func pubOf(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

// RFC 8037 appendix A.3: the thumbprint of the appendix A.2 public key.
func TestKeyID_RFC8037Vector(t *testing.T) {
	x, err := base64.RawURLEncoding.DecodeString("11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := KeyID(ed25519.PublicKey(x)), "kPrK_qmxVWaYVA9wwBF6Iuo3vVzz7TxHCTwXBygrS4k"; got != want {
		t.Fatalf("KeyID = %s, want %s", got, want)
	}
}

func TestNewTokenVerifier_RefusesEmptyAndDuplicates(t *testing.T) {
	if _, err := NewTokenVerifier(nil); err == nil {
		t.Error("empty key set accepted")
	}
	pub := pubOf(testKey)
	if _, err := NewTokenVerifier([]ed25519.PublicKey{pub, pub}); err == nil {
		t.Error("duplicate key accepted")
	}
	if _, err := NewTokenVerifier([]ed25519.PublicKey{pub[:16]}); err == nil {
		t.Error("short key accepted")
	}
}

func TestVerify_Valid(t *testing.T) {
	pid := uuid.New()
	c, err := testVerifier.Verify(signToken(t, validClaims(pid), testKey))
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if c.PlayerID != pid || c.Username != "testuser" || c.Role != RolePlayer {
		t.Errorf("claims = %+v", c)
	}
}

func TestVerify_Expired(t *testing.T) {
	claims := validClaims(uuid.New())
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	if _, err := testVerifier.Verify(signToken(t, claims, testKey)); !errors.Is(err, ErrTokenExpired) {
		t.Errorf("expected ErrTokenExpired, got %v", err)
	}
}

// Without WithExpirationRequired, golang-jwt accepts a token that has no exp
// at all, and it never expires.
func TestVerify_MissingExpRejected(t *testing.T) {
	c := validClaims(uuid.New())
	c.ExpiresAt = nil
	if _, err := testVerifier.Verify(signToken(t, c, testKey)); err == nil {
		t.Fatal("token without exp was accepted")
	}
}

func TestVerify_Malformed(t *testing.T) {
	for _, raw := range []string{"", "garbage", "not.a.jwt"} {
		if _, err := testVerifier.Verify(raw); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
}

// A token signed by a key the verifier does not hold is refused, even when
// it claims the kid of a key it does hold.
func TestVerify_ForeignKeyRejected(t *testing.T) {
	other := mustGenerateKey()
	raw := signToken(t, validClaims(uuid.New()), other)
	if _, err := testVerifier.Verify(raw); err == nil || errors.Is(err, ErrTokenExpired) {
		t.Fatalf("foreign key token: err = %v", err)
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, validClaims(uuid.New()))
	tok.Header["kid"] = KeyID(pubOf(testKey))
	spoofed, err := tok.SignedString(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testVerifier.Verify(spoofed); err == nil {
		t.Fatal("token signed by another key under a known kid was accepted")
	}
}

func TestVerify_KidRequiredAndKnown(t *testing.T) {
	for name, kid := range map[string]any{
		"no kid":      nil,
		"empty kid":   "",
		"unknown kid": KeyID(pubOf(mustGenerateKey())),
		"numeric kid": 7,
	} {
		tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, validClaims(uuid.New()))
		if kid != nil {
			tok.Header["kid"] = kid
		}
		raw, err := tok.SignedString(testKey)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := testVerifier.Verify(raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := testVerifier.VerifyIgnoringExpiry(raw); err == nil {
			t.Errorf("%s: accepted ignoring expiry", name)
		}
	}
}

// Algorithm confusion: an HS256 token whose HMAC secret is the public key
// (raw or as SPKI text), alg "none", and the other asymmetric algorithms
// must all be refused.
func TestVerify_OnlyEdDSA(t *testing.T) {
	pub := pubOf(testKey)
	kid := KeyID(pub)
	claims := validClaims(uuid.New())

	sign := func(m jwt.SigningMethod, key any) string {
		t.Helper()
		tok := jwt.NewWithClaims(m, claims)
		tok.Header["kid"] = kid
		raw, err := tok.SignedString(key)
		if err != nil {
			t.Fatalf("%s: %v", m.Alg(), err)
		}
		return raw
	}

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]string{
		"HS256 keyed by public key": sign(jwt.SigningMethodHS256, []byte(pub)),
		"HS256 keyed by kid":        sign(jwt.SigningMethodHS256, []byte(kid)),
		"HS512 keyed by public key": sign(jwt.SigningMethodHS512, []byte(pub)),
		"none":                      sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType),
		"RS256":                     sign(jwt.SigningMethodRS256, rsaKey),
		"ES256":                     sign(jwt.SigningMethodES256, ecKey),
	}
	for name, raw := range cases {
		if _, err := testVerifier.Verify(raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := testVerifier.VerifyIgnoringExpiry(raw); err == nil {
			t.Errorf("%s: accepted ignoring expiry", name)
		}
	}

	// A header rewritten to alg "none" with the signature stripped.
	good := signToken(t, claims, testKey)
	parts := strings.Split(good, ".")
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","kid":"` + kid + `","typ":"JWT"}`))
	if _, err := testVerifier.Verify(hdr + "." + parts[1] + "."); err == nil {
		t.Error("stripped alg none token accepted")
	}
}

// Two keys verify side by side, which is what a rotation relies on.
func TestVerify_Rotation(t *testing.T) {
	oldKey, newKey := mustGenerateKey(), mustGenerateKey()
	both := mustVerifier(pubOf(oldKey), pubOf(newKey))
	for name, k := range map[string]ed25519.PrivateKey{"old": oldKey, "new": newKey} {
		if _, err := both.Verify(signToken(t, validClaims(uuid.New()), k)); err != nil {
			t.Errorf("%s key: %v", name, err)
		}
	}
	onlyNew := mustVerifier(pubOf(newKey))
	if _, err := onlyNew.Verify(signToken(t, validClaims(uuid.New()), oldKey)); err == nil {
		t.Error("token of a removed key accepted")
	}
}

func TestVerifyIgnoringExpiry(t *testing.T) {
	claims := validClaims(uuid.New())
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	c, err := testVerifier.VerifyIgnoringExpiry(signToken(t, claims, testKey))
	if err != nil {
		t.Fatalf("expired genuine token: %v", err)
	}
	if c.SessionID != claims.SessionID {
		t.Errorf("sid = %q, want %q", c.SessionID, claims.SessionID)
	}
	if _, err := testVerifier.VerifyIgnoringExpiry(signToken(t, claims, mustGenerateKey())); err == nil {
		t.Error("foreign key accepted ignoring expiry")
	}
}

func TestJWKS(t *testing.T) {
	a, b := pubOf(mustGenerateKey()), pubOf(mustGenerateKey())
	set := mustVerifier(a, b).JWKS()
	raw, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Keys []map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Keys) != 2 {
		t.Fatalf("keys = %d, want 2", len(doc.Keys))
	}
	for i, pub := range []ed25519.PublicKey{a, b} {
		k := doc.Keys[i]
		if k["kty"] != "OKP" || k["crv"] != "Ed25519" || k["alg"] != "EdDSA" || k["use"] != "sig" {
			t.Errorf("key %d: %v", i, k)
		}
		if k["kid"] != KeyID(pub) || k["x"] != base64.RawURLEncoding.EncodeToString(pub) {
			t.Errorf("key %d: kid or x mismatch", i)
		}
		if _, ok := k["d"]; ok {
			t.Errorf("key %d carries a private part", i)
		}
	}
}

func TestRequire_PanicsWithoutVerifier(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Require(nil, ...) did not panic")
		}
	}()
	Require(nil, nil)
}

// Require refuses an HS256 token keyed by the public key end to end.
func TestRequire_RefusesHS256(t *testing.T) {
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, validClaims(uuid.New()))
	tok.Header["kid"] = KeyID(pubOf(testKey))
	raw, err := tok.SignedString([]byte(pubOf(testKey)))
	if err != nil {
		t.Fatal(err)
	}
	h := Require(testVerifier, nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("handler reached with an HS256 token")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: raw})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

// A token of a key retired by a rotation gets token_expired, so the frontend
// refreshes instead of signing the player out. A forged token (known kid,
// wrong signature) stays a plain 401.
func TestRequire_RetiredKeyAnswersTokenExpired(t *testing.T) {
	retired := mustGenerateKey()
	if _, err := testVerifier.Verify(signToken(t, validClaims(uuid.New()), retired)); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("Verify err = %v, want ErrUnknownKey", err)
	}
	h := Require(testVerifier, nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("handler reached")
	}))
	serve := func(raw string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: CookieName, Value: raw})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := serve(signToken(t, validClaims(uuid.New()), retired))
	var body map[string]string
	_ = json.NewDecoder(rec.Body).Decode(&body)
	if rec.Code != http.StatusUnauthorized || body["error"] != "token_expired" {
		t.Errorf("retired key: %d %v, want 401 token_expired", rec.Code, body)
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, validClaims(uuid.New()))
	tok.Header["kid"] = KeyID(pubOf(testKey))
	forged, err := tok.SignedString(retired)
	if err != nil {
		t.Fatal(err)
	}
	rec = serve(forged)
	if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "token_expired") {
		t.Errorf("forged signature: %d %q, want bare 401", rec.Code, rec.Body.String())
	}
}
