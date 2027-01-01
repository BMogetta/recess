// Package queue implements a Redis-backed ranked matchmaking queue.
//
// # Architecture
//
// Players join a sorted set (score = MMR). A background ticker (owned by the
// caller, typically cmd/server) acquires a short-lived distributed lock and
// runs FindMatches on a snapshot of the sorted set. When a match is proposed,
// both players are removed from the queue and a pending-confirmation record
// is written with a 30 s TTL.
//
// Each player must explicitly accept via Accept(). If a player declines or
// lets the window expire, a human opponent who had accepted goes back to the
// queue with its original MMR and wait time, and the non-accepting player
// gets a decline strike (DeclinePenaltyThreshold strikes within
// DeclinePenaltyWindow trigger a queue ban). Every resolution path (accept,
// decline, expiry) claims the proposal in one Lua script, so exactly one of
// them acts on it.
//
// # Multi-instance safety
//
// FindAndPropose acquires queue:lock (SET NX EX) before running FindMatches.
// Only the instance that holds the lock processes matches on each tick.
// Confirmation state and bans are fully stored in Redis, so any instance
// can handle Accept/Decline requests regardless of which instance proposed
// the match.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/recess/shared/domain/matchmaking"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/events"
	sharedmw "github.com/recess/shared/middleware"
	gamev1 "github.com/recess/shared/proto/game/v1"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ---------------------------------------------------------------------------
// Configuration constants
// ---------------------------------------------------------------------------

const (
	// ConfirmationWindowSecs is the number of seconds each player has to
	// accept a proposed match before it is cancelled.
	ConfirmationWindowSecs = 30

	// DeclinePenaltyWindow is the rolling window in which declines are
	// counted toward the penalty threshold.
	DeclinePenaltyWindow = 1 * time.Hour

	// DeclinePenaltyThreshold is the number of declines within
	// DeclinePenaltyWindow that triggers a ban.
	DeclinePenaltyThreshold = 3

	// BanBaseMinutes is the base ban duration in minutes.
	// Ban duration = min(BanBaseMinutes * BanExponentBase^(offense-1), BanMaxMinutes).
	BanBaseMinutes = 5

	// BanExponentBase is the base of the exponential ban growth.
	BanExponentBase = 5.0

	// BanMaxMinutes caps the ban duration regardless of offense count.
	BanMaxMinutes = 1440 // 24 hours

	// QueueMetaTTL is the TTL of per-player queue metadata and so the
	// longest a player stays queued since their last (re)enqueue (a re-queue
	// keeps joined_at but restarts the TTL): once the metadata expires, the next
	// matchmaking tick evicts the entry and sends queue_left
	// (reason "queue_timeout"). It bounds entries left by players who closed
	// the app without leaving the queue.
	QueueMetaTTL = 10 * time.Minute

	// lockTTL is the duration of the distributed matchmaking lock.
	// Must be shorter than the ticker interval to avoid stale locks
	// blocking the next tick.
	lockTTL = 4 * time.Second

	// DefaultRankedGameID is the default game used for ranked matchmaking.
	DefaultRankedGameID = "tictactoe"
)

// ---------------------------------------------------------------------------
// Redis key helpers
// ---------------------------------------------------------------------------

const (
	keyQueueSortedSet = "queue:ranked"    // sorted set: member=playerID, score=MMR
	keyQueueMeta      = "queue:meta:"     // hash prefix: joined_at, mmr
	keyPending        = "queue:pending:"  // hash prefix: player_a, player_b, accepted_a, accepted_b, mmr_a, mmr_b
	keyShadow         = "queue:shadow:"   // hash prefix: player_a, player_b, accepted_a, accepted_b — survives pending expiry
	keyDeclines       = "queue:declines:" // list prefix: ISO timestamps of recent declines
	keyBan            = "queue:ban:"      // string prefix: value "1", TTL is the ban duration
	keyMatchmakeLock  = "queue:lock"      // SET NX EX lock for FindMatches

	// TypeMatchExpiry is the Asynq task type for pending match expiration.
	TypeMatchExpiry = "queue:match_expiry"
	asynqQueue      = events.QueueMatch

	// shadowTTL is the TTL for shadow keys. It is far longer than
	// ConfirmationWindowSecs so an expiry task that runs late (worker
	// restart, deploy, backlog) still finds who accepted and can notify
	// both players. The expiry task deletes the shadow when it runs.
	shadowTTL = 10 * time.Minute

	// playerMatchTTL bounds the per-player match key if no resolution path
	// ever runs, so a player is not blocked from queueing for long.
	playerMatchTTL = 60 * time.Second
)

// keyPlayerMatch maps a player to the match they are confirming. It is set
// atomically with the proposal and blocks Enqueue until the match resolves,
// so a player cannot be matched twice. It expires with the shadow key as a
// safety net if the resolution path never runs.
const keyPlayerMatch = "queue:player_match:"

func playerMatchKey(playerID uuid.UUID) string { return keyPlayerMatch + playerID.String() }

// keyInSession maps a human player to the ranked session match-service
// started for them. It blocks Enqueue until game.session.finished for that
// session clears it (see ClearSession), including an admin force-close
// (ended_by admin). The TTL is a safety net for an event that never arrives.
const (
	keyInSession = "queue:in_session:"
	inSessionTTL = 2 * time.Hour
)

func inSessionKey(playerID uuid.UUID) string { return keyInSession + playerID.String() }

// keyBanGuard marks a player banned platform-wide (player.banned). Enqueue
// refuses while it is set. Access tokens stay valid until they expire and
// match-service does not call user-service, so the guard covers that window:
// its TTL is the shorter of the ban and the access token lifetime, after
// which the revoked session can no longer reach the queue. player.unbanned
// has no consumer, so a ban lifted inside that window still blocks queueing
// until the guard expires.
const keyBanGuard = "queue:banned:"

func banGuardKey(playerID uuid.UUID) string { return keyBanGuard + playerID.String() }

func metaKey(playerID uuid.UUID) string     { return keyQueueMeta + playerID.String() }
func pendingKey(matchID uuid.UUID) string   { return keyPending + matchID.String() }
func shadowKey(matchID uuid.UUID) string    { return keyShadow + matchID.String() }
func expiryTaskID(matchID uuid.UUID) string { return "queue:expiry:" + matchID.String() }
func declinesKey(playerID uuid.UUID) string { return keyDeclines + playerID.String() }
func banKey(playerID uuid.UUID) string      { return keyBan + playerID.String() }

// ---------------------------------------------------------------------------
// Service
// ---------------------------------------------------------------------------

// Service is the ranked matchmaking queue. It is safe for concurrent use.
type Service struct {
	rdb            *redis.Client
	ratingClient   ratingv1.RatingServiceClient
	lobbyClient    lobbyv1.LobbyServiceClient
	gameClient     gamev1.GameServiceClient
	matchmaker     *matchmaking.Matchmaker
	queueCfg       matchmaking.QueueConfig
	rankedGameID   string
	asynqClient    *asynq.Client
	asynqInspector *asynq.Inspector
	backfillCfg    BackfillConfig

	// afterSnapshot runs between the queue snapshot and the proposals in
	// FindAndPropose. Tests use it to interleave concurrent queue changes.
	afterSnapshot func()

	// clock replaces time.Now for wait computations in the tick and the
	// backfill scan. Tests use it to simulate time; nil means time.Now.
	clock func() time.Time
}

