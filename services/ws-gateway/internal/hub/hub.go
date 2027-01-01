// Package hub manages WebSocket client connections and Redis pub/sub fan-out.
//
// Architecture:
//
//	browser ──WS──► ws-gateway hub ──Redis sub──► fan-out to local clients
//	any service    ──Redis pub──► ws-gateway hub ──► fan-out to local clients
//
// All services (game-server, chat-service, etc.) publish events to Redis.
// The hub is the sole consumer — no service broadcasts directly to clients.
//
// Redis channel conventions (must match all publishers):
//
//	ws:room:{room_id}     — room-scoped events (game, chat, presence)
//	ws:player:{player_id} — player-scoped events (DMs, notifications, queue)
//
// Envelope format for room channels:
//
//	{ "s": bool, "p": bool, "d": <raw event JSON> }
//	s=false, p=false → deliver to all clients (players + spectators)
//	s=true           → deliver to spectators only
//	p=true           → deliver to participants only
//
// Player channel messages are raw event JSON (no envelope wrapper), optionally
// led by a "_trace" key that the hub strips before delivery.
//
// Both channels may carry the publisher's W3C trace context (envelope field
// "t" on room channels, "_trace" on player channels). When present, fan-out
// runs inside a consumer span that continues the publisher's trace.
package hub

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/recess/shared/tracing"
	sharedws "github.com/recess/shared/ws"
)

// messagingSystem is the messaging.system attribute on fan-out spans.
const messagingSystem = "redis_pubsub"

// EventType and Event are imported from shared/ws — the single source of truth
// for client-facing WebSocket event contracts.
type EventType = sharedws.EventType
type Event = sharedws.Event

var wsConnectionsActive = promauto.NewGauge(prometheus.GaugeOpts{
	Name: "recess_ws_connections_active",
	Help: "Number of active WebSocket connections.",
})

// Hub manages per-room and per-player client sets.
// All broadcast operations go through Redis pub/sub — no direct in-memory
// broadcast is supported. This ensures correctness across multiple instances.
type Hub struct {
	mu          sync.RWMutex
	rooms       map[uuid.UUID]map[*Client]struct{}
	roomCancels map[uuid.UUID]context.CancelFunc
	// roomReady is closed once the room listener's SUBSCRIBE is confirmed.
	roomReady map[uuid.UUID]chan struct{}

	pmu           sync.RWMutex
	players       map[uuid.UUID]map[*Client]struct{}
	playerCancels map[uuid.UUID]context.CancelFunc
	playerReady   map[uuid.UUID]chan struct{}

	// authorize re-checks room access after membership events; nil
	// disables revalidation (tests, or no game-server client).
	authorize RoomAuthorizer

	// conns counts sockets per player, reserved before the upgrade so the
	// cap in AcquireConn holds under concurrent handshakes.
	cmu   sync.Mutex
	conns map[uuid.UUID]int

	// draining is set by Drain: readiness fails and new sockets are refused.
	draining atomic.Bool

	rdb *redis.Client
}

// RoomAuthorizer reports whether playerID is a participant of roomID and
// whether the room admits spectators (game.v1.IsParticipant).
type RoomAuthorizer func(ctx context.Context, roomID, playerID uuid.UUID) (participant, spectatorsAllowed bool, err error)

// SetRoomAuthorizer installs the access check used to revalidate room
// subscriptions. Call it before the hub serves any client.
func (h *Hub) SetRoomAuthorizer(a RoomAuthorizer) {
	h.authorize = a
}

// MaxConnsPerPlayer caps the sockets one player can hold on one replica.
// A tab holds one player socket (plus a room socket on older clients), so
// this leaves room for many tabs while stopping one account from pinning
// unbounded goroutines, send buffers and Redis subscriptions.
const MaxConnsPerPlayer = 16

