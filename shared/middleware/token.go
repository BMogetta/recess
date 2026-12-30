package middleware

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/golang-jwt/jwt/v5"
)

// SigningAlg is the only JWS algorithm access tokens use: Ed25519 (EdDSA,
// RFC 8037). auth-service signs with its private key; every other service
// holds only public keys.
const SigningAlg = "EdDSA"

// ErrTokenExpired is returned when the JWT signature is valid but the token
// has passed its expiration time. Callers can check for this to trigger a
// refresh flow instead of a hard logout.
var ErrTokenExpired = errors.New("token expired")

// ErrUnknownKey is returned for an EdDSA token whose kid names no configured
// key: in practice a token signed with a key removed by a rotation. Require
// answers it like an expired token, so the client refreshes (the refresh
// cookie, not the access token, authenticates that) instead of being signed
// out. A forged token gains nothing from it.
var ErrUnknownKey = errors.New("token signed with an unknown key")

var errInvalidToken = errors.New("invalid token")

// KeyID is the kid of an Ed25519 public key: its RFC 7638 JWK thumbprint
// (base64url SHA-256 of the canonical JWK). It is derived from the key, so
// the configuration only lists keys and cannot pair a kid with the wrong one.
func KeyID(pub ed25519.PublicKey) string {
	canonical := `{"crv":"Ed25519","kty":"OKP","x":"` + base64.RawURLEncoding.EncodeToString(pub) + `"}`
	sum := sha256.Sum256([]byte(canonical))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// TokenVerifier checks access tokens against a set of Ed25519 public keys
// selected by the token's kid header. Holding more than one key lets a
// signing key rotate without downtime: tokens signed with the old key keep
// verifying until their public key is removed.
type TokenVerifier struct {
	keys  map[string]ed25519.PublicKey
	order []string
}

// NewTokenVerifier builds a verifier for keys. At least one key is needed.
func NewTokenVerifier(keys []ed25519.PublicKey) (*TokenVerifier, error) {
	if len(keys) == 0 {
		return nil, errors.New("token verifier: no public key")
	}
	v := &TokenVerifier{keys: make(map[string]ed25519.PublicKey, len(keys))}
	for i, k := range keys {
		if len(k) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("token verifier: key %d is not an Ed25519 public key", i+1)
		}
		kid := KeyID(k)
		if _, dup := v.keys[kid]; dup {
			return nil, fmt.Errorf("token verifier: key %d is listed twice", i+1)
		}
		v.keys[kid] = k
		v.order = append(v.order, kid)
	}
	return v, nil
}

// MustTokenVerifier is NewTokenVerifier for service startup: it exits when
// the keys cannot form a verifier. Pass config.MustJWTPublicKeys().
func MustTokenVerifier(keys []ed25519.PublicKey) *TokenVerifier {
	v, err := NewTokenVerifier(keys)
	if err != nil {
		slog.Error("invalid token verification keys", "error", err)
		os.Exit(1)
	}
	return v
}

// HasKey reports whether kid names one of the verifier's keys.
func (v *TokenVerifier) HasKey(kid string) bool {
	_, ok := v.keys[kid]
	return ok
}

// PublicKeys returns the keys in configuration order.
func (v *TokenVerifier) PublicKeys() []ed25519.PublicKey {
	out := make([]ed25519.PublicKey, 0, len(v.order))
	for _, kid := range v.order {
		out = append(out, v.keys[kid])
	}
	return out
}

// keyFunc pins the algorithm to EdDSA before any key is chosen, so an HS256
// token carrying a public key as its HMAC secret, alg "none" or any other
// algorithm is refused. A token without a kid, or with an unknown one, is
// refused too: there is no fallback to trying every key.
func (v *TokenVerifier) keyFunc(t *jwt.Token) (any, error) {
	if _, ok := t.Method.(*jwt.SigningMethodEd25519); !ok || t.Method.Alg() != SigningAlg {
		return nil, errInvalidToken
	}
	kid, ok := t.Header["kid"].(string)
	if !ok || kid == "" {
		return nil, errInvalidToken
	}
	key, ok := v.keys[kid]
	if !ok {
		return nil, ErrUnknownKey
	}
	return key, nil
}

// Verify parses and validates an access token, returning its claims.
// Returns ErrTokenExpired when the token is genuine but expired, and
// ErrUnknownKey when its kid names no configured key.
//
// Only EdDSA is accepted and exp is mandatory: a token without it would
// otherwise never expire. The sid and denylist checks are Require's.
func (v *TokenVerifier) Verify(raw string) (*Claims, error) {
	c := &Claims{}
	tok, err := jwt.ParseWithClaims(raw, c, v.keyFunc,
		jwt.WithValidMethods([]string{SigningAlg}), jwt.WithExpirationRequired())
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		if errors.Is(err, ErrUnknownKey) {
			return nil, ErrUnknownKey
		}
		return nil, errInvalidToken
	}
	if !tok.Valid {
		return nil, errInvalidToken
	}
	return c, nil
}

// VerifyIgnoringExpiry checks the signature and returns the claims even when
// the token has expired (or carries no exp). Only auth-service's logout uses
// it: a player idle past the access TTL must still be able to revoke their
// session. Never use it to authorize a request.
func (v *TokenVerifier) VerifyIgnoringExpiry(raw string) (*Claims, error) {
	c := &Claims{}
	tok, err := jwt.ParseWithClaims(raw, c, v.keyFunc,
		jwt.WithValidMethods([]string{SigningAlg}), jwt.WithoutClaimsValidation())
	if err != nil || !tok.Valid {
		return nil, errInvalidToken
	}
	return c, nil
}

// JWK is one public key of a JSON Web Key Set (RFC 7517, OKP keys per
// RFC 8037).
type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
}

// JWKSet is a JSON Web Key Set document.
type JWKSet struct {
	Keys []JWK `json:"keys"`
}

// JWKS returns the verifier's public keys as a JWK Set, for tooling.
func (v *TokenVerifier) JWKS() JWKSet {
	set := JWKSet{Keys: make([]JWK, 0, len(v.order))}
	for _, kid := range v.order {
		set.Keys = append(set.Keys, JWK{
			Kty: "OKP",
			Crv: "Ed25519",
			X:   base64.RawURLEncoding.EncodeToString(v.keys[kid]),
			Kid: kid,
			Alg: SigningAlg,
			Use: "sig",
		})
	}
	return set
}