// New creates a new queue Service. gameID is the game used for ranked
// matchmaking (e.g. "tictactoe", "loveletter"). Pass DefaultRankedGameID
// if you don't need to override it.
func New(
	rdb *redis.Client,
	ratingClient ratingv1.RatingServiceClient,
	lobbyClient lobbyv1.LobbyServiceClient,
	gameClient gamev1.GameServiceClient,
	gameID string,
	asynqClient *asynq.Client,
	asynqInspector *asynq.Inspector,
	opts ...Option,
) *Service {
	if gameID == "" {
		gameID = DefaultRankedGameID
	}
	cfg := matchmaking.DefaultQueueConfig()
	for _, o := range opts {
		o(&cfg)
	}
	return &Service{
		rdb:            rdb,
		ratingClient:   ratingClient,
		lobbyClient:    lobbyClient,
		gameClient:     gameClient,
		matchmaker:     matchmaking.NewMatchmaker(cfg),
		queueCfg:       cfg,
		rankedGameID:   gameID,
		asynqClient:    asynqClient,
		asynqInspector: asynqInspector,
		backfillCfg:    DefaultBackfillConfig(),
	}
}

// Option configures the queue Service.
type Option func(*matchmaking.QueueConfig)

// WithSpreadPerSecond overrides the default spread relaxation rate.
func WithSpreadPerSecond(v float64) Option {
	return func(c *matchmaking.QueueConfig) { c.SpreadPerSecond = v }
}

// ---------------------------------------------------------------------------
// Enqueue / Dequeue
// ---------------------------------------------------------------------------

// JoinResult holds the result of a successful enqueue.
type JoinResult struct {
	// EstimatedWaitSecs is the median recent time-to-match for the ranked
	// game and the player's MMR bracket, or nil while there are too few
	// samples to say.
	EstimatedWaitSecs *int `json:"estimated_wait_secs"`
}

// enqueueScript adds a player to the queue only if they are neither queued
// nor confirming a match. Doing the check and the ZADD in one script closes
// the window where a proposal could land between them.
//
// KEYS: 1 queue sorted set, 2 player meta hash, 3 player match key,
// 4 player in-session key, 5 platform ban guard.
// ARGV: 1 player ID, 2 MMR, 3 joined_at, 4 meta TTL seconds.
// Returns 1 on success, 0 if already queued, -1 if a match is pending, -2 if
// the player is in a ranked session, -3 if the player is banned.
var enqueueScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[5]) == 1 then return -3 end
if redis.call('ZSCORE', KEYS[1], ARGV[1]) then return 0 end
if redis.call('EXISTS', KEYS[3]) == 1 then return -1 end
if redis.call('EXISTS', KEYS[4]) == 1 then return -2 end
redis.call('HSET', KEYS[2], 'joined_at', ARGV[3], 'mmr', ARGV[2])
redis.call('EXPIRE', KEYS[2], ARGV[4])
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[1])
return 1
`)

// Enqueue adds a player to the ranked queue.
// Returns ErrBanned if the player is currently serving a penalty ban.
// Returns ErrNoShowCooldown while a no-show cooldown runs.
// Returns ErrAlreadyQueued if the player is already in the queue.
// Returns ErrMatchPending if the player is confirming a proposed match.
// Returns ErrInSession if the player is still in a ranked session.
// Returns ErrPlatformBanned if the player was banned platform-wide.
// Returns ErrRatingUnavailable if rating-service cannot provide the MMR.
func (s *Service) Enqueue(ctx context.Context, playerID uuid.UUID) (JoinResult, error) {
	// Check for active ban.
	ban, err := s.BanStatus(ctx, playerID)
	if err != nil {
		return JoinResult{}, fmt.Errorf("Enqueue: check ban: %w", err)
	}
	if ban.Banned {
		return JoinResult{}, &ErrBanned{RetryAfterSecs: ban.RetryAfterSecs}
	}
	cooldown, err := s.remaining(ctx, cooldownKey(playerID))
	if err != nil {
		return JoinResult{}, fmt.Errorf("Enqueue: check cooldown: %w", err)
	}
	if cooldown > 0 {
		return JoinResult{}, &ErrNoShowCooldown{RetryAfterSecs: cooldown}
	}

	// Check already queued.
	_, err = s.rdb.ZScore(ctx, keyQueueSortedSet, playerID.String()).Result()
	if err == nil {
		return JoinResult{}, ErrAlreadyQueued
	}
	if !errors.Is(err, redis.Nil) {
		return JoinResult{}, fmt.Errorf("Enqueue: zscore: %w", err)
	}
	pending, err := s.rdb.Exists(ctx, playerMatchKey(playerID)).Result()
	if err != nil {
		return JoinResult{}, fmt.Errorf("Enqueue: player match: %w", err)
	}
	if pending > 0 {
		return JoinResult{}, ErrMatchPending
	}
	// Checked again in the script; this one spares a banned player the
	// rating call (and a 503 instead of 403 when rating-service is down).
	banned, err := s.rdb.Exists(ctx, banGuardKey(playerID)).Result()
	if err != nil {
		return JoinResult{}, fmt.Errorf("Enqueue: ban guard: %w", err)
	}
	if banned > 0 {
		return JoinResult{}, ErrPlatformBanned
	}

	// rating-service already answers DefaultMMR for a player with no rated
	// games, so an error means it is down. Queueing at a guessed MMR would
	// pair the player against the wrong bracket; refuse instead.
	mmr, err := s.lookupMMR(ctx, playerID)
	if err != nil {
		return JoinResult{}, fmt.Errorf("%w: %w", ErrRatingUnavailable, err)
	}

	res, err := s.runEnqueue(ctx, playerID, mmr, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return JoinResult{}, fmt.Errorf("Enqueue: script: %w", err)
	}
	switch res {
	case 0:
		return JoinResult{}, ErrAlreadyQueued
	case -1:
		return JoinResult{}, ErrMatchPending
	case -2:
		return JoinResult{}, ErrInSession
	case -3:
		return JoinResult{}, ErrPlatformBanned
	}

	return JoinResult{EstimatedWaitSecs: s.estimatedWait(ctx, playerID, mmr)}, nil
}

// lookupMMR fetches the player's current MMR from rating-service.
func (s *Service) lookupMMR(ctx context.Context, playerID uuid.UUID) (float64, error) {
	resp, err := s.ratingClient.GetRating(ctx, &ratingv1.GetRatingRequest{
		PlayerId: playerID.String(),
		GameId:   s.rankedGameID,
	})
	if err != nil {
		return 0, err
	}
	return resp.Mmr, nil
}

// runEnqueue runs enqueueScript for one player and returns its result code.
func (s *Service) runEnqueue(ctx context.Context, playerID uuid.UUID, mmr float64, joinedAt string) (int, error) {
	return enqueueScript.Run(ctx, s.rdb,
		[]string{
			keyQueueSortedSet, metaKey(playerID), playerMatchKey(playerID),
			inSessionKey(playerID), banGuardKey(playerID),
		},
		playerID.String(),
		strconv.FormatFloat(mmr, 'f', -1, 64),
		joinedAt,
		int(QueueMetaTTL.Seconds()),
	).Int()
}

// dequeueScript removes the queue entry and its metadata together. Done in
// two commands, an Enqueue landing between them lost its fresh metadata and
// left the player queued without a join time.
//
// KEYS: 1 queue sorted set, 2 player meta hash. ARGV: 1 player ID.
var dequeueScript = redis.NewScript(`
local removed = redis.call('ZREM', KEYS[1], ARGV[1])
if removed == 1 then redis.call('DEL', KEYS[2]) end
return removed
`)

// Dequeue removes a player from the ranked queue.
// No-op if the player is not currently queued — returns (false, nil).
func (s *Service) Dequeue(ctx context.Context, playerID uuid.UUID) (bool, error) {
	removed, err := dequeueScript.Run(ctx, s.rdb,
		[]string{keyQueueSortedSet, metaKey(playerID)}, playerID.String()).Int()
	if err != nil {
		return false, fmt.Errorf("Dequeue: %w", err)
	}
	return removed > 0, nil
}

// RemoveBanned handles a platform ban (player.banned): it blocks the player
// from queueing for the rest of their access token's life, removes them from
// the queue, and cancels a proposal they are confirming. The opponent of that
// proposal is re-queued if they had accepted, otherwise told it is cancelled;
// nobody takes a decline strike. expiresAt is nil for a permanent ban.
// Returns whether the player was queued or confirming a match.
func (s *Service) RemoveBanned(ctx context.Context, playerID uuid.UUID, expiresAt *time.Time) (bool, error) {
	ttl := sharedmw.JWTTTL
	if expiresAt != nil {
		left := time.Until(*expiresAt)
		if left <= 0 {
			// Already over (a late redelivery): nothing to block.
			return false, nil
		}
		ttl = min(ttl, left)
	}
	if err := s.rdb.Set(ctx, banGuardKey(playerID), "1", ttl).Err(); err != nil {
		return false, fmt.Errorf("RemoveBanned: guard: %w", err)
	}

	removed, err := s.Dequeue(ctx, playerID)
	if err != nil {
		return false, fmt.Errorf("RemoveBanned: %w", err)
	}
	if removed {
		s.publishToPlayer(ctx, playerID, sharedws.Event{
			Type:    sharedws.EventQueueLeft,
			Payload: map[string]any{"reason": "banned"},
		})
	}

	matchIDStr, err := s.rdb.Get(ctx, playerMatchKey(playerID)).Result()
	if errors.Is(err, redis.Nil) {
		return removed, nil
	}
	if err != nil {
		return removed, fmt.Errorf("RemoveBanned: player match: %w", err)
	}
	matchID, err := uuid.Parse(matchIDStr)
	if err != nil {
		return removed, nil
	}
	fields, err := s.claimForLeaver(ctx, playerID, matchID)
	if errors.Is(err, ErrMatchNotFound) || errors.Is(err, ErrNotMatchParticipant) {
		return removed, nil
	}
	if err != nil {
		return removed, fmt.Errorf("RemoveBanned: %w", err)
	}
	s.releaseOpponent(ctx, matchID, playerID, fields, "opponent_left")
	s.publishToPlayer(ctx, playerID, sharedws.Event{
		Type:    sharedws.EventMatchCancelled,
		Payload: map[string]any{"match_id": matchID, "reason": "banned"},
	})
	return true, nil
}

// ---------------------------------------------------------------------------
// Match confirmation
// ---------------------------------------------------------------------------

// Accept records that playerID accepts the proposed match.
// If both players have accepted, the room is created, the session is started,
// and match_ready is published to both players via Redis.
// Returns ErrMatchNotFound if the match has already expired or been resolved.
// Returns ErrMatchStartFailed if the match could not be started; both players
// are then back in the queue with their original wait time.
func (s *Service) Accept(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) error {
	raw, err := acceptScript.Run(ctx, s.rdb,
		[]string{pendingKey(matchID), shadowKey(matchID)}, playerID.String()).Slice()
	if err != nil {
		return fmt.Errorf("Accept: script: %w", err)
	}
	code, fields := scriptResult(raw)
	switch code {
	case 0:
		return ErrMatchNotFound
	case -1:
		return ErrNotMatchParticipant
	case 1:
		// Still waiting on the other player.
		return nil
	}

	// Both accepted. The script already deleted the pending and shadow
	// records, so this call alone owns the match.
	s.cancelExpiry(matchID)
	pA, pB := proposalPlayers(fields)

	// The pending record is already gone, so a client disconnect must not
	// abort the start halfway; bound it with its own timeout instead.
	startCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), matchStartTimeout)
	defer cancel()
	if err := s.startMatch(startCtx, pA.playerID, pB.playerID, pA.mmr, pB.mmr); err != nil {
		// The pending record and expiry task are gone, so nothing else will
		// resolve this match. Put both players back where they were.
		s.recoverFailedMatch(context.WithoutCancel(ctx), matchID, []requeueEntry{pA, pB}, err)
		return fmt.Errorf("%w: %w", ErrMatchStartFailed, err)
	}
	// startCtx can be done here: a start that ran out its deadline can still
	// succeed (see cancelRankedRoom).
	s.clearPlayerMatch(context.WithoutCancel(ctx), matchID, pA.playerID, pB.playerID)
	s.recordTimeToMatch(context.WithoutCancel(ctx), time.Now(), pA, pB)
	return nil
}

// acceptScript records an acceptance and, when it completes the pair, claims
// the match by deleting the pending and shadow records in the same step. A
// write after another path resolved the match would recreate those hashes
// without a TTL, so nothing is written unless the pending record exists.
//
// KEYS: 1 pending, 2 shadow. ARGV: 1 player ID.
// Returns {0} if the match is gone, {-1} if the player is not in it, {1} if
// the other player has not accepted yet, {2, fields} if both accepted (the
// pending record's fields as a flat list).
var acceptScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return {0} end
local field
if redis.call('HGET', KEYS[1], 'player_a') == ARGV[1] then
  field = 'accepted_a'
elseif redis.call('HGET', KEYS[1], 'player_b') == ARGV[1] then
  field = 'accepted_b'
else
  return {-1}
end
redis.call('HSET', KEYS[1], field, '1')
if redis.call('EXISTS', KEYS[2]) == 1 then redis.call('HSET', KEYS[2], field, '1') end
if redis.call('HGET', KEYS[1], 'accepted_a') ~= '1' or redis.call('HGET', KEYS[1], 'accepted_b') ~= '1' then
  return {1}
end
local fields = redis.call('HGETALL', KEYS[1])
redis.call('DEL', KEYS[1], KEYS[2])
return {2, fields}
`)