func New(rdb *redis.Client) *Hub {
	return &Hub{
		rooms:         make(map[uuid.UUID]map[*Client]struct{}),
		roomCancels:   make(map[uuid.UUID]context.CancelFunc),
		roomReady:     make(map[uuid.UUID]chan struct{}),
		players:       make(map[uuid.UUID]map[*Client]struct{}),
		playerCancels: make(map[uuid.UUID]context.CancelFunc),
		playerReady:   make(map[uuid.UUID]chan struct{}),
		conns:         make(map[uuid.UUID]int),
		rdb:           rdb,
	}
}

// AcquireConn reserves a socket slot for playerID. It returns false when the
// player already holds MaxConnsPerPlayer sockets on this replica. Every
// successful call must be paired with ReleaseConn.
func (h *Hub) AcquireConn(playerID uuid.UUID) bool {
	h.cmu.Lock()
	defer h.cmu.Unlock()
	if h.conns[playerID] >= MaxConnsPerPlayer {
		return false
	}
	h.conns[playerID]++
	return true
}

// ReleaseConn frees a slot taken by AcquireConn.
func (h *Hub) ReleaseConn(playerID uuid.UUID) {
	h.cmu.Lock()
	defer h.cmu.Unlock()
	if h.conns[playerID] <= 1 {
		delete(h.conns, playerID)
		return
	}
	h.conns[playerID]--
}

// SubscribeRoom adds a client to the room index and starts a Redis listener
// if this is the first client in the room. The listener is bound to a
// per-channel context so it terminates deterministically when the room
// empties — preventing zombie goroutines from accumulating across
// connect/disconnect cycles.
//
// It returns once Redis has confirmed the listener's SUBSCRIBE (or after
// subscribeTimeout), so an event published after it returns is delivered.
func (h *Hub) SubscribeRoom(roomID uuid.UUID, c *Client) {
	h.mu.Lock()
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Client]struct{})
	}
	h.rooms[roomID][c] = struct{}{}
	if _, running := h.roomCancels[roomID]; !running && h.rdb != nil {
		ctx, cancel := context.WithCancel(context.Background()) //nolint:gosec // G118: cancel is kept in roomCancels and called by UnsubscribeRoom
		h.roomCancels[roomID] = cancel
		ready := make(chan struct{})
		h.roomReady[roomID] = ready
		go h.listenRoom(ctx, roomID, ready)
	}
	ready := h.roomReady[roomID]
	h.mu.Unlock()
	awaitSubscribed(ready, "room", roomID)
}

// UnsubscribeRoom removes a client from the room index and cancels the
// listener goroutine when the room is empty.
func (h *Hub) UnsubscribeRoom(roomID uuid.UUID, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.rooms[roomID], c)
	if len(h.rooms[roomID]) == 0 {
		delete(h.rooms, roomID)
		if cancel, ok := h.roomCancels[roomID]; ok {
			cancel()
			delete(h.roomCancels, roomID)
			delete(h.roomReady, roomID)
		}
	}
}

// SubscribePlayer adds a client to the player index and starts a Redis listener
// if this is the first connection for that player. See SubscribeRoom for the
// lifecycle invariant that prevents zombie listeners, and for the wait on
// the SUBSCRIBE confirmation.
func (h *Hub) SubscribePlayer(playerID uuid.UUID, c *Client) {
	h.pmu.Lock()
	if h.players[playerID] == nil {
		h.players[playerID] = make(map[*Client]struct{})
	}
	h.players[playerID][c] = struct{}{}
	if _, running := h.playerCancels[playerID]; !running && h.rdb != nil {
		ctx, cancel := context.WithCancel(context.Background()) //nolint:gosec // G118: cancel is kept in playerCancels and called by UnsubscribePlayer
		h.playerCancels[playerID] = cancel
		ready := make(chan struct{})
		h.playerReady[playerID] = ready
		go h.listenPlayer(ctx, playerID, ready)
	}
	ready := h.playerReady[playerID]
	h.pmu.Unlock()
	awaitSubscribed(ready, "player", playerID)
}

// subscribeTimeout bounds the wait for a listener's SUBSCRIBE confirmation.
// Past it the socket is served anyway and only events published before the
// listener subscribes are missed: the timed-out read marks the connection
// bad, go-redis reconnects and resubscribes, and Channel() takes over.
const subscribeTimeout = 5 * time.Second

