package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/taskoutbox"
	sharedws "github.com/recess/shared/ws"
)

// eventType mirrors the ws.EventType constants in the monolith.
// The hub subscribes to these channels and broadcasts to WS clients.
type eventType string

const (
	eventChatMessage       eventType = "chat_message"
	eventChatMessageHidden eventType = "chat_message_hidden"
	eventDMReceived        eventType = "dm_received"
	eventDMRead            eventType = "dm_read"
)

// event is the envelope published to Redis and consumed by the WS hub.
type event struct {
	Type    eventType `json:"type"`
	Payload any       `json:"payload"`
}

// Publisher publishes chat events to Redis pub/sub channels.
// The monolith hub subscribes to ws:room:{id} and ws:player:{id}
// and fans out to connected WebSocket clients.
type Publisher struct {
	rdb   *redis.Client
	tasks *taskoutbox.Relay
}

// redisClient is the publisher's Redis client, nil for a nil publisher.
func (p *Publisher) redisClient() *redis.Client {
	if p == nil {
		return nil
	}
	return p.rdb
}

func NewPublisher(rdb *redis.Client) *Publisher {
	return &Publisher{rdb: rdb}
}

// SetTaskRelay installs the relay that enqueues committed task_outbox rows
// (audit:record). Without one (tests) tasks wait for the relay loop.
func (p *Publisher) SetTaskRelay(r *taskoutbox.Relay) {
	p.tasks = r
}

// RelayTasks enqueues committed outbox tasks right away; failures are left
// to the relay loop.
func (p *Publisher) RelayTasks(ctx context.Context, ids ...uuid.UUID) {
	p.tasks.Relay(ctx, ids...)
}

// PublishRoomEvent publishes an event to ws:room:{roomID}.
func (p *Publisher) PublishRoomEvent(ctx context.Context, roomID uuid.UUID, typ eventType, payload any) {
	p.publish(ctx, fmt.Sprintf("ws:room:%s", roomID), typ, payload, true)
}

// PublishPlayerEvent publishes an event to ws:player:{playerID}. Player
// channels carry the raw event: ws-gateway forwards them to the client as is,
// so an envelope would reach the client without a top-level type.
func (p *Publisher) PublishPlayerEvent(ctx context.Context, playerID uuid.UUID, typ eventType, payload any) {
	p.publish(ctx, fmt.Sprintf("ws:player:%s", playerID), typ, payload, false)
}

// publish PUBLISHes the event with the caller's trace context. Room channels
// get the filteredEnvelope the hub's listenRoom consumer unwraps (trace in
// "t", delivered to players and spectators). Player channels carry the raw
// event, which ws-gateway forwards to the client as is, with the trace in a
// leading "_trace" key the gateway strips; an envelope there would reach the
// client without a top-level type.
func (p *Publisher) publish(ctx context.Context, channel string, typ eventType, payload any, room bool) {
	if p.rdb == nil {
		return
	}
	ev := event{Type: typ, Payload: payload}
	var (
		data []byte
		err  error
	)
	if room {
		data, err = sharedws.NewRoomMessage(ctx, false, ev)
	} else {
		data, err = sharedws.NewPlayerMessage(ctx, ev)
	}
	if err != nil {
		slog.ErrorContext(ctx, "chat: failed to marshal event", "type", typ, "error", err)
		return
	}

	if err := p.rdb.Publish(ctx, channel, data).Err(); err != nil {
		slog.ErrorContext(ctx, "chat: failed to publish event", "channel", channel, "error", err)
	}
}

// filteredEnvelope mirrors the hub's internal envelope.
type filteredEnvelope struct {
	S     bool              `json:"s,omitempty"`
	Data  json.RawMessage   `json:"d"`
	Trace map[string]string `json:"t,omitempty"`
}