// declineScript claims a pending match for a participant who walks away
// (decline or platform ban): it deletes the pending and shadow records and
// returns the pending fields, so a concurrent accept either landed before
// (and is visible in the fields) or finds the match gone.
//
// KEYS: 1 pending, 2 shadow. ARGV: 1 player ID.
// Returns {0} if the match is gone, {-1} if the player is not in it,
// {1, fields} once claimed.
var declineScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return {0} end
if redis.call('HGET', KEYS[1], 'player_a') ~= ARGV[1] and redis.call('HGET', KEYS[1], 'player_b') ~= ARGV[1] then
  return {-1}
end
local fields = redis.call('HGETALL', KEYS[1])
redis.call('DEL', KEYS[1], KEYS[2])
return {1, fields}
`)

// claimExpiredScript claims a match for the expiry task: it returns the
// shadow fields and deletes both records. Deleting the pending record too
// matters if the task fires before the record's own TTL: an accept after
// that must not start a match the task already resolved.
//
// KEYS: 1 pending, 2 shadow. Returns the shadow fields (empty if resolved).
var claimExpiredScript = redis.NewScript(`
local fields = redis.call('HGETALL', KEYS[2])
redis.call('DEL', KEYS[1], KEYS[2])
return fields
`)

// scriptResult splits a {code, fields?} script reply.
func scriptResult(raw []any) (int64, map[string]string) {
	if len(raw) == 0 {
		return 0, nil
	}
	code, _ := raw[0].(int64)
	if len(raw) < 2 {
		return code, nil
	}
	flat, _ := raw[1].([]any)
	return code, flatToMap(flat)
}

// flatToMap turns an HGETALL reply from a script into a map.
func flatToMap(flat []any) map[string]string {
	out := make(map[string]string, len(flat)/2)
	for i := 0; i+1 < len(flat); i += 2 {
		k, _ := flat[i].(string)
		v, _ := flat[i+1].(string)
		out[k] = v
	}
	return out
}

// proposalPlayers reads both players of a pending or shadow record. MMR is 0
// when the record predates the mmr_* shadow fields.
func proposalPlayers(fields map[string]string) (a, b requeueEntry) {
	a.playerID, _ = uuid.Parse(fields["player_a"])
	b.playerID, _ = uuid.Parse(fields["player_b"])
	a.mmr, _ = strconv.ParseFloat(fields["mmr_a"], 64)
	b.mmr, _ = strconv.ParseFloat(fields["mmr_b"], 64)
	a.joinedAt, b.joinedAt = fields["joined_a"], fields["joined_b"]
	return a, b
}

// matchStartTimeout bounds CreateRankedRoom plus StartSession.
const matchStartTimeout = 10 * time.Second

// requeueEntry is a player to put back in the queue with their original
// MMR and join time, so a failed match start does not cost them priority.
type requeueEntry struct {
	playerID uuid.UUID
	mmr      float64
	joinedAt string // RFC 3339; empty means "now"
}

// recoverFailedMatch returns both players of a match that could not be
// started to the queue, keeping their original wait time, and tells them so.
func (s *Service) recoverFailedMatch(ctx context.Context, matchID uuid.UUID, players []requeueEntry, cause error) {
	slog.ErrorContext(ctx, "queue: match start failed, re-queueing players",
		"match_id", matchID, "error", cause)

	for _, p := range players {
		s.clearPlayerMatch(ctx, matchID, p.playerID)
		s.requeue(ctx, matchID, p, "match_start_failed", "server_error")
	}
}

// requeue puts a player whose proposal fell through without their fault back
// in the queue with their original MMR and join time, and sends queue_joined
// with reason. A player who cannot go back gets match_cancelled with
// cancelReason instead, so no client is left on the "Match found" prompt:
//
//   - A backfill bot: bot-runner only queues on an activation and does not
//     answer a second match_found, so a re-queued bot would sit in the queue
//     and time out the next human it is paired with.
//   - A player banned or in a session in the meantime.
//
// A player who already queued again on their own gets no event.
func (s *Service) requeue(ctx context.Context, matchID uuid.UUID, p requeueEntry, reason, cancelReason string) {
	cancel := func() {
		s.publishToPlayer(ctx, p.playerID, sharedws.Event{
			Type:    sharedws.EventMatchCancelled,
			Payload: map[string]any{"match_id": matchID, "reason": cancelReason},
		})
	}

	isBot, err := s.rdb.SIsMember(ctx, keyBotKnown, p.playerID.String()).Result()
	if err != nil {
		// Fail closed: a human told the match is cancelled just queues
		// again, a re-queued bot times out the next human it meets.
		slog.ErrorContext(ctx, "queue: bot lookup before re-queue", "player_id", p.playerID, "error", err)
		cancel()
		return
	}
	if isBot {
		cancel()
		return
	}

	mmr := p.mmr
	if mmr == 0 {
		// Shadow record written before it carried the MMR.
		if mmr, err = s.lookupMMR(ctx, p.playerID); err != nil {
			slog.ErrorContext(ctx, "queue: rating lookup for re-queue", "player_id", p.playerID, "error", err)
			cancel()
			return
		}
	}
	joinedAt := p.joinedAt
	if _, err := time.Parse(time.RFC3339, joinedAt); err != nil {
		joinedAt = time.Now().UTC().Format(time.RFC3339)
	}
	res, err := s.runEnqueue(ctx, p.playerID, mmr, joinedAt)
	if err != nil {
		slog.ErrorContext(ctx, "queue: re-queue", "match_id", matchID, "player_id", p.playerID, "error", err)
		cancel()
		return
	}
	switch res {
	case 1:
		s.publishToPlayer(ctx, p.playerID, sharedws.Event{
			Type:    sharedws.EventQueueJoined,
			Payload: map[string]any{"match_id": matchID, "reason": reason},
		})
	case 0:
		// Already queued again on their own: nothing to restore.
	default:
		cancel()
	}
}

// Decline records that playerID has declined the proposed match.
// The other player is re-queued if they had accepted, or told the match is
// cancelled if they had not answered yet.
// The declining player receives a penalty and may be banned.
func (s *Service) Decline(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) error {
	fields, err := s.claimForLeaver(ctx, playerID, matchID)
	if err != nil {
		return err
	}
	s.releaseOpponent(ctx, matchID, playerID, fields, "opponent_declined")

	// Apply penalty to the declining player.
	if err := s.recordDecline(ctx, playerID); err != nil {
		slog.ErrorContext(ctx, "queue: recordDecline", "player_id", playerID, "error", err)
	}

	s.publishToPlayer(ctx, playerID, sharedws.Event{
		Type:    sharedws.EventQueueLeft,
		Payload: map[string]any{"match_id": matchID, "reason": "declined"},
	})

	return nil
}

// claimForLeaver claims matchID on behalf of a participant who walks away
// from it, cancels its expiry task and releases both players' match keys.
func (s *Service) claimForLeaver(ctx context.Context, playerID, matchID uuid.UUID) (map[string]string, error) {
	raw, err := declineScript.Run(ctx, s.rdb,
		[]string{pendingKey(matchID), shadowKey(matchID)}, playerID.String()).Slice()
	if err != nil {
		return nil, fmt.Errorf("claim match: %w", err)
	}
	code, fields := scriptResult(raw)
	switch code {
	case 0:
		return nil, ErrMatchNotFound
	case -1:
		return nil, ErrNotMatchParticipant
	}
	s.cancelExpiry(matchID)
	a, b := proposalPlayers(fields)
	s.clearPlayerMatch(ctx, matchID, a.playerID, b.playerID)
	return fields, nil
}

// releaseOpponent handles the player left behind when leaver walks away
// from a claimed match: re-queued if they had accepted, otherwise told the
// match is cancelled.
func (s *Service) releaseOpponent(ctx context.Context, matchID, leaver uuid.UUID, fields map[string]string, reason string) {
	a, b := proposalPlayers(fields)
	other, accepted := b, fields["accepted_b"] == "1"
	if leaver == b.playerID {
		other, accepted = a, fields["accepted_a"] == "1"
	}
	if accepted {
		s.requeue(ctx, matchID, other, reason, reason)
		return
	}
	s.publishToPlayer(ctx, other.playerID, sharedws.Event{
		Type:    sharedws.EventMatchCancelled,
		Payload: map[string]any{"match_id": matchID, "reason": reason},
	})
}

// ---------------------------------------------------------------------------
// FindAndPropose — called by the background ticker
// ---------------------------------------------------------------------------

// Tick runs one matchmaking pass: proposals, then bot backfill. Every
// instance calls it on its ticker; only the one that acquires queue:lock does
// any work, so the backfill detector never runs on two instances at once
// (two instances could otherwise activate two bots for the same human).
func (s *Service) Tick(ctx context.Context) {
	release, ok := s.acquireLock(ctx)
	if !ok {
		return
	}
	defer release()
	s.proposeMatches(ctx)
	s.BackfillScan(ctx)
}

// FindAndPropose acquires the distributed lock, pulls the current queue from
// Redis, runs the in-memory matchmaker, and writes pending confirmation
// records for each proposed match.
// It is safe to call concurrently from multiple instances — only the
// instance that acquires the lock does work.
func (s *Service) FindAndPropose(ctx context.Context) {
	release, ok := s.acquireLock(ctx)
	if !ok {
		return
	}
	defer release()
	s.proposeMatches(ctx)
}

// acquireLock takes queue:lock. The token lets the release delete only our
// own lock: a tick that outlives lockTTL must not delete the lock another
// instance acquired after ours expired.
func (s *Service) acquireLock(ctx context.Context) (release func(), ok bool) {
	token := uuid.NewString()
	ok, err := s.rdb.SetNX(ctx, keyMatchmakeLock, token, lockTTL).Result() //nolint:staticcheck // SetNX is the idiomatic atomic lock primitive; SET ... NX would add noise without functional benefit
	if err != nil || !ok {
		return nil, false // another instance is processing
	}
	return func() {
		if err := delIfEqualsScript.Run(ctx, s.rdb, []string{keyMatchmakeLock}, token).Err(); err != nil {
			slog.ErrorContext(ctx, "queue: release matchmaking lock", "error", err)
		}
	}, true
}

// proposeMatches runs the matchmaker on a snapshot of the queue and proposes
// the pairs it finds. The caller holds queue:lock.
func (s *Service) proposeMatches(ctx context.Context) {
	// Snapshot the queue.
	members, err := s.rdb.ZRangeWithScores(ctx, keyQueueSortedSet, 0, -1).Result()
	if err != nil {
		slog.ErrorContext(ctx, "queue: FindAndPropose: zrange", "error", err)
		return
	}
	// No early return on a single member: a lone entry past the max wait
	// must still be evicted.

	// A bot reserved for a human by the backfill scan is kept out of the
	// matchmaker: it is there for that human only, and is paired with them
	// below. Left in, it could be paired with another human within the
	// spread and leave its own human waiting on a reservation.
	reservations := s.queuedReservations(ctx)

	// Rebuild the in-memory matchmaker from the Redis snapshot.
	mm := matchmaking.NewMatchmaker(s.queueCfg)
	snapshot := make(map[string]float64, len(members))

	for _, z := range members {
		playerIDStr := z.Member.(string)
		mmr := z.Score

		// Fetch join time from metadata hash.
		joinedAtStr, err := s.rdb.HGet(ctx, keyQueueMeta+playerIDStr, "joined_at").Result()
		if errors.Is(err, redis.Nil) {
			// The metadata expired: the player waited past QueueMetaTTL.
			s.evictExpired(ctx, playerIDStr)
			continue
		}
		joinedAt := s.now()
		if err == nil {
			if t, err := time.Parse(time.RFC3339, joinedAtStr); err == nil {
				joinedAt = t
			}
		}

		snapshot[playerIDStr] = mmr
		if _, ok := reservations[playerIDStr]; ok {
			continue
		}
		p := rating.NewPlayer(playerIDStr)
		p.MMR = mmr
		mm.EnqueueAt(p, joinedAt)
	}

	if len(snapshot) < 2 {
		return
	}

	if s.afterSnapshot != nil {
		s.afterSnapshot()
	}

	matches := mm.FindMatches(s.now())
	for _, match := range matches {
		if len(match.Teams) != 2 || len(match.Teams[0]) != 1 || len(match.Teams[1]) != 1 {
			slog.WarnContext(ctx, "queue: unexpected match shape, skipping")
			continue
		}
		a, b := match.Teams[0][0], match.Teams[1][0]
		delete(snapshot, a.ID)
		delete(snapshot, b.ID)
		s.propose(ctx, a.ID, b.ID, a.MMR, b.MMR, match.Quality)
	}

	s.proposeBackfillPairs(ctx, snapshot, reservations)
}

// now is the service's clock.
func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// queuedReservations returns the backfill reservations (bot ID -> human ID)
// of every known bot. A Redis error yields none: the bots then go through the
// matchmaker like anyone else for this tick.
func (s *Service) queuedReservations(ctx context.Context) map[string]string {
	bots, err := s.rdb.SMembers(ctx, keyBotKnown).Result()
	if err != nil {
		slog.ErrorContext(ctx, "queue: backfill reservation bot lookup", "error", err)
		return nil
	}
	res, err := s.backfillReservations(ctx, bots)
	if err != nil {
		slog.ErrorContext(ctx, "queue: backfill reservation lookup", "error", err)
		return nil
	}
	return res
}

// proposeBackfillPairs pairs each queued reserved bot with the human it was
// reserved for, when that human is unmatched too. This pair skips the
// spread: the bot was picked as the closest MMR available, and a human
// waiting past the backfill threshold with no human opponent in reach should
// get that game even when the gap is wider than the spread. Human-human
// pairs went through the matchmaker first, so a human who fits another human
// is paired with them instead, and the backfill scan then releases the bot.
// left maps the unmatched player IDs to their MMR; reservations maps bot ID
// to human ID.
func (s *Service) proposeBackfillPairs(ctx context.Context, left map[string]float64, reservations map[string]string) {
	bots := make([]string, 0, len(reservations))
	for botID := range reservations {
		bots = append(bots, botID)
	}
	sort.Strings(bots)
	for _, botID := range bots {
		humanID := reservations[botID]
		botMMR, ok := left[botID]
		if !ok {
			continue
		}
		humanMMR, ok := left[humanID]
		if !ok {
			// The human was matched this tick, or left the queue.
			continue
		}
		if !s.propose(ctx, humanID, botID, humanMMR, botMMR, s.pairQuality(humanMMR, botMMR)) {
			continue
		}
		delete(left, humanID)
		delete(left, botID)
		if err := s.rdb.Del(ctx, keyBackfillPair+botID).Err(); err != nil {
			slog.WarnContext(ctx, "queue: clear backfill pair", "bot", botID, "error", err)
		}
	}
}

// pairQuality scores a 1v1 pair the matchmaker did not form, against the
// zero-wait spread, so match_found carries a comparable quality.
func (s *Service) pairQuality(mmrA, mmrB float64) float64 {
	if s.queueCfg.BaseSpread <= 0 {
		return 0
	}
	return max(0, min(1, 1-math.Abs(mmrA-mmrB)/s.queueCfg.BaseSpread))
}

// propose claims two queued players for a match, schedules its expiry and
// sends match_found to both. It returns false when either player was gone
// or the claim failed.
func (s *Service) propose(ctx context.Context, pAStr, pBStr string, mmrA, mmrB, quality float64) bool {
	pA, err := uuid.Parse(pAStr)
	if err != nil {
		return false
	}
	pB, err := uuid.Parse(pBStr)
	if err != nil {
		return false
	}

	matchID := uuid.New()
	claimed, err := proposeScript.Run(ctx, s.rdb,
		[]string{
			keyQueueSortedSet, metaKey(pA), metaKey(pB),
			pendingKey(matchID), shadowKey(matchID),
			playerMatchKey(pA), playerMatchKey(pB),
		},
		pAStr, pBStr, matchID.String(),
		strconv.FormatFloat(mmrA, 'f', -1, 64),
		strconv.FormatFloat(mmrB, 'f', -1, 64),
		ConfirmationWindowSecs, int(shadowTTL.Seconds()), int(playerMatchTTL.Seconds()),
	).Int()
	if err != nil {
		slog.ErrorContext(ctx, "queue: propose match", "match_id", matchID, "error", err)
		return false
	}
	if claimed == 0 {
		// One of the players left the queue (or was claimed elsewhere)
		// after the snapshot. The other stays queued for the next tick.
		slog.InfoContext(ctx, "queue: proposal skipped, player no longer queued",
			"player_a", pAStr, "player_b", pBStr)
		return false
	}

	payload := matchFoundPayload(matchID, quality)
	s.scheduleExpiry(matchID)

	s.publishToPlayer(ctx, pA, sharedws.Event{Type: sharedws.EventMatchFound, Payload: payload})
	s.publishToPlayer(ctx, pB, sharedws.Event{Type: sharedws.EventMatchFound, Payload: payload})

	slog.InfoContext(ctx, "queue: proposed match",
		"match_id", matchID,
		"player_a", pAStr,
		"player_b", pBStr,
		"quality", quality,
	)
	return true
}

// proposeScript claims both players for a match in one atomic step: it
// re-validates that both are still queued and not confirming another match,
// removes them from the queue, and writes the pending, shadow and per-player
// match keys. The pending and shadow records keep each player's MMR and
// joined_at so whoever goes back to the queue keeps their wait time. Returns 1 if the match was created, 0 if either player was gone.
//
// KEYS: 1 queue, 2 meta A, 3 meta B, 4 pending, 5 shadow, 6 player match A,
// 7 player match B.
// ARGV: 1 player A, 2 player B, 3 match ID, 4 MMR A, 5 MMR B,
// 6 confirmation TTL seconds, 7 shadow TTL seconds, 8 player match TTL
// seconds.
var proposeScript = redis.NewScript(`
if not redis.call('ZSCORE', KEYS[1], ARGV[1]) or not redis.call('ZSCORE', KEYS[1], ARGV[2]) then
  return 0