// awaitSubscribed blocks until ready is closed (nil: no Redis, nothing to
// wait for) or subscribeTimeout passes.
func awaitSubscribed(ready <-chan struct{}, kind string, id uuid.UUID) {
	if ready == nil {
		return
	}
	t := time.NewTimer(subscribeTimeout)
	defer t.Stop()
	select {
	case <-ready:
	case <-t.C:
		slog.Warn("hub: subscribe not confirmed in time", "channel", kind, "id", id)
	}
}

// subscribeConfirmed waits for Redis to confirm sub's SUBSCRIBE, then closes
// ready. go-redis sends SUBSCRIBE without waiting for the reply, so a
// PUBLISH from another connection could otherwise land before it.
func subscribeConfirmed(ctx context.Context, sub *redis.PubSub, ready chan struct{}, kind string, id uuid.UUID) {
	defer close(ready)
	// Without a deadline, a reply that never comes (half-open TCP) would
	// block until keepalive gives up and ignore cancellation.
	rctx, cancel := context.WithTimeout(ctx, subscribeTimeout)
	defer cancel()
	if _, err := sub.Receive(rctx); err != nil && ctx.Err() == nil {
		slog.WarnContext(rctx, "hub: subscribe confirmation", "channel", kind, "id", id, "error", err)
	}
}

// UnsubscribePlayer removes a client from the player index and cancels the
// listener goroutine when no connections remain for the player.
func (h *Hub) UnsubscribePlayer(playerID uuid.UUID, c *Client) {
	h.pmu.Lock()
	defer h.pmu.Unlock()
	delete(h.players[playerID], c)
	if len(h.players[playerID]) == 0 {
		delete(h.players, playerID)
		if cancel, ok := h.playerCancels[playerID]; ok {
			cancel()
			delete(h.playerCancels, playerID)
			delete(h.playerReady, playerID)
		}
	}
}

// DisconnectPlayer closes every WebSocket connection of a player with
// CloseSessionRevoked, whatever family it was opened with. Used when the
// player is banned. ReadPump detects the close and cleans up.
func (h *Hub) DisconnectPlayer(playerID uuid.UUID) {
	for _, c := range h.playerClients(playerID) {
		c.closeWith(sharedws.CloseSessionRevoked, "session_revoked")
	}
}

// DisconnectSession closes the player's connections opened with the
// refresh token family sessionID (logout, refresh token reuse, role change).
// Sockets of the player's other families, other devices, stay open.
func (h *Hub) DisconnectSession(playerID uuid.UUID, sessionID string) {
	for _, c := range h.playerClients(playerID) {
		if c.SessionID() == sessionID {
			c.closeWith(sharedws.CloseSessionRevoked, "session_revoked")
		}
	}
}

// PlayerSocketCount returns how many sockets of playerID this replica holds.
func (h *Hub) PlayerSocketCount(playerID uuid.UUID) int {
	h.pmu.RLock()
	defer h.pmu.RUnlock()
	return len(h.players[playerID])
}

// HasParticipant reports whether playerID still has a participant (non
// spectator) connection in the room on this instance. A player can hold
// several sockets (tabs, or a reconnect that overlaps the old socket's
// close), and closing one must not mark them offline.
func (h *Hub) HasParticipant(roomID, playerID uuid.UUID) bool {
	for _, c := range h.roomClients(roomID) {
		if c.PlayerID == playerID && !c.IsSpectator() {
			return true
		}
	}
	return false
}

// SpectatorCount returns the number of spectators in a room.
func (h *Hub) SpectatorCount(roomID uuid.UUID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	count := 0
	for c := range h.rooms[roomID] {
		if c.IsSpectator() {
			count++
		}
	}
	return count
}

