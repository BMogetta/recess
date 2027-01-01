package ratelimit

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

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

// ByIP keys every request on its client address (ClientIP).
func ByIP(trusted []netip.Prefix) KeyFunc {
	return func(r *http.Request) (string, string) {
		return IPKeyspace, ClientIP(r, trusted)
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
		return IPKeyspace, ClientIP(r, trusted)
	}
}

// DefaultTrustedProxies are the networks whose X-Forwarded-For entries
// ClientIP skips: the private ranges Docker assigns to the compose
// proxy_network (no fixed subnet) and the cluster's pod network, plus
// loopback.
const DefaultTrustedProxies = "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.0/8,::1/128,fc00::/7"

// ParseTrustedProxies parses a comma-separated list of CIDR prefixes.
func ParseTrustedProxies(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q: %w", p, err)
		}
		out = append(out, prefix.Masked())
	}
	return out, nil
}

// ClientIP returns the address of the client that sent r, in this order:
//
//  1. Cf-Connecting-Ip. In production only cloudflared reaches Traefik, and
//     Cloudflare sets this header to the address that opened the
//     connection, replacing any value the client sent.
//  2. The rightmost X-Forwarded-For entry outside trusted. Traefik appends
//     the address it received the request from, so walking from the right
//     past the trusted proxies reaches the first address no proxy of ours
//     vouches for; entries further left come from the client and can be
//     forged. When every entry is trusted (a client on a private network),
//     the rightmost one, which Traefik appended, is used.
//  3. RemoteAddr, for a request without either header (internal network).
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	if v := strings.TrimSpace(r.Header.Get("Cf-Connecting-Ip")); v != "" {
		if ip, err := netip.ParseAddr(v); err == nil {
			return ip.Unmap().String()
		}
	}
	var entries []netip.Addr
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for e := range strings.SplitSeq(v, ",") {
			if ip, err := netip.ParseAddr(strings.TrimSpace(e)); err == nil {
				entries = append(entries, ip.Unmap())
			}
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if !isTrusted(entries[i], trusted) {
			return entries[i].String()
		}
	}
	if len(entries) > 0 {
		return entries[len(entries)-1].String()
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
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