end
if redis.call('EXISTS', KEYS[6]) == 1 or redis.call('EXISTS', KEYS[7]) == 1 then
  return 0
end
local joined_a = redis.call('HGET', KEYS[2], 'joined_at') or ''
local joined_b = redis.call('HGET', KEYS[3], 'joined_at') or ''
redis.call('ZREM', KEYS[1], ARGV[1], ARGV[2])
redis.call('DEL', KEYS[2], KEYS[3])
redis.call('HSET', KEYS[4], 'player_a', ARGV[1], 'player_b', ARGV[2],
  'accepted_a', '0', 'accepted_b', '0', 'mmr_a', ARGV[4], 'mmr_b', ARGV[5],
  'joined_a', joined_a, 'joined_b', joined_b)
redis.call('EXPIRE', KEYS[4], ARGV[6])
redis.call('HSET', KEYS[5], 'player_a', ARGV[1], 'player_b', ARGV[2],
  'accepted_a', '0', 'accepted_b', '0', 'mmr_a', ARGV[4], 'mmr_b', ARGV[5],
  'joined_a', joined_a, 'joined_b', joined_b)
redis.call('EXPIRE', KEYS[5], ARGV[7])
redis.call('SET', KEYS[6], ARGV[3], 'EX', ARGV[8])
redis.call('SET', KEYS[7], ARGV[3], 'EX', ARGV[8])
return 1
`)

// evictScript removes a queue entry only if its metadata is still missing,
// so a player who re-queued since the snapshot is left alone.
//
// KEYS: 1 queue sorted set, 2 player meta hash. ARGV: 1 player ID.
var evictScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end
return redis.call('ZREM', KEYS[1], ARGV[1])
`)

