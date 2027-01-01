package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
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
	// AdminActionReportReview and AdminActionAllowedEmail are user-service's
	// report reviews and allowed-email list changes.
	AdminActionReportReview = "report_review"
	AdminActionAllowedEmail = "allowed_email"
	// AdminActionFeedbackReview is user-service's feedback status changes.
	AdminActionFeedbackReview = "feedback_review"
	// AdminActionDeadLetter is user-service's dead-letter replays and
	// discards: a replay runs the owning service's handler again.
	AdminActionDeadLetter = "dead_letter"
)

// DefaultAdminRateLimits is each admin action's budget per actor per hour.
// They bound the damage of a compromised or careless admin account (mass
// bans, broadcast spam) while leaving room for a busy moderation hour.
var DefaultAdminRateLimits = map[string]int{
	AdminActionBan:            30,
	AdminActionUnban:          30,
	AdminActionRoleChange:     10,
	AdminActionForceClose:     20,
	AdminActionBroadcast:      5,
	AdminActionMessageHide:    60,
	AdminActionReportReview:   120,
	AdminActionAllowedEmail:   30,
	AdminActionFeedbackReview: 120,
	AdminActionDeadLetter:     60,
}

// LimitScope says whose budget an ActorRateLimit spends: an admin's
// moderation budget or a player's write budget. Each scope has its own key
// namespace and metric.
type LimitScope string

const (
	// ScopeAdmin is the zero value: rl:admin:{action}:{actor_id}.
	ScopeAdmin LimitScope = ""
	// ScopePlayer is a player's own writes: rl:player:{action}:{player_id}.
	ScopePlayer LimitScope = "player"
)

// ActorRateLimit is one action's budget: Limit requests per Per, refilled
// continuously (token bucket). A Limit of 0 or less disables the limit.
type ActorRateLimit struct {
	Scope  LimitScope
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

var playerActionRateLimited = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "recess_player_action_rate_limited_total",
	Help: "Player writes refused with 429 because the player exceeded the action's rate limit.",
}, []string{"service", "action"})

// actorBucketPrefix and playerBucketPrefix namespace the buckets
// (shared/redis-keymap.md, "rl:admin:{action}:{actor_id}" and
// "rl:player:{action}:{player_id}").
const (
	actorBucketPrefix  = "rl:admin:"
	playerBucketPrefix = "rl:player:"
)

// Player actions with a per-player rate limit (see DefaultPlayerRateLimits).
// Routes that share an action share one budget; PlayerActionReport is used
// by user-service and chat-service, so reports filed anywhere count together.
const (
	PlayerActionFriendRequest = "friend_request"
	PlayerActionFriendship    = "friendship"
	PlayerActionBlock         = "block"
	PlayerActionMute          = "mute"
	PlayerActionProfile       = "profile"
	PlayerActionSettings      = "settings"
	PlayerActionReport        = "report"
	PlayerActionRoomMessage   = "room_message"
	PlayerActionDM            = "dm"
	PlayerActionDMRead        = "dm_read"
	PlayerActionRoomCreate    = "room_create"
	PlayerActionRoom          = "room"
	PlayerActionRoomSettings  = "room_settings"
	PlayerActionSession       = "session"
	PlayerActionMove          = "move"
	PlayerActionReaction      = "reaction"
	PlayerActionQueue         = "queue"
	PlayerActionMatchResponse = "match_response"
	PlayerActionNotification  = "notification"
	PlayerActionGifSearch     = "gif_search"
)

// PlayerBudget is a default player budget: Limit writes per Per.
type PlayerBudget struct {
	Limit int
	Per   time.Duration
}

