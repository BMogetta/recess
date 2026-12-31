// Package presence manages online/offline state via Redis TTL keys.
// Key format: presence:{player_id} → "1" with 30s sliding TTL.
// Refreshed on every WebSocket ping/pong cycle by the client's WritePump.
//
// The same writes keep presence:online, a ZSET of player IDs scored by the
// last write in Unix ms, so game-server can count online players with one
// ZCOUNT instead of SCANning every key name (shared/redis-keymap.md).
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

func (s *Store) Set(ctx context.Context, playerID uuid.UUID) error {
	now := time.Now()
	stale := strconv.FormatInt(now.Add(-ttl).UnixMilli(), 10)
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		p.Set(ctx, key(playerID), "1", ttl)
		p.ZAdd(ctx, OnlineSetKey, redis.Z{Score: float64(now.UnixMilli()), Member: playerID.String()})
		// Exclusive bound: a member scored exactly at the cutoff is still
		// inside the window readers count.
		p.ZRemRangeByScore(ctx, OnlineSetKey, "-inf", "("+stale)
		return nil
	})
	return err
}

func (s *Store) Del(ctx context.Context, playerID uuid.UUID) error {
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, key(playerID))
		p.ZRem(ctx, OnlineSetKey, playerID.String())
		return nil
	})
	return err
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
