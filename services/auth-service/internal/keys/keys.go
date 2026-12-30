// Package keys derives auth-service's symmetric keys from AUTH_KEY_SEED.
//
// Each purpose gets its own key through HKDF-SHA256 with a versioned info
// label, so a leak or misuse in one purpose says nothing about the other,
// and one purpose is rotated by bumping its label (v1 -> v2) without
// touching the seed or the other purpose. The Ed25519 signing key is not
// derived: it is its own secret (JWT_SIGNING_KEY) so it rotates on its own.
package keys

import (
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
)

// Info labels. Changing one rotates that purpose's key: see docs/security.md
// for what each rotation costs.
const (
	// RefreshLabel keys the refresh token successor HMAC.
	RefreshLabel = "recess/refresh/v1"
	// OAuthStateLabel keys the oauth_state cookie MAC.
	OAuthStateLabel = "recess/oauth-state/v1"
)

// keyLen is the length of each derived key: the HMAC-SHA256 block output.
const keyLen = 32

// minSeedLen mirrors config.MinAuthKeySeedLen so Derive refuses a weak seed
// even when called without the config loader.
const minSeedLen = 32

// Derived holds the per-purpose keys.
type Derived struct {
	// Refresh keys successorToken.
	Refresh []byte
	// OAuthState keys the oauth_state cookie MAC.
	OAuthState []byte
}

// Derive expands seed into the per-purpose keys.
func Derive(seed []byte) (Derived, error) {
	if len(seed) < minSeedLen {
		return Derived{}, errors.New("keys: seed shorter than 32 bytes")
	}
	refresh, err := hkdf.Key(sha256.New, seed, nil, RefreshLabel, keyLen)
	if err != nil {
		return Derived{}, fmt.Errorf("keys: derive refresh key: %w", err)
	}
	state, err := hkdf.Key(sha256.New, seed, nil, OAuthStateLabel, keyLen)
	if err != nil {
		return Derived{}, fmt.Errorf("keys: derive oauth state key: %w", err)
	}
	return Derived{Refresh: refresh, OAuthState: state}, nil
}
