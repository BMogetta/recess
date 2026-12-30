package middleware

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// revokedSessionPrefix namespaces the session denylist (see
// shared/redis-keymap.md, "session:revoked:{sid}").
const revokedSessionPrefix = "session:revoked:"

// RevokedSessionKey is the denylist key for one refresh token family (the
// access token's sid claim).
func RevokedSessionKey(sid string) string {
	return revokedSessionPrefix + sid
}

// SessionDenylist reports whether a session family was revoked. Require
// consults it on every request so a logout, ban, role change or refresh
// token reuse locks out access tokens that have not expired yet.
type SessionDenylist interface {
	IsRevoked(ctx context.Context, sid string) (bool, error)
}

// RedisDenylist stores revoked families as Redis keys that live as long as
// an access token, the longest a token minted before the revocation can
// still be presented.
type RedisDenylist struct {
	rdb redis.Cmdable
}

// NewRedisDenylist returns a denylist backed by rdb.
func NewRedisDenylist(rdb redis.Cmdable) *RedisDenylist {
	return &RedisDenylist{rdb: rdb}
}

// IsRevoked reports whether sid is on the denylist.
func (d *RedisDenylist) IsRevoked(ctx context.Context, sid string) (bool, error) {
	n, err := d.rdb.Exists(ctx, RevokedSessionKey(sid)).Result()
	if err != nil {
		return false, fmt.Errorf("session denylist: %w", err)
	}
	return n > 0, nil
}

// RevokedSessionTTL is how long a denylist entry lives: the access token
// lifetime plus a margin. A refresh that was signing a token when the family
// was revoked can mint one whose exp is slightly later than the revocation
// plus JWTTTL, and exp is checked on each service's clock while the TTL runs
// on Redis's.
const RevokedSessionTTL = JWTTTL + 2*time.Minute

// Revoke puts every sid on the denylist for RevokedSessionTTL. A revoked
// family mints no new access token after the revocation commits, so by then
// every token that carries the sid has expired.
func (d *RedisDenylist) Revoke(ctx context.Context, sids ...string) error {
	if len(sids) == 0 {
		return nil
	}
	pipe := d.rdb.Pipeline()
	for _, sid := range sids {
		pipe.Set(ctx, RevokedSessionKey(sid), "1", RevokedSessionTTL)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("session denylist: revoke: %w", err)
	}
	return nil
}
