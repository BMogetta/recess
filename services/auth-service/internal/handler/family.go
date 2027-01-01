package handler

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// RefreshGraceWindow is how long the immediately previous refresh token of a
// family is still exchanged after its rotation. A request that left with the
// old cookie before the rotation landed (a slow network, a second request
// racing the first) gets the same new pair instead of revoking the family.
const RefreshGraceWindow = 10 * time.Second

// Reasons recorded on a revoked family and carried by player.session.revoked.
const (
	RevokeReasonLogout       = "logout"
	RevokeReasonRefreshReuse = "refresh_reuse"
	RevokeReasonBanned       = "banned"
)

var (
	// ErrRefreshTokenUnknown means no family holds the presented token.
	ErrRefreshTokenUnknown = errors.New("refresh token unknown")
	// ErrFamilyInactive means the token's family is revoked or expired.
	ErrFamilyInactive = errors.New("refresh token family revoked or expired")
)

// RotateOutcome says what RotateRefreshToken did with the presented token.
type RotateOutcome int

const (
	// RotateRotated: the token was the family's current one and now has a
	// successor.
	RotateRotated RotateOutcome = iota + 1
	// RotateGrace: the token was rotated less than RefreshGraceWindow ago
	// and its successor is still current, so the caller gets that successor
	// again.
	RotateGrace
	// RotateReused: the token was rotated earlier, or its successor was
	// rotated too. The family is now revoked.
	RotateReused
)

// RotateParams describes one refresh token exchange.
type RotateParams struct {
	OldHash []byte
	// NewHash is the hash of the successor token, which the handler derives
	// from the presented token (see successorToken).
	NewHash []byte
	Grace   time.Duration
	// ExpiresAt is the family's new expiry after a rotation (sliding).
	ExpiresAt time.Time
}

// RefreshFamily is the family a refresh token belongs to.
type RefreshFamily struct {
	SessionID uuid.UUID
	PlayerID  uuid.UUID
}

// RotateResult reports the outcome and the family the token belongs to.
type RotateResult struct {
	Outcome   RotateOutcome
	SessionID uuid.UUID
	PlayerID  uuid.UUID
}

// SessionRevoker announces revoked families: it puts them on the session
// denylist, so every service refuses their access tokens, and publishes
// player.session.revoked so ws-gateway closes their sockets.
type SessionRevoker interface {
	SessionsRevoked(ctx context.Context, playerID uuid.UUID, sessionIDs []uuid.UUID, reason string) error
}

// newRefreshToken returns a fresh random refresh token.
func newRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// successorToken derives the token that replaces token on rotation. It is
// deterministic so the server can hand the same successor to a request that
// presents the previous token within the grace window without storing any
// token in clear; without the key (derived from AUTH_KEY_SEED with
// keys.RefreshLabel) it cannot be computed from token.
func successorToken(key []byte, token string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("recess refresh rotation\x00"))
	m.Write([]byte(token))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// hashRefreshToken is what player_sessions' refresh_tokens rows store.
func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