// Publish publishes an event to a room channel via Redis.
// All connected clients (players + spectators) receive it unless
// the event type is in spectatorBlocklist.
func (h *Hub) Publish(ctx context.Context, roomID uuid.UUID, event Event) {
	env, err := sharedws.NewRoomMessage(ctx, false, event)
	if err != nil {
		slog.ErrorContext(ctx, "hub: marshal room message", "error", err)
		return
	}
	if err := h.rdb.Publish(ctx, sharedws.RoomChannelKey(roomID), env).Err(); err != nil {
		slog.ErrorContext(ctx, "hub: redis publish room", "room_id", roomID, "error", err)
	}
}

// PublishParticipants publishes an event that only the room's participants
// receive, never its spectators.
func (h *Hub) PublishParticipants(ctx context.Context, roomID uuid.UUID, event Event) {
	env, err := sharedws.NewParticipantsRoomMessage(ctx, event)
	if err != nil {
		slog.ErrorContext(ctx, "hub: marshal room message", "error", err)
		return
	}
	if err := h.rdb.Publish(ctx, sharedws.RoomChannelKey(roomID), env).Err(); err != nil {
		slog.ErrorContext(ctx, "hub: redis publish room", "room_id", roomID, "error", err)
	}
}

// PublishToPlayer publishes an event to a player's personal channel via Redis.
func (h *Hub) PublishToPlayer(ctx context.Context, playerID uuid.UUID, event Event) {
	data, err := sharedws.NewPlayerMessage(ctx, event)
	if err != nil {
		slog.ErrorContext(ctx, "hub: marshal player event", "error", err)
		return
	}
	if err := h.rdb.Publish(ctx, sharedws.PlayerChannelKey(playerID), data).Err(); err != nil {
		slog.ErrorContext(ctx, "hub: redis publish player", "player_id", playerID, "error", err)
	}
}

// listenRoom subscribes to the Redis room channel and fans out to local
// clients. Exits when ctx is cancelled (i.e. the room emptied) so duplicate
// listeners can't accumulate across reconnect cycles.
func (h *Hub) listenRoom(ctx context.Context, roomID uuid.UUID, ready chan struct{}) {
	sub := h.rdb.Subscribe(ctx, sharedws.RoomChannelKey(roomID))
	defer sub.Close()
	subscribeConfirmed(ctx, sub, ready, "room", roomID)
	ch := sub.Channel()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			env, err := sharedws.DecodeRoomMessage([]byte(msg.Payload))
			if err != nil {
				slog.ErrorContext(ctx, "hub: unmarshal room envelope", "error", err)
				continue
			}

			var header struct {
				Type    EventType       `json:"type"`
				Payload json.RawMessage `json:"payload"`
			}
			_ = json.Unmarshal(env.Data, &header)

			span := startFanoutSpan(ctx, env.Trace, "ws:room",
				attribute.String("room_id", roomID.String()),
				attribute.String("event_type", string(header.Type)))
			switch {
			case env.Spectators:
				h.fanoutSpectatorsOnly(roomID, header.Type, env.Data)
			case env.Participants:
				h.fanoutParticipantsOnly(roomID, header.Type, env.Data)
			default:
				h.fanout(roomID, header.Type, env.Data)
			}
			span.End()
			if targets := h.revalidationTargets(roomID, header.Type, header.Payload); len(targets) > 0 {
				go h.revalidate(ctx, roomID, targets)
			}
		}
	}
}

// listenPlayer subscribes to the Redis player channel and fans out to local
// clients. Exits when ctx is cancelled.
func (h *Hub) listenPlayer(ctx context.Context, playerID uuid.UUID, ready chan struct{}) {
	sub := h.rdb.Subscribe(ctx, sharedws.PlayerChannelKey(playerID))
	defer sub.Close()
	subscribeConfirmed(ctx, sub, ready, "player", playerID)
	ch := sub.Channel()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			data, carrier := sharedws.DecodePlayerMessage([]byte(msg.Payload))
			span := startFanoutSpan(ctx, carrier, "ws:player",
				attribute.String("player_id", playerID.String()))
			h.fanoutPlayer(playerID, data)
			span.End()
		}
	}
}

// revalidationTarget is a client whose room access must be re-checked,
// with the subscription generation seen when the event arrived.
type revalidationTarget struct {
	c           *Client
	gen         uint64
	participant bool // subscribed as a participant
}

