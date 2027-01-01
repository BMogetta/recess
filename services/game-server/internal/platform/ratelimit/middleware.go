package ratelimit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/clientip"
	sharedmw "github.com/recess/shared/middleware"
)

// Keyspaces of the global limiter; keys are "<keyspace>:<id>". Each has a
// prefix of its own so the game-server ACL user can be granted exactly these
// keys instead of every rl:* bucket (shared/redis-keymap.md).
const (
	// IPKeyspace holds the budgets of requests without a valid session,
	// keyed by client address.
	IPKeyspace = "rl:ip"
	// CallerKeyspace holds the budgets of authenticated requests, keyed by
	// player id, so players behind one address do not share a budget.
	CallerKeyspace = "rl:caller"
)

// KeyFunc returns the keyspace and id whose budget r spends.
type KeyFunc func(r *http.Request) (keyspace, id string)

// Limiter enforces a sliding-window rate limit backed by Redis.
type Limiter struct {
	runner ScriptRunner
	clock  Clock
	limit  int
	window time.Duration
	key    KeyFunc
}

// New creates a production-ready Limiter.
// It uses a real Redis-backed script runner and the system clock.
func New(rdb *redis.Client, limit int, window time.Duration, key KeyFunc) *Limiter {
	return NewWithDeps(newRedisScriptRunner(rdb), RealClock{}, limit, window, key)
}

// NewWithDeps allows injecting custom dependencies (used in unit tests).
func NewWithDeps(
	runner ScriptRunner,
	clock Clock,
	limit int,
	window time.Duration,
	key KeyFunc,
) *Limiter {
	return &Limiter{
		runner: runner,
		clock:  clock,
		limit:  limit,
		window: window,
		key:    key,
	}
}

// ByIP keys every request on its client address (clientip.FromRequest).
func ByIP(trusted []netip.Prefix) KeyFunc {
	return func(r *http.Request) (string, string) {
		return IPKeyspace, clientip.FromRequest(r, trusted)
	}
}

// ByCaller keys a request carrying a valid access token on its player, and
// any other request on its client address. Only the token's signature and
// expiry are checked here; the auth middleware still decides whether the
// request is allowed, so a revoked token spends its player's budget and is
// then refused. A nil verifier keys everything on the client address.
func ByCaller(verifier *sharedmw.TokenVerifier, trusted []netip.Prefix) KeyFunc {
	return func(r *http.Request) (string, string) {
		if verifier != nil {
			if c, err := r.Cookie(sharedmw.CookieName); err == nil {
				if claims, err := verifier.Verify(c.Value); err == nil && claims.PlayerID != uuid.Nil {
					return CallerKeyspace, claims.PlayerID.String()
				}
			}
		}
		return IPKeyspace, clientip.FromRequest(r, trusted)
	}
}

// Middleware wraps an HTTP handler with rate limiting.
func (l *Limiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keyspace, id := l.key(r)
		allowed, remaining, reset, err := l.allow(r.Context(), keyspace+":"+id)
		if err != nil {
			// Redis unavailable — fail open to avoid blocking all traffic.
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(l.limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))

		if !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":    "rate limit exceeded",
				"reset_at": reset,
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// allow executes the sliding-window rate limiting logic for key.
func (l *Limiter) allow(
	ctx context.Context,
	key string,
) (allowed bool, remaining int, resetAt int64, err error) {
	now := l.clock.Now()
	windowStart := now.Add(-l.window)

	nowNs := now.UnixNano()
	winNs := windowStart.UnixNano()
	ttlMs := l.window.Milliseconds()
	member := strconv.FormatInt(nowNs, 10)

	res, err := l.runner.Run(ctx, ScriptArgs{
		Key:    key,
		NowNs:  nowNs,
		WinNs:  winNs,
		Limit:  l.limit,
		TTLms:  ttlMs,
		Member: member,
	})
	if err != nil {
		return false, 0, 0, err
	}

	resetAt = now.Add(l.window).Unix()

	if len(res) > 0 && res[0] == 1 {
		return true, int(res[1]), resetAt, nil
	}

	return false, 0, resetAt, nil
}
