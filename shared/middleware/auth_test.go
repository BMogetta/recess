package middleware

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// testKey signs the tokens the shared tests verify. It is generated per test
// binary run: no private key is committed.
var testKey = mustGenerateKey()

var testVerifier = mustVerifier(testKey.Public().(ed25519.PublicKey))

func mustGenerateKey() ed25519.PrivateKey {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return priv
}

func mustVerifier(keys ...ed25519.PublicKey) *TokenVerifier {
	v, err := NewTokenVerifier(keys)
	if err != nil {
		panic(err)
	}
	return v
}

// signToken signs claims the way auth-service does: EdDSA with the key's kid.
func signToken(t *testing.T, claims Claims, key ed25519.PrivateKey) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	tok.Header["kid"] = KeyID(key.Public().(ed25519.PublicKey))
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("signToken: %v", err)
	}
	return raw
}

func validClaims(playerID uuid.UUID) Claims {
	return Claims{
		PlayerID:  playerID,
		Username:  "testuser",
		Role:      RolePlayer,
		SessionID: uuid.NewString(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(JWTTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
}

// --- Require middleware tests ------------------------------------------------

func TestRequire_ValidCookie(t *testing.T) {
	pid := uuid.New()
	raw := signToken(t, validClaims(pid), testKey)

	var gotPID uuid.UUID
	var gotUsername, gotRole string
	handler := Require(testVerifier, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPID, _ = PlayerIDFromContext(r.Context())
		gotUsername, _ = UsernameFromContext(r.Context())
		gotRole, _ = RoleFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: raw})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if gotPID != pid {
		t.Errorf("expected player ID %s, got %s", pid, gotPID)
	}
	if gotUsername != "testuser" {
		t.Errorf("expected username testuser, got %s", gotUsername)
	}
	if gotRole != RolePlayer {
		t.Errorf("expected role player, got %s", gotRole)
	}
}

func TestRequire_MissingCookie(t *testing.T) {
	handler := Require(testVerifier, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called without cookie")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestRequire_ExpiredToken_ReturnsJSON(t *testing.T) {
	claims := validClaims(uuid.New())
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-1 * time.Hour))
	raw := signToken(t, claims, testKey)

	handler := Require(testVerifier, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called with expired token")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: raw})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
	// Expired token returns JSON body with "token_expired" for frontend refresh flow.
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if body["error"] != "token_expired" {
		t.Errorf("expected error=token_expired, got %s", body["error"])
	}
}

func TestRequire_InvalidToken(t *testing.T) {
	handler := Require(testVerifier, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called with invalid token")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "garbage"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

// --- RequireRole middleware tests --------------------------------------------

func TestRequireRole_Sufficient(t *testing.T) {
	cases := []struct {
		name    string
		role    string
		minimum string
	}{
		{"player >= player", RolePlayer, RolePlayer},
		{"manager >= player", RoleManager, RolePlayer},
		{"manager >= manager", RoleManager, RoleManager},
		{"owner >= player", RoleOwner, RolePlayer},
		{"owner >= manager", RoleOwner, RoleManager},
		{"owner >= owner", RoleOwner, RoleOwner},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
			handler := RequireRole(tc.minimum)(inner)

			ctx := ContextWithPlayer(context.Background(), uuid.New(), "u", tc.role)
			req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", rec.Code)
			}
		})
	}
}

func TestRequireRole_Insufficient(t *testing.T) {
	cases := []struct {
		name    string
		role    string
		minimum string
	}{
		{"player < manager", RolePlayer, RoleManager},
		{"player < owner", RolePlayer, RoleOwner},
		{"manager < owner", RoleManager, RoleOwner},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("handler should not be called with insufficient role")
			})
			handler := RequireRole(tc.minimum)(inner)

			ctx := ContextWithPlayer(context.Background(), uuid.New(), "u", tc.role)
			req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Errorf("expected 403, got %d", rec.Code)
			}
		})
	}
}

func TestRequireRole_MissingRole(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called without role in context")
	})
	handler := RequireRole(RolePlayer)(inner)

	// Empty context — no role set.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

// --- Context helper tests ----------------------------------------------------

func TestContextHelpers_RoundTrip(t *testing.T) {
	pid := uuid.New()
	ctx := ContextWithPlayer(context.Background(), pid, "alice", RoleOwner)

	gotPID, ok := PlayerIDFromContext(ctx)
	if !ok || gotPID != pid {
		t.Errorf("PlayerIDFromContext: expected %s, got %s (ok=%v)", pid, gotPID, ok)
	}
	gotUser, ok := UsernameFromContext(ctx)
	if !ok || gotUser != "alice" {
		t.Errorf("UsernameFromContext: expected alice, got %s (ok=%v)", gotUser, ok)
	}
	gotRole, ok := RoleFromContext(ctx)
	if !ok || gotRole != RoleOwner {
		t.Errorf("RoleFromContext: expected owner, got %s (ok=%v)", gotRole, ok)
	}
}

func TestContextHelpers_EmptyContext(t *testing.T) {
	ctx := context.Background()
	if _, ok := PlayerIDFromContext(ctx); ok {
		t.Error("expected ok=false for empty context")
	}
	if _, ok := UsernameFromContext(ctx); ok {
		t.Error("expected ok=false for empty context")
	}
	if _, ok := RoleFromContext(ctx); ok {
		t.Error("expected ok=false for empty context")
	}
}