// DefaultPlayerRateLimits is each player action's budget. They sit well
// above what a person does by hand, so only scripted spam and abuse reach
// them; the stricter ones (friend requests, reports, room creation, DMs)
// guard actions that reach other players.
var DefaultPlayerRateLimits = map[string]PlayerBudget{
	PlayerActionFriendRequest: {Limit: 20, Per: time.Hour},
	PlayerActionFriendship:    {Limit: 60, Per: time.Hour},
	PlayerActionBlock:         {Limit: 30, Per: time.Hour},
	PlayerActionMute:          {Limit: 30, Per: time.Hour},
	PlayerActionProfile:       {Limit: 60, Per: time.Hour},
	// Settings save on every preference change, so trying out themes and
	// fonts makes many writes in a row.
	PlayerActionSettings:    {Limit: 300, Per: time.Hour},
	PlayerActionReport:      {Limit: 10, Per: time.Hour},
	PlayerActionRoomMessage: {Limit: 30, Per: time.Minute},
	PlayerActionDM:          {Limit: 20, Per: time.Minute},
	// The client marks each unread message of an opened conversation.
	PlayerActionDMRead:     {Limit: 300, Per: time.Minute},
	PlayerActionRoomCreate: {Limit: 10, Per: 10 * time.Minute},
	PlayerActionRoom:       {Limit: 60, Per: time.Minute},
	// Number settings can save on every step, so they do not share the
	// budget a host needs to start the game.
	PlayerActionRoomSettings: {Limit: 120, Per: time.Minute},
	PlayerActionSession:      {Limit: 60, Per: time.Minute},
	// Turns pace a player's moves; bots play through the same route, each
	// with its own player id.
	PlayerActionMove: {Limit: 60, Per: time.Minute},
	// Quick reactions reach every seat at the table: one every three seconds
	// once a burst is spent. The client's cooldown is a little longer, so
	// the picker alone never reaches this limit.
	PlayerActionReaction: {Limit: 20, Per: time.Minute},
	PlayerActionQueue:    {Limit: 30, Per: time.Minute},
	// Accept and decline have their own budget, so toggling the queue can
	// never make a match accept fail (a missed accept counts as a no-show).
	PlayerActionMatchResponse: {Limit: 30, Per: time.Minute},
	PlayerActionNotification:  {Limit: 120, Per: time.Minute},
	// GIF search is a read, but every uncached page spends one call of the
	// app-wide GIPHY budget (GIPHY_HOURLY_BUDGET, 90 per hour), so one
	// player's budget stays a small share of it. The picker waits for a
	// pause in typing before it searches.
	PlayerActionGifSearch: {Limit: 15, Per: time.Hour},
}

// PlayerRateLimitsEnv switches every player limit off when set to "off"
// (the e2e stack, whose specs reuse a small player pool many times).
const PlayerRateLimitsEnv = "PLAYER_RATE_LIMITS"

// PlayerRateLimit returns action's per-player budget:
// PLAYER_RATE_LIMIT_<ACTION> (for example PLAYER_RATE_LIMIT_FRIEND_REQUEST,
// writes per the default window; 0 disables it) or the default. With
// PLAYER_RATE_LIMITS=off every player limit is disabled. An unknown action
// panics, so a typo fails when the router is built instead of meaning
// "no limit".
func PlayerRateLimit(action string) ActorRateLimit {
	def, ok := DefaultPlayerRateLimits[action]
	if !ok {
		panic("ratelimit: unknown player action " + action)
	}
	limit := ActorRateLimit{Scope: ScopePlayer, Action: action, Per: def.Per}
	if strings.EqualFold(config.Env(PlayerRateLimitsEnv, "on"), "off") {
		return limit
	}
	limit.Limit = config.EnvInt("PLAYER_RATE_LIMIT_"+strings.ToUpper(action), def.Limit)
	return limit
}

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
		return false, 0, fmt.Errorf("%s rate limit: %w", scopeName(limit.Scope), err)
	}
	if len(res) != 2 {
		return false, 0, fmt.Errorf("%s rate limit: unexpected reply %v", scopeName(limit.Scope), res)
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
		return fmt.Errorf("%s rate limit refund: %w", scopeName(limit.Scope), err)
	}
	return nil
}

// scopeName names a scope in logs and errors.
func scopeName(s LimitScope) string {
	if s == ScopePlayer {
		return "player"
	}
	return "admin"
}

func actorBucketKey(actor uuid.UUID, limit ActorRateLimit) string {
	prefix := actorBucketPrefix
	if limit.Scope == ScopePlayer {
		prefix = playerBucketPrefix
	}
	return prefix + limit.Action + ":" + actor.String()
}