// revalidationTargets picks the local clients whose access to roomID may
// have changed with this event, on top of the check made at subscribe time.
// The spectator verdict depends on the room settings and on who is seated
// (blocks, and friends for a private room), so spectators are re-checked
// whenever either changes.
func (h *Hub) revalidationTargets(roomID uuid.UUID, eventType EventType, payload json.RawMessage) []revalidationTarget {
	if h.authorize == nil {
		return nil
	}
	var match func(c *Client) bool
	switch eventType {
	case sharedws.EventPlayerLeft:
		var p struct {
			PlayerID uuid.UUID `json:"player_id"`
		}
		if json.Unmarshal(payload, &p) != nil {
			return nil
		}
		match = func(c *Client) bool { return c.IsSpectator() || c.PlayerID == p.PlayerID }
	case sharedws.EventOwnerChanged:
		// Published instead of player_left when the owner leaves, without
		// saying who left: re-check every client.
		match = func(*Client) bool { return true }
	case sharedws.EventPlayerJoined:
		match = (*Client).IsSpectator
	case sharedws.EventSettingUpdated:
		var p struct {
			Key string `json:"key"`
		}
		// Both settings feed the spectator verdict (a private room admits
		// only friends of a seated player).
		if json.Unmarshal(payload, &p) != nil || (p.Key != "allow_spectators" && p.Key != "room_visibility") {
			return nil
		}
		match = (*Client).IsSpectator
	default:
		return nil
	}
	var out []revalidationTarget
	for _, c := range h.roomClients(roomID) {
		if !match(c) {
			continue
		}
		room, gen := c.roomSnapshot()
		if room != roomID {
			continue
		}
		out = append(out, revalidationTarget{c: c, gen: gen, participant: !c.IsSpectator()})
	}
	return out
}

// revalidate re-checks room access and drops the clients that lost it: a
// participant that is no longer one (it may subscribe again as a spectator,
// which re-runs the subscribe-time checks), or a spectator that no longer
// passes the spectator check. A failed check drops a spectator, as a failed
// subscribe check refuses one, and leaves a participant as is.
func (h *Hub) revalidate(ctx context.Context, roomID uuid.UUID, targets []revalidationTarget) {
	// Finish the checks even if the room listener stops meanwhile.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	type verdict struct{ participant, allowed bool }
	seen := make(map[uuid.UUID]verdict)
	for _, t := range targets {
		v, ok := seen[t.c.PlayerID]
		if !ok {
			participant, allowed, err := h.authorize(ctx, roomID, t.c.PlayerID)
			if err != nil {
				slog.WarnContext(ctx, "hub: revalidate room access", "room_id", roomID, "player_id", t.c.PlayerID, "error", err)
				if !t.participant {
					t.c.leaveRoom(roomID, t.gen)
				}
				continue
			}
			v = verdict{participant, allowed}
			seen[t.c.PlayerID] = v
		}
		if !v.participant && (t.participant || !v.allowed) {
			t.c.leaveRoom(roomID, t.gen)
		}
	}
}

// roomClients snapshots a room's clients under the lock. Iterating the live
// inner map after releasing the lock races with Subscribe/UnsubscribeRoom.
func (h *Hub) roomClients(roomID uuid.UUID) []*Client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	clients := make([]*Client, 0, len(h.rooms[roomID]))
	for c := range h.rooms[roomID] {
		clients = append(clients, c)
	}
	return clients
}

// playerClients is roomClients for the player index.
func (h *Hub) playerClients(playerID uuid.UUID) []*Client {
	h.pmu.RLock()
	defer h.pmu.RUnlock()
	clients := make([]*Client, 0, len(h.players[playerID]))
	for c := range h.players[playerID] {
		clients = append(clients, c)
	}
	return clients
}