// evictExpired drops a queue entry whose metadata expired and tells the
// player, whose client otherwise keeps showing the search.
func (s *Service) evictExpired(ctx context.Context, playerIDStr string) {
	playerID, err := uuid.Parse(playerIDStr)
	if err != nil {
		return
	}
	removed, err := evictScript.Run(ctx, s.rdb,
		[]string{keyQueueSortedSet, metaKey(playerID)}, playerIDStr).Int()
	if err != nil {
		slog.ErrorContext(ctx, "queue: evict expired entry", "player_id", playerIDStr, "error", err)
		return
	}
	if removed == 0 {
		return
	}
	slog.InfoContext(ctx, "queue: evicted entry past max wait", "player_id", playerIDStr)
	s.publishToPlayer(ctx, playerID, sharedws.Event{
		Type:    sharedws.EventQueueLeft,
		Payload: map[string]any{"reason": "queue_timeout"},
	})
}

// delIfEqualsScript deletes KEYS[1] only if its value is ARGV[1].
var delIfEqualsScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0
`)

// clearPlayerMatch releases the per-player match keys once matchID is
// resolved, so both players can queue again. A key that already points at a
// newer match is left alone.
func (s *Service) clearPlayerMatch(ctx context.Context, matchID uuid.UUID, players ...uuid.UUID) {
	for _, p := range players {
		if err := delIfEqualsScript.Run(ctx, s.rdb, []string{playerMatchKey(p)}, matchID.String()).Err(); err != nil {
			slog.ErrorContext(ctx, "queue: clear player match", "match_id", matchID, "player_id", p, "error", err)
		}
	}
}

// scheduleExpiry enqueues an Asynq task that fires after the confirmation
// window expires. Replaces Redis keyspace notifications.
func (s *Service) scheduleExpiry(matchID uuid.UUID) {
	payload, _ := json.Marshal(map[string]string{"match_id": matchID.String()})
	task := asynq.NewTask(TypeMatchExpiry, payload)

	// Delete any existing task first (idempotent reschedule).
	if s.asynqInspector != nil {
		_ = s.asynqInspector.DeleteTask(asynqQueue, expiryTaskID(matchID))
	}

	if s.asynqClient != nil {
		if _, err := s.asynqClient.Enqueue(task,
			asynq.TaskID(expiryTaskID(matchID)),
			asynq.ProcessIn(ConfirmationWindowSecs*time.Second),
			asynq.MaxRetry(3),
			asynq.Queue(asynqQueue),
		); err != nil {
			slog.Error("queue: schedule expiry failed", "match_id", matchID, "error", err)
		}
	}
}

// cancelExpiry removes the pending expiry task for a resolved match.
func (s *Service) cancelExpiry(matchID uuid.UUID) {
	if s.asynqInspector != nil {
		if err := s.asynqInspector.DeleteTask(asynqQueue, expiryTaskID(matchID)); isDeleteFailure(err) {
			slog.Error("queue: cancel expiry failed", "match_id", matchID, "error", err)
		}
	}
}

// isDeleteFailure reports whether a DeleteTask error is worth logging.
// Inspector wraps its sentinels, so they must be matched with errors.Is. A
// missing task or queue just means there was nothing to delete.
func isDeleteFailure(err error) bool {
	if err == nil {
		return false
	}
	return !errors.Is(err, asynq.ErrTaskNotFound) && !errors.Is(err, asynq.ErrQueueNotFound)
}

// HandleMatchExpiry is the Asynq handler for match expiry tasks.
func (s *Service) HandleMatchExpiry(ctx context.Context, task *asynq.Task) error {
	var p struct {
		MatchID string `json:"match_id"`
	}
	if err := json.Unmarshal(task.Payload(), &p); err != nil {
		return fmt.Errorf("unmarshal match expiry payload: %w", err)
	}
	matchID, err := uuid.Parse(p.MatchID)
	if err != nil {
		return fmt.Errorf("invalid match_id: %w", err)
	}
	// A Redis error leaves the proposal unresolved; returning it lets Asynq
	// retry. The claim is atomic, so a retry cannot act twice. The task's
	// cancellation is dropped so a shutdown does not cut the penalties short.
	return s.handleMatchExpiry(context.WithoutCancel(ctx), matchID)
}

// handleMatchExpiry resolves a proposal whose confirmation window passed.
// It claims the shadow record to see who accepted and applies targeted
// penalties.
func (s *Service) handleMatchExpiry(ctx context.Context, matchID uuid.UUID) error {
	flat, err := claimExpiredScript.Run(ctx, s.rdb,
		[]string{pendingKey(matchID), shadowKey(matchID)}).Slice()
	if err != nil {
		return fmt.Errorf("claim expired match %s: %w", matchID, err)
	}
	fields := flatToMap(flat)
	if len(fields) == 0 {
		// Already resolved by accept or decline.
		slog.DebugContext(ctx, "queue: expired match already resolved", "match_id", matchID)
		return nil
	}

	a, b := proposalPlayers(fields)
	s.clearPlayerMatch(ctx, matchID, a.playerID, b.playerID)
	acceptedA := fields["accepted_a"] == "1"
	acceptedB := fields["accepted_b"] == "1"

	switch {
	case acceptedA && !acceptedB:
		s.requeue(ctx, matchID, a, "opponent_timeout", "opponent_timeout")
		s.penalizeTimeout(ctx, matchID, b.playerID)
		slog.InfoContext(ctx, "queue: match expired", "match_id", matchID, "acceptor", a.playerID, "timed_out", b.playerID)

	case !acceptedA && acceptedB:
		s.requeue(ctx, matchID, b, "opponent_timeout", "opponent_timeout")
		s.penalizeTimeout(ctx, matchID, a.playerID)
		slog.InfoContext(ctx, "queue: match expired", "match_id", matchID, "acceptor", b.playerID, "timed_out", a.playerID)

	default:
		// Neither accepted (accept deletes the shadow in the same step that
		// completes the pair, so both-accepted never reaches here): no
		// penalty, notify both.
		for _, p := range []uuid.UUID{a.playerID, b.playerID} {
			s.publishToPlayer(ctx, p, sharedws.Event{
				Type:    sharedws.EventMatchCancelled,
				Payload: map[string]any{"match_id": matchID, "reason": "timeout"},
			})
		}
		slog.InfoContext(ctx, "queue: match expired (no acceptor)", "match_id", matchID)
	}
	return nil
}

// penalizeTimeout records a decline-equivalent penalty for a player who
// let a match confirmation expire without responding.
func (s *Service) penalizeTimeout(ctx context.Context, matchID, playerID uuid.UUID) {
	if err := s.recordDecline(ctx, playerID); err != nil {
		slog.ErrorContext(ctx, "queue: penalize timeout", "player_id", playerID, "error", err)
	}
	s.publishToPlayer(ctx, playerID, sharedws.Event{
		Type:    sharedws.EventMatchCancelled,
		Payload: map[string]any{"match_id": matchID, "reason": "timeout_penalty"},
	})
}

// ---------------------------------------------------------------------------
// Ban system
// ---------------------------------------------------------------------------

// BanInfo describes a player's current ban status.
type BanInfo struct {
	Banned         bool `json:"banned"`
	RetryAfterSecs int  `json:"retry_after_secs,omitempty"`
}

// BanStatus returns the current ban status for a player.
func (s *Service) BanStatus(ctx context.Context, playerID uuid.UUID) (BanInfo, error) {
	val, err := s.rdb.Get(ctx, banKey(playerID)).Result()
	if errors.Is(err, redis.Nil) {
		return BanInfo{Banned: false}, nil
	}
	if err != nil {
		return BanInfo{}, fmt.Errorf("BanStatus: %w", err)
	}
	ttl, err := s.rdb.TTL(ctx, banKey(playerID)).Result()
	if err != nil || ttl <= 0 {
		return BanInfo{Banned: false}, nil
	}
	_ = val
	return BanInfo{
		Banned:         true,
		RetryAfterSecs: int(ttl.Seconds()),
	}, nil
}

// recordDecline appends a decline timestamp, prunes old entries outside the
// penalty window, and issues a ban if the threshold is reached.
func (s *Service) recordDecline(ctx context.Context, playerID uuid.UUID) error {
	key := declinesKey(playerID)
	now := time.Now().UTC().Format(time.RFC3339)

	pipe := s.rdb.Pipeline()
	pipe.RPush(ctx, key, now)
	pipe.Expire(ctx, key, DeclinePenaltyWindow)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("recordDecline: push: %w", err)
	}

	entries, err := s.rdb.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		return fmt.Errorf("recordDecline: lrange: %w", err)
	}

	windowStart := time.Now().Add(-DeclinePenaltyWindow)
	recentCount := 0
	for _, e := range entries {
		t, err := time.Parse(time.RFC3339, e)
		if err != nil {
			continue
		}
		if t.After(windowStart) {
			recentCount++
		}
	}

	if recentCount < DeclinePenaltyThreshold {
		return nil
	}

	offense := recentCount / DeclinePenaltyThreshold
	banDuration := BanDurationForOffense(offense)

	pipe2 := s.rdb.Pipeline()
	pipe2.Set(ctx, banKey(playerID), "1", banDuration)
	pipe2.Del(ctx, key) // reset decline list after issuing a ban
	if _, err := pipe2.Exec(ctx); err != nil {
		return fmt.Errorf("recordDecline: ban: %w", err)
	}

	slog.WarnContext(ctx, "queue: player banned", "player_id", playerID, "duration", banDuration, "offense", offense)
	return nil
}

// BanDurationForOffense returns the ban duration for a given offense number.
// Formula: min(BanBaseMinutes * BanExponentBase^(offense-1), BanMaxMinutes) minutes.
func BanDurationForOffense(offense int) time.Duration {
	if offense < 1 {
		offense = 1
	}
	minutes := float64(BanBaseMinutes) * math.Pow(BanExponentBase, float64(offense-1))
	if minutes > BanMaxMinutes {
		minutes = BanMaxMinutes
	}
	return time.Duration(minutes) * time.Minute
}

// ---------------------------------------------------------------------------
// startMatch — called when both players have accepted
// ---------------------------------------------------------------------------

func (s *Service) startMatch(ctx context.Context, playerA, playerB uuid.UUID, mmrA, mmrB float64) error {
	// Create a private ranked room via game-server's lobby.v1 gRPC.
	roomResp, err := s.lobbyClient.CreateRankedRoom(ctx, &lobbyv1.CreateRankedRoomRequest{
		PlayerAId: playerA.String(),
		PlayerBId: playerB.String(),
		GameId:    s.rankedGameID,
		MmrA:      mmrA,
		MmrB:      mmrB,
	})
	if err != nil {
		return fmt.Errorf("startMatch: create ranked room: %w", err)
	}

	// Start the session via game-server's game.v1 gRPC.
	sessionResp, err := s.gameClient.StartSession(ctx, &gamev1.StartSessionRequest{
		RoomId: roomResp.RoomId,
		GameId: s.rankedGameID,
		Mode:   "ranked",
	})
	if err != nil {
		// AlreadyExists: another start got to the room first, so a game
		// already runs in it. The error does not carry its id.
		// CancelRankedRoom finds it: it never deletes a room whose game
		// started and answers the session only when it is ranked, which is
		// the only session taken as this match's game. With no answer (a
		// casual start, or the lookup failed) the players are re-queued.
		alreadyStarted := status.Code(err) == codes.AlreadyExists
		sessionID := s.cancelRankedRoom(ctx, roomResp.RoomId)
		if sessionID == "" {
			return fmt.Errorf("startMatch: start session for room %s: %w", roomResp.RoomId, err)
		}
		if alreadyStarted {
			slog.InfoContext(ctx, "queue: ranked room already started, handing its session to the players",
				"room_id", roomResp.RoomId, "session_id", sessionID)
		} else {
			// The call failed on our side (typically our deadline), but
			// game-server finished the start: the players have a game
			// waiting, so hand it to them instead of re-queueing them.
			slog.WarnContext(ctx, "queue: start session failed but the session started, handing it to the players",
				"room_id", roomResp.RoomId, "session_id", sessionID, "error", err)
		}
		// ctx may be done (the start used up its deadline).
		s.announceMatch(context.WithoutCancel(ctx), roomResp.RoomId, sessionID, playerA, playerB)
		return nil
	}

	s.announceMatch(ctx, roomResp.RoomId, sessionResp.SessionId, playerA, playerB)
	return nil
}

// matchFoundPayload is the match_found event sent to both players of a
// proposal.
func matchFoundPayload(matchID uuid.UUID, quality float64) map[string]any {
	return map[string]any{
		"match_id": matchID,
		"quality":  quality,
		"timeout":  ConfirmationWindowSecs,
	}
}

// matchReadyPayload is the match_ready event that sends both players to
// their ranked game.
func matchReadyPayload(roomID, sessionID string) map[string]any {
	return map[string]any{
		"room_id":    roomID,
		"session_id": sessionID,
	}
}

// announceMatch marks both players in their session and sends match_ready.
func (s *Service) announceMatch(ctx context.Context, roomID, sessionID string, playerA, playerB uuid.UUID) {
	// Mark the players before they learn about the match, so they cannot
	// queue again while the game runs.
	s.markInSession(ctx, sessionID, playerA, playerB)

	payload := matchReadyPayload(roomID, sessionID)
	s.publishToPlayer(ctx, playerA, sharedws.Event{Type: sharedws.EventMatchReady, Payload: payload})
	s.publishToPlayer(ctx, playerB, sharedws.Event{Type: sharedws.EventMatchReady, Payload: payload})

	slog.InfoContext(ctx, "queue: match started",
		"room_id", roomID,
		"session_id", sessionID,
		"player_a", playerA,
		"player_b", playerB,
	)
}

// cancelRoomTimeout bounds CancelRankedRoom. It runs on its own context:
// StartSession often fails by using up the start context's deadline.
const cancelRoomTimeout = 3 * time.Second

// cancelRoomAttempts is how many times cancelRankedRoom calls game-server.
const cancelRoomAttempts = 2

// cancelRankedRoom asks game-server to delete the room of a match whose
// session could not start, so its players are free to be matched again at
// once. It is best effort: a failure is logged and game-server's reaper, and
// the next CreateRankedRoom for the same players, still remove the room.
// game-server never deletes a room whose session did start; cancelled=false
// means the room was already gone or its session started after all.
//
// It returns the room's session ID when that session did start (the
// StartSession call failed on our side, for example on its deadline, but
// game-server completed it), and "" otherwise. A failed call also returns
// "": the start most likely failed for real (game-server unreachable), so
// the players are re-queued as before. The call is tried twice: a slow
// game-server, the usual reason StartSession ran out its deadline, can also
// make the first cancel time out, and only an answer tells a session that
// started from one that did not. Retrying is safe, the call is idempotent.
func (s *Service) cancelRankedRoom(ctx context.Context, roomID string) string {
	var resp *lobbyv1.CancelRankedRoomResponse
	var err error
	for range cancelRoomAttempts {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancelRoomTimeout)
		resp, err = s.lobbyClient.CancelRankedRoom(cctx, &lobbyv1.CancelRankedRoomRequest{RoomId: roomID})
		cancel()
		if err == nil {
			break
		}
	}
	if err != nil {
		slog.WarnContext(ctx, "queue: cancel ranked room failed, leaving it to the reaper",
			"room_id", roomID, "error", err)
		return ""
	}
	if resp.GetCancelled() {
		slog.InfoContext(ctx, "queue: ranked room cancelled after failed start", "room_id", roomID)
		return ""
	}
	if sessionID := resp.GetSessionId(); sessionID != "" {
		return sessionID
	}
	slog.WarnContext(ctx, "queue: ranked room of failed start not cancelled: already gone",
		"room_id", roomID)
	return ""
}

// markInSession records the started session for each human player. Bots are
// skipped: bot-runner only queues a bot on a later activation. Failures are
// logged, not returned: the session already started, and a missing marker
// only loses the queue guard.
func (s *Service) markInSession(ctx context.Context, sessionID string, players ...uuid.UUID) {
	for _, p := range players {
		isBot, err := s.rdb.SIsMember(ctx, keyBotKnown, p.String()).Result()
		if err != nil {
			// Fail open: an unmarked player only loses the guard, a marked
			// bot could be locked out of the queue until the TTL.
			slog.WarnContext(ctx, "queue: in-session bot check failed, not marking", "player_id", p, "error", err)
			continue
		}
		if isBot {
			continue
		}
		if err := s.rdb.Set(ctx, inSessionKey(p), sessionID, inSessionTTL).Err(); err != nil {
			slog.WarnContext(ctx, "queue: mark in session failed", "player_id", p, "session_id", sessionID, "error", err)
		}
	}
}

// clearSessionScript deletes an in-session marker only if it still points at
// the finished session, so a late event cannot clear a newer session's marker.
var clearSessionScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0
`)

