package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/config"
)

// Admin actions with a per-actor rate limit (see DefaultAdminRateLimits).
const (
	AdminActionBan         = "ban"
	AdminActionUnban       = "unban"
	AdminActionRoleChange  = "role_change"
	AdminActionForceClose  = "force_close"
	AdminActionBroadcast   = "broadcast"
	AdminActionMessageHide = "message_hide"
)

// DefaultAdminRateLimits is each admin action's budget per actor per hour.
// They bound the damage of a compromised or careless admin account (mass
// bans, broadcast spam) while leaving room for a busy moderation hour.
var DefaultAdminRateLimits = map[string]int{
	AdminActionBan:         30,
	AdminActionUnban:       30,
	AdminActionRoleChange:  10,
	AdminActionForceClose:  20,
	AdminActionBroadcast:   5,
	AdminActionMessageHide: 60,
}

// ActorRateLimit is one action's budget: Limit requests per Per, refilled
// continuously (token bucket). A Limit of 0 or less disables the limit.
type ActorRateLimit struct {
	Action string
	Limit  int
	Per    time.Duration
}

// AdminRateLimit returns action's hourly budget: ADMIN_RATE_LIMIT_<ACTION>_PER_HOUR
// (for example ADMIN_RATE_LIMIT_BAN_PER_HOUR) or the default.
func AdminRateLimit(action string) ActorRateLimit {
	key := "ADMIN_RATE_LIMIT_" + strings.ToUpper(action) + "_PER_HOUR"
	return ActorRateLimit{Action: action, Limit: config.EnvInt(key, DefaultAdminRateLimits[action]), Per: time.Hour}
}

var adminActionRateLimited = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "recess_admin_action_rate_limited_total",
	Help: "Admin actions refused with 429 because the actor exceeded the action's rate limit.",
}, []string{"service", "action"})

// actorBucketPrefix namespaces the buckets (shared/redis-keymap.md,
// "rl:admin:{action}:{actor_id}").
const actorBucketPrefix = "rl:admin:"

// actorBucketScript is a token bucket in one hash: t = tokens left, ts = last
// refill (ms). It refills by elapsed time, takes one token if it can, and
// returns {allowed, ms until the next token}.
var actorBucketScript = redis.NewScript(`
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])
local state = redis.call('HMGET', KEYS[1], 't', 'ts')
local tokens = tonumber(state[1])
local ts = tonumber(state[2])
if tokens == nil or ts == nil then
  tokens = capacity
  ts = now
end
local elapsed = now - ts
if elapsed < 0 then elapsed = 0 end
tokens = math.min(capacity, tokens + elapsed * rate)
local allowed = 0
local wait = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
else
  wait = math.ceil((1 - tokens) / rate)
end
redis.call('HSET', KEYS[1], 't', tostring(tokens), 'ts', tostring(now))
redis.call('PEXPIRE', KEYS[1], ttl)
return {allowed, wait}
`)

// actorRefundScript gives back one token taken by actorBucketScript, capped at
// capacity. It leaves ts alone so the refill keeps its pace, and does nothing
// when the bucket is gone (expired buckets read as full).
var actorRefundScript = redis.NewScript(`
local capacity = tonumber(ARGV[1])
local ttl = tonumber(ARGV[2])
local tokens = tonumber(redis.call('HGET', KEYS[1], 't'))
if tokens == nil then
  return 0
end
tokens = math.min(capacity, tokens + 1)
redis.call('HSET', KEYS[1], 't', tostring(tokens))
redis.call('PEXPIRE', KEYS[1], ttl)
return 1
`)

// refundTimeout bounds the refund, which runs after the handler and must not
// hang on a client that already went away.
const refundTimeout = 2 * time.Second

// ActorLimiter rate-limits admin actions per actor with a Redis token bucket,
// so the limit holds across replicas.
type ActorLimiter struct {
	rdb     redis.Scripter
	service string
	now     func() time.Time
}

// NewActorLimiter returns a limiter for service (the metric's service label).
func NewActorLimiter(rdb redis.Scripter, service string) *ActorLimiter {
	// Start every series at zero: increase() cannot see a series whose first
	// scraped sample is already non-zero, so a single burst of refusals would
	// never fire AdminActionRateLimited.
	for action := range DefaultAdminRateLimits {
		adminActionRateLimited.WithLabelValues(service, action).Add(0)
	}
	return &ActorLimiter{rdb: rdb, service: service, now: time.Now}
}