// refund runs Refund detached from the request, which may already be
// cancelled, and logs a failure: the token then stays spent until it refills.
func (l *ActorLimiter) refund(r *http.Request, actor uuid.UUID, limit ActorRateLimit) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), refundTimeout)
	defer cancel()
	if err := l.Refund(ctx, actor, limit); err != nil {
		slog.ErrorContext(ctx, "rate limit refund failed", "scope", scopeName(limit.Scope), "action", limit.Action, "actor_id", actor, "error", err)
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
// used up limit, with Retry-After set to the seconds until the next token.
// Mount it after authentication and, for admin limits, after the role check,
// so a refused non-admin does not spend an admin's budget. A Redis error lets
// the request through (logged): the limits bound abuse, and a write should
// not fail because the limiter is unavailable. A nil limiter, or a request
// with no authenticated caller, passes through. IsRateLimiter recognizes the
// returned middleware, so route tests can check that every write route
// carries one.
//
// The token is refunded only when the handler called MarkRefundable and then
// answered 5xx (or panicked before any success answer). The status code alone
// never refunds: a 5xx can follow a side effect (an audit row for the failed
// attempt, a commit whose reply was lost, a publish that may have gone out).
// Client errors (4xx) always spend the token, so probing is limited too.
func (l *ActorLimiter) Middleware(limit ActorRateLimit) func(http.Handler) http.Handler {
	if l != nil && limit.Scope == ScopePlayer {
		// Start the series at zero, for the reason given in NewActorLimiter.
		playerActionRateLimited.WithLabelValues(l.service, limit.Action).Add(0)
	}
	return func(next http.Handler) http.Handler {
		return &limitedHandler{l: l, limit: limit, next: next}
	}
}

// limitedHandler is what Middleware wraps around a handler. It is a named
// type so IsRateLimiter can recognize the middleware in a route's chain.
type limitedHandler struct {
	l     *ActorLimiter
	limit ActorRateLimit
	next  http.Handler
}

func (h *limitedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l, limit, next := h.l, h.limit, h.next
	if l == nil {
		next.ServeHTTP(w, r)
		return
	}
	actor, ok := PlayerIDFromContext(r.Context())
	if !ok {
		next.ServeHTTP(w, r)
		return
	}
	allowed, wait, err := l.Allow(r.Context(), actor, limit)
	if err != nil {
		slog.ErrorContext(r.Context(), "rate limit unavailable, allowing", "scope", scopeName(limit.Scope), "action", limit.Action, "error", err)
		next.ServeHTTP(w, r)
		return
	}
	if !allowed {
		if limit.Scope == ScopePlayer {
			playerActionRateLimited.WithLabelValues(l.service, limit.Action).Inc()
			slog.WarnContext(r.Context(), "player action rate limited", "action", limit.Action, "player_id", actor)
		} else {
			adminActionRateLimited.WithLabelValues(l.service, limit.Action).Inc()
			slog.WarnContext(r.Context(), "admin action rate limited", "action", limit.Action, "actor_id", actor)
		}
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
}

// IsRateLimiter reports whether mw is an ActorLimiter Middleware.
func IsRateLimiter(mw func(http.Handler) http.Handler) bool {
	_, ok := mw(http.NotFoundHandler()).(*limitedHandler)
	return ok
}

// RoutesWithoutRateLimit returns, sorted, the POST, PUT, PATCH and DELETE
// routes that carry no ActorLimiter middleware and are not listed in exempt
// (keys as RouteKey builds them, each mapped to the reason it needs no
// per-caller limit). stale lists the exempt entries that match no such
// route, so the allowlist cannot outlive the routes it excuses.
func RoutesWithoutRateLimit(routes []Route, exempt map[string]string) (missing, stale []string) {
	used := make(map[string]bool, len(exempt))
	for _, rt := range routes {
		switch rt.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			continue
		}
		if slices.ContainsFunc(rt.Middlewares, IsRateLimiter) {
			continue
		}
		key := RouteKey(rt.Method, rt.Pattern)
		if _, ok := exempt[key]; ok {
			used[key] = true
			continue
		}
		missing = append(missing, key)
	}
	for k := range exempt {
		if !used[k] {
			stale = append(stale, k)
		}
	}
	slices.Sort(missing)
	slices.Sort(stale)
	return missing, stale
}
