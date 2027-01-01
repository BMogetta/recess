// Package presence manages online/offline state via Redis TTL keys.
// Key format: presence:{player_id} → "1" with 30s sliding TTL.
// Refreshed on every WebSocket ping/pong cycle by the client's WritePump.
//
// The same writes keep presence:online, a ZSET of player IDs scored by the
// last write in Unix ms, so game-server can count online players with one
// ZCOUNT instead of SCANning every key name (shared/redis-keymap.md).
//
// presence:conns:{player_id} lists the sockets keeping the player online on
// every replica, so a socket closing on one replica does not clear presence
// while another replica still holds one (Leave).
package presence

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const ttl = 30 * time.Second

// OnlineSetKey is the ZSET game-server reads for the admin online count.
// Members older than ttl are stale: readers count only scores inside the
// last ttl, and Set prunes the rest so the set stays bounded.
const OnlineSetKey = "presence:online"

type Store struct {
	rdb *redis.Client
}

func New(rdb *redis.Client) *Store {
	return &Store{rdb: rdb}
}

// Set marks the player online for ttl and records connID, a participant
// socket in roomID, as holding that presence. Each socket calls it when it
// joins a room and on every heartbeat.
func (s *Store) Set(ctx context.Context, playerID, roomID uuid.UUID, connID string) error {
	now := time.Now()
	stale := strconv.FormatInt(now.Add(-ttl).UnixMilli(), 10)
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		p.Set(ctx, key(playerID), "1", ttl)
		p.ZAdd(ctx, connsKey(playerID), redis.Z{Score: float64(now.UnixMilli()), Member: connMember(roomID, connID)})
		p.PExpire(ctx, connsKey(playerID), ttl)
		p.ZAdd(ctx, OnlineSetKey, redis.Z{Score: float64(now.UnixMilli()), Member: playerID.String()})
		// Exclusive bound: a member scored exactly at the cutoff is still
		// inside the window readers count.
		p.ZRemRangeByScore(ctx, OnlineSetKey, "-inf", "("+stale)
		return nil
	})
	return err
}

// leaveScript drops one socket from the player's connections and prunes
// the ones whose heartbeat stopped (a replica that died). It answers
// {in_room, offline}: in_room is 1 while another live socket of the player
// is in the same room, and offline is 1 when no live socket is left on any
// replica, in which case it also clears the presence key and the online set
// member, in the same step so a socket joining meanwhile is never erased.
//
// KEYS: conns, presence key, online set.
// ARGV: member, stale cutoff (Unix ms), player id, room prefix of members.
var leaveScript = redis.NewScript(`
redis.call('ZREM', KEYS[1], ARGV[1])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', '(' .. ARGV[2])
local members = redis.call('ZRANGE', KEYS[1], 0, -1)
local inRoom = 0
for _, m in ipairs(members) do
  if string.sub(m, 1, #ARGV[4]) == ARGV[4] then
    inRoom = 1
    break
  end
end
if #members > 0 then
  return {inRoom, 0}
end
redis.call('DEL', KEYS[2])
redis.call('ZREM', KEYS[3], ARGV[3])
return {0, 1}
`)

// LeaveResult is what Leave found once the socket was gone.
type LeaveResult struct {
	// InRoom is true while another live socket of the player, on any
	// replica, is still in the room.
	InRoom bool
	// Offline is true when no live socket of the player is left anywhere;
	// the presence key is then cleared.
	Offline bool
}

// Leave drops connID, a socket of the player in roomID, from the player's
// presence. The presence key is cleared only when no other socket of the
// player on any replica still holds it.
func (s *Store) Leave(ctx context.Context, playerID, roomID uuid.UUID, connID string) (LeaveResult, error) {
	stale := strconv.FormatInt(time.Now().Add(-ttl).UnixMilli(), 10)
	res, err := leaveScript.Run(ctx, s.rdb,
		[]string{connsKey(playerID), key(playerID), OnlineSetKey},
		connMember(roomID, connID), stale, playerID.String(), roomID.String()+"/",
	).Int64Slice()
	if err != nil {
		return LeaveResult{}, err
	}
	if len(res) != 2 {
		return LeaveResult{}, fmt.Errorf("presence leave: %d values, want 2", len(res))
	}
	return LeaveResult{InRoom: res[0] == 1, Offline: res[1] == 1}, nil
}

func (s *Store) IsOnline(ctx context.Context, playerID uuid.UUID) (bool, error) {
	n, err := s.rdb.Exists(ctx, key(playerID)).Result()
	return n > 0, err
}

func (s *Store) ListOnline(ctx context.Context, playerIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(playerIDs) == 0 {
		return map[uuid.UUID]bool{}, nil
	}

	keys := make([]string, len(playerIDs))
	for i, id := range playerIDs {
		keys[i] = key(id)
	}

	vals, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}

	result := make(map[uuid.UUID]bool, len(playerIDs))
	for i, v := range vals {
		result[playerIDs[i]] = v != nil //nolint:gosec // G602: MGET returns one value per key, and keys has len(playerIDs)
	}
	return result, nil
}

func key(playerID uuid.UUID) string {
	return fmt.Sprintf("presence:%s", playerID)
}

// connsKey is the ZSET of the player's participant sockets on every
// replica: member "{room_id}/{conn_id}", score the socket's last presence
// write in Unix ms.
func connsKey(playerID uuid.UUID) string {
	return fmt.Sprintf("presence:conns:%s", playerID)
}

func connMember(roomID uuid.UUID, connID string) string {
	return roomID.String() + "/" + connID
}