// Allow takes one token from actor's bucket for limit.Action. It reports
// whether the action may proceed and, if not, how long until it may.
func (l *ActorLimiter) Allow(ctx context.Context, actor uuid.UUID, limit ActorRateLimit) (bool, time.Duration, error) {
	if limit.Limit <= 0 || limit.Per <= 0 {
		return true, 0, nil
	}
	rate := float64(limit.Limit) / float64(limit.Per.Milliseconds())
	res, err := actorBucketScript.Run(ctx, l.rdb, []string{actorBucketKey(actor, limit)},
		limit.Limit,
		strconv.FormatFloat(rate, 'g', -1, 64),
		l.now().UnixMilli(),
		limit.Per.Milliseconds(),
	).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("admin rate limit: %w", err)
	}
	if len(res) != 2 {
		return false, 0, fmt.Errorf("admin rate limit: unexpected reply %v", res)
	}
	return res[0] == 1, time.Duration(res[1]) * time.Millisecond, nil
}

// Refund gives back one token Allow took from actor's bucket, never going
// past the limit.
func (l *ActorLimiter) Refund(ctx context.Context, actor uuid.UUID, limit ActorRateLimit) error {
	if limit.Limit <= 0 || limit.Per <= 0 {
		return nil
	}
	if err := actorRefundScript.Run(ctx, l.rdb, []string{actorBucketKey(actor, limit)},
		limit.Limit,
		limit.Per.Milliseconds(),
	).Err(); err != nil {
		return fmt.Errorf("admin rate limit refund: %w", err)
	}
	return nil
}

func actorBucketKey(actor uuid.UUID, limit ActorRateLimit) string {
	return actorBucketPrefix + limit.Action + ":" + actor.String()
}

// refund runs Refund detached from the request, which may already be
// cancelled, and logs a failure: the token then stays spent until it refills.
func (l *ActorLimiter) refund(r *http.Request, actor uuid.UUID, limit ActorRateLimit) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), refundTimeout)
	defer cancel()
	if err := l.Refund(ctx, actor, limit); err != nil {
		slog.ErrorContext(ctx, "admin rate limit refund failed", "action", limit.Action, "actor_id", actor, "error", err)
	}
}

// refundMark is set by MarkRefundable on the request the limiter is serving.
type refundMark struct{ set atomic.Bool }

type refundMarkKey struct{}

// MarkRefundable tells ActorLimiter that this request failed before any side
// effect (for example a pre-check dependency was down), so its token may be
// given back if the answer is a server error. Call it only when nothing
// happened: after a write, an audit row or a publish that may have gone out,
// the attempt must keep spending the budget. Outside a limited route it does
// nothing.
func MarkRefundable(r *http.Request) {
	if m, ok := r.Context().Value(refundMarkKey{}).(*refundMark); ok {
		m.set.Store(true)
	}
}

// statusRecorder remembers the status the handler answered with.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	// 1xx answers are informational: the final status comes later.
	if s.status == 0 && code >= http.StatusOK {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Flush keeps http.Flusher working for handlers that assert it directly.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		if s.status == 0 {
			s.status = http.StatusOK
		}
		f.Flush()
	}
}

// Middleware refuses the request with 429 once the authenticated caller has
// used up limit. Mount it after authentication and the role check, so a
// refused non-admin does not spend an admin's budget. A Redis error lets
// the request through (logged): the role check already gates these routes,
// and moderation should not stop because the limiter is unavailable. A nil
// limiter does nothing.
//
// The token is refunded only when the handler called MarkRefundable and then
// answered 5xx (or panicked before any success answer). The status code alone
// never refunds: a 5xx can follow a side effect (an audit row for the failed
// attempt, a commit whose reply was lost, a publish that may have gone out).
// Client errors (4xx) always spend the token, so probing is limited too.
func (l *ActorLimiter) Middleware(limit ActorRateLimit) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if l == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := PlayerIDFromContext(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			allowed, wait, err := l.Allow(r.Context(), actor, limit)
			if err != nil {
				slog.ErrorContext(r.Context(), "admin rate limit unavailable, allowing", "action", limit.Action, "error", err)
				next.ServeHTTP(w, r)
				return
			}
			if !allowed {
				adminActionRateLimited.WithLabelValues(l.service, limit.Action).Inc()
				slog.WarnContext(r.Context(), "admin action rate limited", "action", limit.Action, "actor_id", actor)
				w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
				writeAuthError(w, http.StatusTooManyRequests, "rate_limited")
				return
			}
			mark := &refundMark{}
			r = r.WithContext(context.WithValue(r.Context(), refundMarkKey{}, mark))
			rec := &statusRecorder{ResponseWriter: w}
			defer func() {
				rv := recover()
				failed := rec.status >= http.StatusInternalServerError
				if rv != nil {
					// A panic after a success answer does not undo the action.
					failed = rec.status == 0 || failed
				}
				if failed && mark.set.Load() {
					l.refund(r, actor, limit)
				}
				if rv != nil {
					panic(rv)
				}
			}()
			next.ServeHTTP(rec, r)
		})
	}
}
