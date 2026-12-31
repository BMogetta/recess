// Package publisher delivers real-time WebSocket events to players via Redis pub/sub.
// The ws-gateway is the sole Redis subscriber — it fans out to connected clients.
package publisher

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
)

// Publisher publishes WS events to the ws:player:{id} Redis channel.
type Publisher struct {
	rdb *redis.Client
	log *slog.Logger
}

func New(rdb *redis.Client, log *slog.Logger) *Publisher {
	return &Publisher{rdb: rdb, log: log}
}

func (p *Publisher) PublishToPlayer(ctx context.Context, playerID uuid.UUID, event sharedws.Event) {
	data, err := sharedws.NewPlayerMessage(ctx, event)
	if err != nil {
		p.log.ErrorContext(ctx, "publisher: marshal event", "player_id", playerID, "error", err)
		return
	}
	if err := p.rdb.Publish(ctx, sharedws.PlayerChannelKey(playerID), data).Err(); err != nil {
		p.log.ErrorContext(ctx, "publisher: redis publish", "player_id", playerID, "error", err)
	}
}
