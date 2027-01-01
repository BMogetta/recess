// Package consumer reads player.banned from a Redis Stream and revokes
// the affected sessions.
//
// Stream: player.banned. Consumer group: "auth-service".
//
// On each ban event:
//  1. Revoke every refresh token family of the player (DB).
//  2. Put those families on the session denylist, so their access tokens
//     are refused at once by every service.
//  3. Publish player.session.revoked (no session_id) over Pub/Sub so
//     ws-gateway closes every socket of the player.
package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
)

const (
	streamPlayerBanned = sharedevents.StreamPlayerBanned
	consumerGroup      = "auth-service"
	revokeReasonBanned = "banned"
)

// FamilyRevoker revokes every refresh token family of a player.
type FamilyRevoker interface {
	RevokeAllFamilies(ctx context.Context, playerID uuid.UUID, reason string) ([]uuid.UUID, error)
}

// BanAnnouncer denylists the revoked families and disconnects the player.
type BanAnnouncer interface {
	PlayerBanned(ctx context.Context, playerID uuid.UUID, sessionIDs []uuid.UUID) error
}

// Consumer reads player.banned and reacts on the auth side.
type Consumer struct {
	worker    *streams.Worker
	log       *slog.Logger
	revoker   FamilyRevoker
	announcer BanAnnouncer
}

func New(rdb *redis.Client, log *slog.Logger, revoker FamilyRevoker, announcer BanAnnouncer, consumerName string) *Consumer {
	c := &Consumer{log: log, revoker: revoker, announcer: announcer}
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
	c.log.InfoContext(ctx, "auth consumer starting", "stream", streamPlayerBanned, "group", consumerGroup)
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

	// Revoke the families in the DB so the player cannot refresh. A DB
	// error is returned so the stream redelivers the event.
	sessionIDs, err := c.revoker.RevokeAllFamilies(ctx, playerID, revokeReasonBanned)
	if err != nil {
		return fmt.Errorf("revoke families of banned player: %w", err)
	}
	if err := c.announcer.PlayerBanned(ctx, playerID, sessionIDs); err != nil {
		return fmt.Errorf("announce banned player: %w", err)
	}

	c.log.InfoContext(ctx, "player banned: session revoked", "player_id", playerID, "ban_event_id", evt.EventID)
	return nil
}