func (h *Hub) fanout(roomID uuid.UUID, eventType EventType, data []byte) {
	clients := h.roomClients(roomID)

	blocked := sharedws.SpectatorBlocklist[eventType]
	for _, c := range clients {
		if blocked && c.IsSpectator() {
			continue
		}
		if c.trySend(data) {
			wsMessagesDelivered.WithLabelValues(string(eventType)).Inc()
		} else {
			slog.Warn("hub: dropping slow client", "room_id", roomID)
		}
	}
}

func (h *Hub) fanoutSpectatorsOnly(roomID uuid.UUID, eventType EventType, data []byte) {
	if sharedws.SpectatorBlocklist[eventType] {
		return
	}
	for _, c := range h.roomClients(roomID) {
		if !c.IsSpectator() {
			continue
		}
		if c.trySend(data) {
			wsMessagesDelivered.WithLabelValues(string(eventType)).Inc()
		} else {
			slog.Warn("hub: dropping slow spectator", "room_id", roomID)
		}
	}
}

func (h *Hub) fanoutParticipantsOnly(roomID uuid.UUID, eventType EventType, data []byte) {
	for _, c := range h.roomClients(roomID) {
		if c.IsSpectator() {
			continue
		}
		if c.trySend(data) {
			wsMessagesDelivered.WithLabelValues(string(eventType)).Inc()
		} else {
			slog.Warn("hub: dropping slow client", "room_id", roomID)
		}
	}
}

func (h *Hub) fanoutPlayer(playerID uuid.UUID, data []byte) {
	for _, c := range h.playerClients(playerID) {
		if c.trySend(data) {
			wsMessagesDelivered.WithLabelValues("player_event").Inc()
		} else {
			slog.Warn("hub: dropping slow player client", "player_id", playerID)
		}
	}
}

// BroadcastAll delivers data to every connected client (all rooms + all player channels).
// Used for admin broadcast messages that must reach all players.
func (h *Hub) BroadcastAll(data []byte) {
	sent := make(map[*Client]struct{})

	h.mu.RLock()
	for _, clients := range h.rooms {
		for c := range clients {
			if _, ok := sent[c]; ok {
				continue
			}
			sent[c] = struct{}{}
			if c.trySend(data) {
				wsMessagesDelivered.WithLabelValues(string(sharedws.EventBroadcast)).Inc()
			} else {
				slog.Warn("hub: dropping slow client on broadcast")
			}
		}
	}
	h.mu.RUnlock()

	h.pmu.RLock()
	for _, clients := range h.players {
		for c := range clients {
			if _, ok := sent[c]; ok {
				continue
			}
			sent[c] = struct{}{}
			if c.trySend(data) {
				wsMessagesDelivered.WithLabelValues(string(sharedws.EventBroadcast)).Inc()
			} else {
				slog.Warn("hub: dropping slow client on broadcast")
			}
		}
	}
	h.pmu.RUnlock()
}

// SendDirect delivers data directly to a client's send channel.
// Used for presence snapshots on connect — bypasses Redis.
// Silently drops on closed/full channels (best-effort).
func (h *Hub) SendDirect(c *Client, data []byte) {
	c.trySendOrDrop(data)
}

// gracefulShutdown closes all client connections cleanly.
// Called on service shutdown.
func (h *Hub) gracefulShutdown(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	_ = deadline
	h.mu.Lock()
	for _, clients := range h.rooms {
		for c := range clients {
			c.closeSend()
		}
	}
	h.mu.Unlock()

	h.pmu.Lock()
	for _, clients := range h.players {
		for c := range clients {
			c.closeSend()
		}
	}
	h.pmu.Unlock()
}

var wsMessagesDelivered = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "recess_ws_messages_delivered_total",
	Help: "Total WebSocket messages delivered to clients.",
}, []string{"event_type"})

// startFanoutSpan starts a consumer span around one fan-out when the
// message carries trace context. Messages without it get a no-op span: they
// would only add parentless root traces with nothing to follow.
func startFanoutSpan(ctx context.Context, carrier map[string]string, destination string, attrs ...attribute.KeyValue) trace.Span {
	if len(carrier) == 0 {
		return noop.Span{}
	}
	_, span := tracing.StartConsumer(ctx, carrier, messagingSystem, destination, attrs...)
	return span
}
