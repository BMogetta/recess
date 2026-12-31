package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Queue states reported by Status.
const (
	StateIdle       = "idle"
	StateQueued     = "queued"
	StateMatchFound = "match_found"
	// StateResolving means the player's proposal is over but not resolved
	// yet: both accepted and the game is starting, or the window passed and
	// the expiry task has not run. Its outcome event (match_ready,
	// queue_joined or match_cancelled) follows, so clients keep what they
	// show until then.
	StateResolving = "resolving"
)

// StatusInfo is a player's own ranked queue state. JoinedAt is set only
// when queued; MatchID, Accepted and ExpiresInSecs only when a proposal is
// waiting for confirmation.
type StatusInfo struct {
	Status        string     `json:"status"`
	JoinedAt      *time.Time `json:"joined_at,omitempty"`
	MatchID       *uuid.UUID `json:"match_id,omitempty"`
	Accepted      *bool      `json:"accepted,omitempty"`
	ExpiresInSecs *int       `json:"expires_in_secs,omitempty"`
}

// statusScript reads a player's queue state in one step, so a proposal or
// resolution landing between reads cannot report a state the player was
// never in (queued and matched at once, or neither).
//
// The pending key is built from the match ID the script reads, so it cannot
// be passed in KEYS. That is fine on the single Redis node match-service
// uses; the ACL still checks it against the queue:* pattern.
//
// KEYS: 1 player match key, 2 queue sorted set, 3 player meta hash.
// ARGV: 1 player ID, 2 pending key prefix.
// TTL, not PTTL: the match-service ACL user is granted TTL only.
// Returns {'match_found', match_id, accepted, ttl_secs}, {'resolving'},
// {'queued', joined_at} or {'idle'}.
var statusScript = redis.NewScript(`
local match_id = redis.call('GET', KEYS[1])
if match_id then
  local pending = ARGV[2] .. match_id
  local field
  if redis.call('HGET', pending, 'player_a') == ARGV[1] then
    field = 'accepted_a'
  elseif redis.call('HGET', pending, 'player_b') == ARGV[1] then
    field = 'accepted_b'
  end
  if field then
    local ttl = redis.call('TTL', pending)
    if ttl > 0 then
      return {'match_found', match_id, redis.call('HGET', pending, field) or '0', ttl}
    end
  end
  return {'resolving'}
end
if redis.call('ZSCORE', KEYS[2], ARGV[1]) then
  local joined = redis.call('HGET', KEYS[3], 'joined_at')
  if joined then return {'queued', joined} end
end
return {'idle'}
`)

// Status returns playerID's ranked queue state: waiting in the queue, a
// proposal to confirm, a proposal resolving, or none of these.
//
// A per-player match key without a live pending record that names the
// player reports resolving (see StateResolving). A queue entry whose
// metadata expired reports idle, since the next tick evicts it.
func (s *Service) Status(ctx context.Context, playerID uuid.UUID) (StatusInfo, error) {
	raw, err := statusScript.Run(ctx, s.rdb,
		[]string{playerMatchKey(playerID), keyQueueSortedSet, metaKey(playerID)},
		playerID.String(), keyPending,
	).Slice()
	if err != nil {
		return StatusInfo{}, fmt.Errorf("Status: %w", err)
	}
	return parseStatus(raw), nil
}

// parseStatus turns a statusScript reply into a StatusInfo. A reply it
// cannot read reports idle rather than a half-filled state.
func parseStatus(raw []any) StatusInfo {
	idle := StatusInfo{Status: StateIdle}
	if len(raw) == 0 {
		return idle
	}
	state, _ := raw[0].(string)
	switch state {
	case StateMatchFound:
		if len(raw) < 4 {
			return idle
		}
		idStr, _ := raw[1].(string)
		matchID, err := uuid.Parse(idStr)
		if err != nil {
			return idle
		}
		acceptedStr, _ := raw[2].(string)
		ttl, _ := raw[3].(int64)
		accepted := acceptedStr == "1"
		secs := int(ttl)
		return StatusInfo{Status: StateMatchFound, MatchID: &matchID, Accepted: &accepted, ExpiresInSecs: &secs}
	case StateResolving:
		return StatusInfo{Status: StateResolving}
	case StateQueued:
		if len(raw) < 2 {
			return idle
		}
		joinedStr, _ := raw[1].(string)
		joinedAt, err := time.Parse(time.RFC3339, joinedStr)
		if err != nil {
			return idle
		}
		return StatusInfo{Status: StateQueued, JoinedAt: &joinedAt}
	}
	return idle
}
