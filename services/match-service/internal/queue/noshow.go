package queue

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// A ranked session that a player does not ready up for ends as
// ready_timeout: aborted and unrated, so a no-show costs nothing in rating.
// It costs queue time instead: each no-show starts a cooldown during which
// the player cannot queue, longer for each no-show in a row.

// NoShowCooldownSteps are the cooldowns for the 1st, 2nd and 3rd no-show;
// the last step applies to the 4th and every later one.
var NoShowCooldownSteps = []time.Duration{
	2 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
}

// NoShowResetWindow is how long the no-show count survives without another
// no-show. Completing a ranked game also resets it.
const NoShowResetWindow = 24 * time.Hour

const (
	keyNoShows  = "queue:noshows:"  // hash prefix: count, last_session
	keyCooldown = "queue:cooldown:" // string prefix: no-show count, TTL = cooldown
)

func noShowsKey(playerID uuid.UUID) string  { return keyNoShows + playerID.String() }
func cooldownKey(playerID uuid.UUID) string { return keyCooldown + playerID.String() }

// Cooldown reasons reported to the client.
const (
	CooldownReasonNoShow   = "no_show"
	CooldownReasonDeclines = "declines"
)

// ErrNoShowCooldown is returned by Enqueue while a no-show cooldown runs.
type ErrNoShowCooldown struct {
	RetryAfterSecs int
}

func (e *ErrNoShowCooldown) Error() string {
	return fmt.Sprintf("no-show cooldown active, retry after %d seconds", e.RetryAfterSecs)
}

// recordNoShowScript counts one no-show and starts its cooldown. It only uses
// commands the match-service Redis ACL user already has (shared/redis-keymap.md). A
// redelivered event for the same session counts once: a player is in one
// ranked session at a time, so the last counted session identifies it.
//
// KEYS: 1 no-show hash, 2 cooldown key.
// ARGV: 1 session ID, 2 reset window seconds, 3.. cooldown step seconds.
// Returns the no-show count, or 0 if this session was already counted.
var recordNoShowScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'last_session') == ARGV[1] then return 0 end
local n = (tonumber(redis.call('HGET', KEYS[1], 'count')) or 0) + 1
redis.call('HSET', KEYS[1], 'count', n, 'last_session', ARGV[1])
redis.call('EXPIRE', KEYS[1], ARGV[2])
local step = math.min(n, #ARGV - 2)
redis.call('SET', KEYS[2], n, 'EX', ARGV[2 + step])
return n
`)

// NoShowCooldown returns the cooldown for the given no-show count (1-based).
func NoShowCooldown(count int) time.Duration {
	if count < 1 {
		count = 1
	}
	return NoShowCooldownSteps[min(count, len(NoShowCooldownSteps))-1]
}

// RecordNoShow counts a no-show of playerID in the ranked session sessionID
// and starts the matching cooldown. It returns the cooldown started, or 0
// when the session was already counted (a redelivered event).
func (s *Service) RecordNoShow(ctx context.Context, sessionID string, playerID uuid.UUID) (time.Duration, error) {
	args := []any{sessionID, int(NoShowResetWindow.Seconds())}
	for _, d := range NoShowCooldownSteps {
		args = append(args, int(d.Seconds()))
	}
	n, err := recordNoShowScript.Run(ctx, s.rdb,
		[]string{noShowsKey(playerID), cooldownKey(playerID)}, args...).Int()
	if err != nil {
		return 0, fmt.Errorf("RecordNoShow: %w", err)
	}
	if n == 0 {
		return 0, nil
	}
	return NoShowCooldown(n), nil
}

// ResetNoShows clears the no-show count of players who completed a ranked
// game. A cooldown already running is left to expire.
func (s *Service) ResetNoShows(ctx context.Context, playerIDs []uuid.UUID) error {
	if len(playerIDs) == 0 {
		return nil
	}
	keys := make([]string, len(playerIDs))
	for i, id := range playerIDs {
		keys[i] = noShowsKey(id)
	}
	if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("ResetNoShows: %w", err)
	}
	return nil
}

// CooldownInfo is the time a player must wait before queueing again.
type CooldownInfo struct {
	// RetryAfterSecs is 0 when the player may queue now.
	RetryAfterSecs int `json:"retry_after_secs"`
	// Reason is CooldownReasonNoShow or CooldownReasonDeclines; empty with
	// no cooldown.
	Reason string `json:"reason,omitempty"`
}

// CooldownStatus reports the longest wait between a no-show cooldown and a
// decline ban.
func (s *Service) CooldownStatus(ctx context.Context, playerID uuid.UUID) (CooldownInfo, error) {
	noShow, err := s.remaining(ctx, cooldownKey(playerID))
	if err != nil {
		return CooldownInfo{}, fmt.Errorf("CooldownStatus: %w", err)
	}
	ban, err := s.BanStatus(ctx, playerID)
	if err != nil {
		return CooldownInfo{}, fmt.Errorf("CooldownStatus: %w", err)
	}
	switch {
	case ban.Banned && ban.RetryAfterSecs >= noShow:
		return CooldownInfo{RetryAfterSecs: ban.RetryAfterSecs, Reason: CooldownReasonDeclines}, nil
	case noShow > 0:
		return CooldownInfo{RetryAfterSecs: noShow, Reason: CooldownReasonNoShow}, nil
	}
	return CooldownInfo{}, nil
}

// remaining returns the seconds left on key's TTL, or 0 when the key does
// not exist.
func (s *Service) remaining(ctx context.Context, key string) (int, error) {
	ttl, err := s.rdb.TTL(ctx, key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return 0, err
	}
	if ttl <= 0 {
		return 0, nil
	}
	return int(ttl.Seconds()), nil
}

// noShowCount is the current no-show count, for tests and diagnostics.
func (s *Service) noShowCount(ctx context.Context, playerID uuid.UUID) (int, error) {
	v, err := s.rdb.HGet(ctx, noShowsKey(playerID), "count").Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(v)
}
