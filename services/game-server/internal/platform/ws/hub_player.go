package ws

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	sharedws "github.com/recess/shared/ws"
)

// BroadcastToPlayer publishes an event to a player's personal Redis channel.
// ws-gateway consumes it and delivers to the player's WebSocket connection.
// ctx supplies the trace context; its cancellation is ignored.
func (h *Hub) BroadcastToPlayer(ctx context.Context, playerID uuid.UUID, event Event) {
	if h == nil || h.rdb == nil {
		return
	}
	data, err := sharedws.NewPlayerMessage(ctx, event)
	if err != nil {
		slog.ErrorContext(ctx, "ws: marshal player event", "player_id", playerID, "error", err)
		return
	}
	if err := h.rdb.Publish(context.WithoutCancel(ctx), sharedws.PlayerChannelKey(playerID), data).Err(); err != nil {
		slog.ErrorContext(ctx, "ws: redis publish player", "player_id", playerID, "error", err)
	}
}
