package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// Environment variables that carry token key material. Error messages and
// logs name the variable and the entry position, never the value.
const (
	// EnvJWTPublicKeys holds the Ed25519 public keys that verify access
	// tokens (every service). One or more keys, so a signing key can be
	// rotated without downtime; tokens pick theirs by kid.
	EnvJWTPublicKeys = "JWT_PUBLIC_KEYS"
	// EnvJWTSigningKey holds the Ed25519 private key that signs access
	// tokens (auth-service only).
	EnvJWTSigningKey = "JWT_SIGNING_KEY"
	// EnvAuthKeySeed holds the secret auth-service derives its refresh token
	// and OAuth state keys from (auth-service only).
	EnvAuthKeySeed = "AUTH_KEY_SEED"
)

// pemSeparators may appear between and around PEM blocks.
const pemSeparators = " \t\r\n,"

// MinAuthKeySeedLen is the shortest AUTH_KEY_SEED accepted, in bytes.
// `openssl rand -hex 32` gives 64.
const MinAuthKeySeedLen = 32

// ParseEd25519PublicKeys parses one or more Ed25519 public keys. s is
// either PEM ("PUBLIC KEY" blocks, as `openssl pkey -pubout` writes them) or
// a list of base64 DER SubjectPublicKeyInfo values separated by commas or
// whitespace. Duplicates and keys of another type are refused.
func ParseEd25519PublicKeys(s string) ([]ed25519.PublicKey, error) {
	var ders [][]byte
	if strings.Contains(s, "-----BEGIN") {
		// Blocks may be separated by newlines or commas; any other text
		// around them is refused rather than skipped.
		rest := []byte(s)
		for {
			rest = []byte(strings.TrimLeft(string(rest), pemSeparators))
			if len(rest) == 0 {
				break
			}
			if !strings.HasPrefix(string(rest), "-----BEGIN") {
				return nil, fmt.Errorf("public key %d: text outside a PEM block", len(ders)+1)
			}
			var block *pem.Block
			block, rest = pem.Decode(rest)
			if block == nil {
				return nil, fmt.Errorf("public key %d: malformed PEM block", len(ders)+1)
			}
			if block.Type != "PUBLIC KEY" {
				return nil, fmt.Errorf("public key %d: PEM block is %q, want PUBLIC KEY", len(ders)+1, block.Type)
			}
			ders = append(ders, block.Bytes)
		}
	} else {
		for i, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' || r == '\r' }) {
			der, err := decodeBase64(f)
			if err != nil {
				return nil, fmt.Errorf("public key %d: not base64", i+1)
			}
			ders = append(ders, der)
		}
	}
	if len(ders) == 0 {
		return nil, errors.New("no public key given")
	}
	keys := make([]ed25519.PublicKey, 0, len(ders))
	for i, der := range ders {
		k, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			return nil, fmt.Errorf("public key %d: not a DER SubjectPublicKeyInfo", i+1)
		}
		pub, ok := k.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("public key %d: not an Ed25519 key", i+1)
		}
		for j, prev := range keys {
			if prev.Equal(pub) {
				return nil, fmt.Errorf("public key %d: duplicate of key %d", i+1, j+1)
			}
		}
		keys = append(keys, pub)
	}
	return keys, nil
}

// ParseEd25519PrivateKey parses an Ed25519 private key: PEM ("PRIVATE KEY",
// PKCS#8, as `openssl genpkey -algorithm ed25519` writes it) or base64 of
// the PKCS#8 DER.
func ParseEd25519PrivateKey(s string) (ed25519.PrivateKey, error) {
	var der []byte
	if strings.Contains(s, "-----BEGIN") {
		block, rest := pem.Decode([]byte(s))
		if block == nil || block.Type != "PRIVATE KEY" {
			return nil, errors.New("signing key: want one PEM PRIVATE KEY block (PKCS#8)")
		}
		if strings.TrimSpace(string(rest)) != "" {
			return nil, errors.New("signing key: text after the PEM block")
		}
		der = block.Bytes
	} else {
		var err error
		if der, err = decodeBase64(strings.TrimSpace(s)); err != nil {
			return nil, errors.New("signing key: not base64")
		}
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, errors.New("signing key: not a PKCS#8 private key")
	}
	priv, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("signing key: not an Ed25519 key")
	}
	return priv, nil
}

// decodeBase64 accepts standard and URL base64, padded or not.
func decodeBase64(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("not base64")
}

// JWTPublicKeys reads JWT_PUBLIC_KEYS.
func JWTPublicKeys() ([]ed25519.PublicKey, error) {
	v := os.Getenv(EnvJWTPublicKeys)
	if strings.TrimSpace(v) == "" {
		return nil, fmt.Errorf("%s is not set", EnvJWTPublicKeys)
	}
	keys, err := ParseEd25519PublicKeys(v)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvJWTPublicKeys, err)
	}
	return keys, nil
}

// JWTSigningKey reads JWT_SIGNING_KEY.
func JWTSigningKey() (ed25519.PrivateKey, error) {
	v := os.Getenv(EnvJWTSigningKey)
	if strings.TrimSpace(v) == "" {
		return nil, fmt.Errorf("%s is not set", EnvJWTSigningKey)
	}
	k, err := ParseEd25519PrivateKey(v)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvJWTSigningKey, err)
	}
	return k, nil
}

// AuthKeySeed reads AUTH_KEY_SEED. The value's bytes are the seed, so any
// high-entropy string of at least MinAuthKeySeedLen bytes works.
func AuthKeySeed() ([]byte, error) {
	v := os.Getenv(EnvAuthKeySeed)
	if v == "" {
		return nil, fmt.Errorf("%s is not set", EnvAuthKeySeed)
	}
	if len(v) < MinAuthKeySeedLen {
		return nil, fmt.Errorf("%s is shorter than %d bytes", EnvAuthKeySeed, MinAuthKeySeedLen)
	}
	return []byte(v), nil
}

// MustJWTPublicKeys is JWTPublicKeys, exiting when the keys are missing or
// invalid.
func MustJWTPublicKeys() []ed25519.PublicKey {
	return must(JWTPublicKeys())
}

// MustJWTSigningKey is JWTSigningKey, exiting when the key is missing or
// invalid.
func MustJWTSigningKey() ed25519.PrivateKey {
	return must(JWTSigningKey())
}

// MustAuthKeySeed is AuthKeySeed, exiting when the seed is missing or short.
func MustAuthKeySeed() []byte {
	return must(AuthKeySeed())
}

func must[T any](v T, err error) T {
	if err != nil {
		slog.Error("invalid key configuration", "error", err)
		os.Exit(1)
	}
	return v
}
