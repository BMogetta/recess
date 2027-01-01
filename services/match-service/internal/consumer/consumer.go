// Package consumer reads player.banned from a Redis Stream, removes the
// banned player from the matchmaking queue, cancels a proposal they are
// confirming and blocks them from queueing again.
//
// Stream: player.banned. Consumer group: "match-service".
package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
)

const (
	streamPlayerBanned = sharedevents.StreamPlayerBanned
	consumerGroup      = "match-service"
	dedupeKeyPrefix    = "dedup:match-service:"
	dedupeTTL          = 24 * time.Hour
)

// Dequeuer is the minimal queue interface the consumer needs.
type Dequeuer interface {
	// RemoveBanned blocks, dequeues and releases a banned player. expiresAt
	// is nil for a permanent ban.
	RemoveBanned(ctx context.Context, playerID uuid.UUID, expiresAt *time.Time) (bool, error)
}

// Consumer reads player.banned events and removes the player from the queue.
type Consumer struct {
	rdb    *redis.Client
	worker *streams.Worker
	queue  Dequeuer
	log    *slog.Logger
}

func New(rdb *redis.Client, queue Dequeuer, log *slog.Logger, consumerName string) *Consumer {
	c := &Consumer{rdb: rdb, queue: queue, log: log}
	c.worker = streams.NewWorker(
		rdb,
		streamPlayerBanned,
		consumerGroup,
		consumerName,
		c.handle,
		streams.WithLogger(log),
	)
	return c
}

// Worker returns the stream worker, whose dead letters the admin tools
// list, replay and discard (shared/deadletter).
func (c *Consumer) Worker() *streams.Worker { return c.worker }

// Run blocks until ctx is cancelled.
func (c *Consumer) Run(ctx context.Context) error {
	c.log.InfoContext(ctx, "match consumer starting", "stream", streamPlayerBanned, "group", consumerGroup)
	return c.worker.Run(ctx)
}

func (c *Consumer) handle(ctx context.Context, payload []byte) error {
	var evt sharedevents.PlayerBanned
	if err := json.Unmarshal(payload, &evt); err != nil {
		return fmt.Errorf("unmarshal PlayerBanned: %w", err)
	}

	playerID, err := uuid.Parse(evt.PlayerID)
	if err != nil {
		return fmt.Errorf("invalid player_id: %w", err)
	}

	if seen, err := c.seenEvent(ctx, evt.EventID); err != nil {
		c.log.WarnContext(ctx, "match: dedupe check failed, processing event", "event_id", evt.EventID, "error", err)
	} else if seen {
		c.log.InfoContext(ctx, "match: skipping duplicate player.banned event", "event_id", evt.EventID, "player_id", playerID)
		return nil
	}

	var expiresAt *time.Time
	if evt.ExpiresAt != nil {
		t, err := time.Parse(time.RFC3339, *evt.ExpiresAt)
		if err != nil {
			// Treat an unreadable expiry as permanent: the guard is capped
			// at the access token lifetime anyway.
			c.log.WarnContext(ctx, "match: invalid expires_at in player.banned", "expires_at", *evt.ExpiresAt, "event_id", evt.EventID)
		} else {
			expiresAt = &t
		}
	}

	removed, err := c.queue.RemoveBanned(ctx, playerID, expiresAt)
	if err != nil {
		return fmt.Errorf("remove banned player: %w", err)
	}

	if removed {
		c.log.InfoContext(ctx, "match: dequeued banned player", "player_id", playerID, "event_id", evt.EventID)
	}

	// Mark only after the removal succeeded: marking first would make the
	// Streams retry of a failed attempt look like a duplicate and drop it.
	// RemoveBanned is idempotent, so two concurrent deliveries both running
	// it is harmless.
	if err := c.markEvent(ctx, evt.EventID); err != nil {
		c.log.WarnContext(ctx, "match: dedupe mark failed", "event_id", evt.EventID, "error", err)
	}
	return nil
}

// seenEvent reports whether the event was already processed within the 24h
// dedupe window. Defense in depth on top of Streams' at-least-once semantics:
// it stops a late redelivery from dequeuing a player who was unbanned and
// queued again since.
func (c *Consumer) seenEvent(ctx context.Context, eventID string) (bool, error) {
	if eventID == "" || c.rdb == nil {
		return false, nil
	}
	n, err := c.rdb.Exists(ctx, dedupeKeyPrefix+eventID).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// markEvent records the event as processed for the dedupe window.
func (c *Consumer) markEvent(ctx context.Context, eventID string) error {
	if eventID == "" || c.rdb == nil {
		return nil
	}
	return c.rdb.Set(ctx, dedupeKeyPrefix+eventID, "1", dedupeTTL).Err()
}