// ClearSession lets the players of a finished session queue again. Called
// for every game.session.finished; sessions match-service did not start are
// a no-op.
func (s *Service) ClearSession(ctx context.Context, sessionID string, playerIDs []uuid.UUID) error {
	for _, p := range playerIDs {
		if err := clearSessionScript.Run(ctx, s.rdb, []string{inSessionKey(p)}, sessionID).Err(); err != nil {
			return fmt.Errorf("ClearSession: %w", err)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// publishToPlayer sends a WS event to a player via Redis pub/sub.
// The ws-gateway is the sole subscriber and fans out to connected clients.
func (s *Service) publishToPlayer(ctx context.Context, playerID uuid.UUID, event sharedws.Event) {
	data, err := sharedws.NewPlayerMessage(ctx, event)
	if err != nil {
		slog.ErrorContext(ctx, "queue: marshal event", "player_id", playerID, "error", err)
		return
	}
	if err := s.rdb.Publish(ctx, sharedws.PlayerChannelKey(playerID), data).Err(); err != nil {
		slog.ErrorContext(ctx, "queue: redis publish", "player_id", playerID, "error", err)
	}
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// ErrBanned is returned when a player attempts to queue while banned.
type ErrBanned struct {
	RetryAfterSecs int
}

func (e *ErrBanned) Error() string {
	return fmt.Sprintf("queue ban active: retry after %d seconds", e.RetryAfterSecs)
}

var (
	ErrAlreadyQueued       = fmt.Errorf("player is already in the queue")
	ErrMatchPending        = fmt.Errorf("player is confirming a proposed match")
	ErrInSession           = fmt.Errorf("player is in a ranked session")
	ErrPlatformBanned      = fmt.Errorf("player is banned")
	ErrRatingUnavailable   = fmt.Errorf("rating unavailable")
	ErrMatchNotFound       = fmt.Errorf("match not found or already expired")
	ErrNotMatchParticipant = fmt.Errorf("player is not a participant in this match")

	// ErrMatchStartFailed means both players accepted but the room or session
	// could not be created. Both players were returned to the queue.
	ErrMatchStartFailed = fmt.Errorf("match could not be started")
)

// ResetPlayer removes all queue state for a player: queue entry, metadata,
// decline history, bans, and no-show count and cooldown. Intended for test
// cleanup only.
func (s *Service) ResetPlayer(ctx context.Context, playerID uuid.UUID) error {
	pipe := s.rdb.Pipeline()
	pipe.ZRem(ctx, keyQueueSortedSet, playerID.String())
	pipe.Del(ctx, metaKey(playerID))
	pipe.Del(ctx, playerMatchKey(playerID))
	pipe.Del(ctx, inSessionKey(playerID))
	pipe.Del(ctx, banGuardKey(playerID))
	pipe.Del(ctx, declinesKey(playerID))
	pipe.Del(ctx, banKey(playerID))
	pipe.Del(ctx, noShowsKey(playerID))
	pipe.Del(ctx, cooldownKey(playerID))
	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("ResetPlayer: %w", err)
	}
	slog.InfoContext(ctx, "queue: player state reset", "player_id", playerID)
	return nil
}
