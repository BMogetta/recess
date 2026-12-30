// Package tokentest issues access tokens for tests. Every Issuer generates a
// fresh Ed25519 key, so no private key is ever committed.
package tokentest

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// Issuer signs tokens the way auth-service does and verifies them the way
// every service does.
type Issuer struct {
	Key      ed25519.PrivateKey
	KID      string
	Verifier *middleware.TokenVerifier
}

// New returns an Issuer with a freshly generated key.
func New(t testing.TB) *Issuer {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("tokentest: generate key: %v", err)
	}
	v, err := middleware.NewTokenVerifier([]ed25519.PublicKey{pub})
	if err != nil {
		t.Fatalf("tokentest: verifier: %v", err)
	}
	return &Issuer{Key: priv, KID: middleware.KeyID(pub), Verifier: v}
}

// PublicKey returns the issuer's public key.
func (i *Issuer) PublicKey() ed25519.PublicKey {
	return i.Key.Public().(ed25519.PublicKey)
}

// Sign signs c with EdDSA under the issuer's kid.
func (i *Issuer) Sign(t testing.TB, c middleware.Claims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, c)
	tok.Header["kid"] = i.KID
	raw, err := tok.SignedString(i.Key)
	if err != nil {
		t.Fatalf("tokentest: sign: %v", err)
	}
	return raw
}

// Claims returns valid claims for playerID with a fresh sid, expiring after
// the access token TTL.
func Claims(playerID uuid.UUID, role string) middleware.Claims {
	now := time.Now()
	return middleware.Claims{
		PlayerID:  playerID,
		Username:  "tester",
		Role:      role,
		SessionID: uuid.NewString(),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(middleware.JWTTTL)),
		},
	}
}
