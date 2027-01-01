package jwt

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/shared/middleware"
)

// TransitAPI is the part of OpenBao's transit engine TransitSigner uses
// (implemented by *openbao.Client).
type TransitAPI interface {
	ReadTransitKey(ctx context.Context, name string) (openbao.TransitKey, error)
	SignTransit(ctx context.Context, name string, version int, input []byte) ([]byte, error)
}

// keyRefresh is how long TransitSigner trusts what it last read about the
// transit key. A rotation in OpenBao is picked up within this long.
const keyRefresh = time.Minute

// recentSuccess is how long a successful OpenBao call vouches for OpenBao in
// Available.
const recentSuccess = 10 * time.Second

// TransitSigner signs access tokens with an ed25519 key in OpenBao's
// transit engine. The private key never leaves OpenBao; auth-service sends
// the JWS signing input and gets the signature back.
//
// It signs with the newest key version whose public key is in
// JWT_PUBLIC_KEYS (the verifier's set). A version created by a rotation in
// OpenBao is therefore not used until every service can verify it: rotating
// in OpenBao alone never produces tokens other services refuse.
type TransitSigner struct {
	api      TransitAPI
	key      string
	verifier *middleware.TokenVerifier
	now      func() time.Time

	// mu guards the fields below. It is never held across a call to
	// OpenBao, so a slow OpenBao does not queue every request behind one.
	mu      sync.Mutex
	current *transitVersion
	readAt  time.Time
	// okAt is when the last OpenBao call succeeded; failed reports whether
	// a call failed since.
	okAt   time.Time
	failed bool
}

// transitVersion is the key version TransitSigner signs with.
type transitVersion struct {
	version int
	kid     string
	pub     ed25519.PublicKey
}

// NewTransitSigner returns a signer for the transit key named key.
// verifier holds JWT_PUBLIC_KEYS and decides which versions may sign.
func NewTransitSigner(api TransitAPI, key string, verifier *middleware.TokenVerifier) *TransitSigner {
	return &TransitSigner{api: api, key: key, verifier: verifier, now: time.Now}
}

// Sign issues an EdDSA-signed access token through OpenBao. The signature
// is checked against the version's public key before the token is returned.
func (s *TransitSigner) Sign(ctx context.Context, playerID uuid.UUID, username, role string, sessionID uuid.UUID) (string, error) {
	v, err := s.signingVersion(ctx, false)
	if err != nil {
		return "", err
	}
	input, err := newToken(playerID, username, role, sessionID, v.kid).SigningString()
	if err != nil {
		return "", fmt.Errorf("transit signer: encode token: %w", err)
	}
	sig, err := s.api.SignTransit(ctx, s.key, v.version, []byte(input))
	s.record(err)
	if err != nil {
		return "", fmt.Errorf("transit signer: %w", err)
	}
	if !ed25519.Verify(v.pub, []byte(input), sig) {
		return "", fmt.Errorf("transit signer: signature from key version %d does not verify with its public key", v.version)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Check reads the transit key again and reports whether a version can sign.
// It fails when OpenBao is unreachable or sealed, the token cannot read the
// key, or no version is in JWT_PUBLIC_KEYS. It is not a readiness probe:
// auth-service stays ready without OpenBao, and only sign-in and refresh
// (through Available) refuse.
func (s *TransitSigner) Check(ctx context.Context) error {
	_, err := s.signingVersion(ctx, true)
	return err
}

// Available reports whether OpenBao can be expected to sign now. It
// answers from the last OpenBao call when that one succeeded less than
// recentSuccess ago and none failed since, and otherwise reads the key
// (Check). It narrows, but cannot close, the window in which OpenBao fails
// between this answer and the next Sign.
func (s *TransitSigner) Available(ctx context.Context) error {
	s.mu.Lock()
	fresh := !s.failed && !s.okAt.IsZero() && s.now().Sub(s.okAt) < recentSuccess
	s.mu.Unlock()
	if fresh {
		return nil
	}
	return s.Check(ctx)
}

// record notes the outcome of an OpenBao call for Available.
func (s *TransitSigner) record(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.failed = true
		return
	}
	s.okAt, s.failed = s.now(), false
}

// KID is the kid of the version last chosen, empty before the first read.
func (s *TransitSigner) KID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return ""
	}
	return s.current.kid
}

// signingVersion returns the version to sign with, reading the key from
// OpenBao when the last read is older than keyRefresh or force is set.
func (s *TransitSigner) signingVersion(ctx context.Context, force bool) (transitVersion, error) {
	s.mu.Lock()
	if !force && s.current != nil && s.now().Sub(s.readAt) < keyRefresh {
		v := *s.current
		s.mu.Unlock()
		return v, nil
	}
	s.mu.Unlock()

	// Concurrent callers may each read the key once the cache is stale;
	// the reads are idempotent and the last one wins.
	key, err := s.api.ReadTransitKey(ctx, s.key)
	s.record(err)
	if err != nil {
		return transitVersion{}, fmt.Errorf("transit signer: %w", err)
	}
	v, err := s.pick(key)
	if err != nil {
		return transitVersion{}, err
	}
	s.mu.Lock()
	s.current, s.readAt = &v, s.now()
	s.mu.Unlock()
	return v, nil
}

// pick chooses the newest version OpenBao still signs with whose public key
// the verifier holds.
func (s *TransitSigner) pick(key openbao.TransitKey) (transitVersion, error) {
	if key.Type != "ed25519" || !key.SupportsSigning {
		return transitVersion{}, fmt.Errorf("transit signer: key %s is of type %q, want ed25519", s.key, key.Type)
	}
	for _, ver := range key.Versions() {
		if ver < key.MinEncryptionVersion {
			break
		}
		pub := key.PublicKeys[ver]
		if kid := middleware.KeyID(pub); s.verifier.HasKey(kid) {
			return transitVersion{version: ver, kid: kid, pub: pub}, nil
		}
	}
	return transitVersion{}, fmt.Errorf("transit signer: no usable version of key %s (latest %d) has its public key in JWT_PUBLIC_KEYS",
		s.key, key.LatestVersion)
}
