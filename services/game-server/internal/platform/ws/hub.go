package ws

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
)

// EventType and Event are re-exported from shared/ws so callers in this module
// don't need to change their import paths during the migration.
type EventType = sharedws.EventType
type Event = sharedws.Event

const (
	EventMoveApplied          = sharedws.EventMoveApplied
	EventGameOver             = sharedws.EventGameOver
	EventPlayerJoined         = sharedws.EventPlayerJoined
	EventPlayerLeft           = sharedws.EventPlayerLeft
	EventOwnerChanged         = sharedws.EventOwnerChanged
	EventRoomClosed           = sharedws.EventRoomClosed
	EventGameStarted          = sharedws.EventGameStarted
	EventRematchVote          = sharedws.EventRematchVote
	EventGameReady            = sharedws.EventGameReady
	EventPlayerReady          = sharedws.EventPlayerReady
	EventRematchReady         = sharedws.EventRematchReady
	EventSettingUpdated       = sharedws.EventSettingUpdated
	EventSpectatorJoined      = sharedws.EventSpectatorJoined
	EventSpectatorLeft        = sharedws.EventSpectatorLeft
	EventPresenceUpdated      = sharedws.EventPresenceUpdate
	EventChatMessage          = sharedws.EventChatMessage
	EventChatMessageHidden    = sharedws.EventChatMessageHidden
	EventDMReceived           = sharedws.EventDMReceived
	EventDMRead               = sharedws.EventDMRead
	EventPauseVoteUpdate      = sharedws.EventPauseVoteUpdate
	EventSessionSuspended     = sharedws.EventSessionSuspended
	EventResumeVoteUpdate     = sharedws.EventResumeVoteUpdate
	EventSessionResumed       = sharedws.EventSessionResumed
	EventQueueJoined          = sharedws.EventQueueJoined
	EventQueueLeft            = sharedws.EventQueueLeft
	EventMatchFound           = sharedws.EventMatchFound
	EventMatchCancelled       = sharedws.EventMatchCancelled
	EventMatchReady           = sharedws.EventMatchReady
	EventNotificationReceived = sharedws.EventNotificationReceived
	EventQuickReaction        = sharedws.EventQuickReaction
	EventSimultaneousCommit   = sharedws.EventSimultaneousCommit
)

// Hub publishes events to Redis pub/sub channels.
// ws-gateway is the sole subscriber — it fans out to connected WebSocket clients.
// The Hub no longer manages local client connections.
type Hub struct {
	rdb *redis.Client
}

func NewHub() *Hub {
	// NewHub without Redis is a no-op publisher — safe for tests.
	return &Hub{}
}

func NewHubWithRedis(rdb *redis.Client) *Hub {
	return &Hub{rdb: rdb}
}

// Broadcast publishes an event to all clients in a room via Redis.
//
// ctx supplies the trace context forwarded to ws-gateway; its cancellation
// is ignored so a broadcast issued at the end of a request still goes out.
func (h *Hub) Broadcast(ctx context.Context, roomID uuid.UUID, event Event) {
	if h == nil || h.rdb == nil {
		return
	}
	env, err := sharedws.NewRoomMessage(ctx, false, event)
	if err != nil {
		slog.ErrorContext(ctx, "ws: marshal room message", "error", err)
		return
	}
	if err := h.rdb.Publish(context.WithoutCancel(ctx), sharedws.RoomChannelKey(roomID), env).Err(); err != nil {
		slog.ErrorContext(ctx, "ws: redis publish room", "error", err)
	}
}

// BroadcastFiltered publishes playerEvent to non-spectators and spectatorEvent
// to spectators in a room.
func (h *Hub) BroadcastFiltered(ctx context.Context, roomID uuid.UUID, playerEvent Event, spectatorEvent Event) {
	if h == nil || h.rdb == nil {
		return
	}
	pubCtx := context.WithoutCancel(ctx)
	if playerEvent.Payload != nil {
		playerEnv, err := sharedws.NewRoomMessage(ctx, false, playerEvent)
		if err != nil {
			slog.ErrorContext(ctx, "ws: BroadcastFiltered marshal player message", "error", err)
			return
		}
		if err := h.rdb.Publish(pubCtx, sharedws.RoomChannelKey(roomID), playerEnv).Err(); err != nil {
			slog.ErrorContext(ctx, "ws: redis publish player event", "error", err)
		}
	}
	spectatorEnv, err := sharedws.NewRoomMessage(ctx, true, spectatorEvent)
	if err != nil {
		slog.ErrorContext(ctx, "ws: BroadcastFiltered marshal spectator message", "error", err)
		return
	}
	if err := h.rdb.Publish(pubCtx, sharedws.RoomChannelKey(roomID), spectatorEnv).Err(); err != nil {
		slog.ErrorContext(ctx, "ws: redis publish spectator event", "error", err)
	}
}

// BroadcastToRoom publishes per-player events to each player's channel and
// the spectator event to the room channel.
func (h *Hub) BroadcastToRoom(
	ctx context.Context,
	roomID uuid.UUID,
	playerIDs []uuid.UUID,
	eventFn func(playerID uuid.UUID) Event,
	spectatorEvent Event,
) {
	if h == nil || h.rdb == nil {
		return
	}
	pubCtx := context.WithoutCancel(ctx)
	for _, playerID := range playerIDs {
		data, err := sharedws.NewPlayerMessage(ctx, eventFn(playerID))
		if err != nil {
			slog.ErrorContext(ctx, "ws: BroadcastToRoom marshal player event", "player_id", playerID, "error", err)
			continue
		}
		if err := h.rdb.Publish(pubCtx, sharedws.PlayerChannelKey(playerID), data).Err(); err != nil {
			slog.ErrorContext(ctx, "ws: BroadcastToRoom redis publish player", "player_id", playerID, "error", err)
		}
	}
	spectatorEnv, err := sharedws.NewRoomMessage(ctx, true, spectatorEvent)
	if err != nil {
		slog.ErrorContext(ctx, "ws: BroadcastToRoom marshal spectator message", "error", err)
		return
	}
	if err := h.rdb.Publish(pubCtx, sharedws.RoomChannelKey(roomID), spectatorEnv).Err(); err != nil {
		slog.ErrorContext(ctx, "ws: BroadcastToRoom redis publish spectator", "error", err)
	}
}
