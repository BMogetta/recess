package hub

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/recess/services/ws-gateway/internal/presence"
	sharedws "github.com/recess/shared/ws"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const (
	writeWait       = 10 * time.Second
	pongWait        = 60 * time.Second
	pingPeriod      = (pongWait * 9) / 10
	heartbeatPeriod = 15 * time.Second
	maxMessageSize  = 512
)

// Client wraps a single WebSocket connection.
type Client struct {
	hub      *Hub
	RoomID   uuid.UUID // uuid.Nil for player-channel-only connections
	PlayerID uuid.UUID
	conn     *websocket.Conn
	send     chan []byte
	// connID names this socket in the player's shared presence
	// (presence.Store.Set and Leave), so replicas can tell their sockets
	// apart.
	connID string
	// offline records what the socket's last presence leave found: true
	// when no other socket of the player is in the room on any replica.
	offline atomic.Bool

	// stateMu guards spectator and presence. A player-channel client changes
	// them from ReadPump (subscribe_room) while WritePump and the hub's
	// fan-out goroutines read them.
	stateMu   sync.RWMutex
	presence  *presence.Store // nil for spectators and player-channel clients
	spectator bool            // true when watching but not a participant

	// OnRoomSubscribe is called when the client sends a subscribe_room control
	// message. Set by the handler that created the client. Nil means room
	// subscriptions via control messages are not supported (e.g. RoomHandler
	// clients that are already subscribed at connect time).
	OnRoomSubscribe   func(c *Client, roomID uuid.UUID)
	OnRoomUnsubscribe func(c *Client)

	// roomMu serializes changes to RoomID: control messages (ReadPump) and
	// the hub dropping a client that lost access to its room (revalidate).
	roomMu sync.Mutex
	// roomGen counts subscription changes and roomGone marks a closed
	// socket, both under roomMu. Revalidation captures roomGen when the
	// membership event arrives and acts only if it is unchanged, so a stale
	// access check cannot undo a newer subscribe.
	roomGen  uint64
	roomGone bool

	// closeMu guards `closed` and serializes close/send so multiple goroutines
	// (DisconnectPlayer, fanout*, BroadcastAll, gracefulShutdown) can never
	// race to either double-close the send channel or send on a closed one.
	closeMu sync.Mutex
	closed  bool
	// closeCode and closeText, set under closeMu before send is closed,
	// make WritePump send that close frame instead of an empty one.
	closeCode int
	closeText string

	// sessionID is the refresh token family (sid) the socket was opened
	// with and expiresAt its access token's exp. Set once by SetSession
	// before the pumps start.
	sessionID string
	expiresAt time.Time

	// limiter bounds the messages the client sends (see ratelimit.go).
	// ReadPump creates it when unset.
	limiter *controlLimiter
}

// SetSession records the access token's family and expiry. WritePump closes
// the socket with CloseTokenExpired at expiresAt, and DisconnectSession
// closes it when the family is revoked. Call it before starting the pumps.
func (c *Client) SetSession(sessionID string, expiresAt time.Time) {
	c.sessionID = sessionID
	c.expiresAt = expiresAt
}

// Attach sets the WebSocket connection of a client created before the
// upgrade (handlers subscribe it first so no event is missed between the
// browser's open and the subscription). Call it before starting the pumps.
func (c *Client) Attach(conn *websocket.Conn) { c.conn = conn }

// SessionID returns the refresh token family the socket was opened with.
func (c *Client) SessionID() string { return c.sessionID }

// closeWith closes the socket with a close code: WritePump flushes what is
// already buffered, then sends the close frame. Idempotent; the first code
// wins. Reports whether this call closed it.
func (c *Client) closeWith(code int, text string) bool {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return false
	}
	c.closed = true
	c.closeCode = code
	c.closeText = text
	close(c.send)
	return true
}

func (c *Client) closeFrame() []byte {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closeCode == 0 {
		return []byte{}
	}
	return websocket.FormatCloseMessage(c.closeCode, c.closeText)
}

// closeSend closes the send channel idempotently. Safe to call from any
// goroutine — subsequent calls are no-ops.
func (c *Client) closeSend() {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	close(c.send)
}

// trySend non-blockingly delivers data to the client. Returns true on success.
// If the client is already closed, it is a no-op. If the send buffer is full,
// the channel is closed (slow consumer) and false is returned.
func (c *Client) trySend(data []byte) bool {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- data:
		return true
	default:
		c.closed = true
		close(c.send)
		return false
	}
}

// trySendOrDrop is like trySend but never closes the channel on full buffer —
// the message is simply dropped. Use for best-effort, fire-and-forget sends
// (e.g. presence snapshots) where a slow consumer shouldn't tear down the WS.
func (c *Client) trySendOrDrop(data []byte) {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- data:
	default:
	}
}

// SetPresence updates the presence store for this client. Used when a
// player-only connection dynamically subscribes to a room.
func (c *Client) SetPresence(ps *presence.Store) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	c.presence = ps
}

func (c *Client) presenceStore() *presence.Store {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.presence
}

// SetSpectator marks the client as a spectator (true) or a participant.
func (c *Client) SetSpectator(spectator bool) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	c.spectator = spectator
}

// IsSpectator reports whether the client is watching but not a participant.
func (c *Client) IsSpectator() bool {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.spectator
}

func NewClient(hub *Hub, roomID, playerID uuid.UUID, conn *websocket.Conn, spectator bool, ps *presence.Store) *Client {
	return &Client{
		hub:       hub,
		RoomID:    roomID,
		PlayerID:  playerID,
		conn:      conn,
		send:      make(chan []byte, 64),
		spectator: spectator,
		presence:  ps,
		connID:    uuid.NewString(),
	}
}

// ConnID names this socket in the player's shared presence.
func (c *Client) ConnID() string { return c.connID }

// LeavePresence drops this socket, a participant of roomID, from the
// player's shared presence and reports whether the room should learn that
// the player went offline: no other socket of theirs is in the room, on
// this replica or any other. A socket elsewhere (a reconnect that reached
// another replica) keeps the player online. Call it after the client left
// the hub's room index. When Redis cannot answer, only this replica's
// sockets decide, as before presence was shared.
func (c *Client) LeavePresence(ctx context.Context, ps *presence.Store, roomID uuid.UUID) bool {
	res, err := ps.Leave(ctx, c.PlayerID, roomID, c.connID)
	local := c.hub.HasParticipant(roomID, c.PlayerID)
	if err != nil {
		slog.WarnContext(ctx, "ws: presence leave", "player_id", c.PlayerID, "room_id", roomID, "error", err)
		return !local
	}
	// A socket of this replica that joined the room but has not written
	// presence yet is not in the shared set: it still counts.
	return !res.InRoom && !local
}

// WentOffline reports what the presence leave on socket close found (see
// LeavePresence); false when the socket held no presence.
func (c *Client) WentOffline() bool { return c.offline.Load() }

// controlMessage is the JSON format for client-to-server control messages.
type controlMessage struct {
	Action string `json:"action"`
	RoomID string `json:"room_id,omitempty"`
}

// ReadPump reads incoming messages and processes control messages
// (subscribe_room, unsubscribe_room). On exit it cleans up room + player
// subscriptions and marks presence offline.
// A span is opened for the lifetime of the connection and closed on disconnect.
func (c *Client) ReadPump() {
	_, span := otel.Tracer("ws-gateway").Start(context.Background(), "ws.connection",
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			attribute.String("player_id", c.PlayerID.String()),
			attribute.String("room_id", c.RoomID.String()),
			attribute.Bool("spectator", c.IsSpectator()),
		),
	)
	defer span.End()

	wsConnectionsActive.Inc()
	defer func() {
		wsConnectionsActive.Dec()
		c.roomMu.Lock()
		c.roomGone = true
		c.roomMu.Unlock()
		if roomID := c.CurrentRoom(); roomID != uuid.Nil {
			c.hub.UnsubscribeRoom(roomID, c)
		}
		// Every client is in the player index (spectators included), so
		// always remove it or its listener goroutine leaks.
		c.hub.UnsubscribePlayer(c.PlayerID, c)
		_ = c.conn.Close()
		if ps := c.presenceStore(); ps != nil && !c.IsSpectator() {
			c.offline.Store(c.LeavePresence(context.Background(), ps, c.CurrentRoom()))
		}
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				slog.Info("ws: read error", "error", err)
			}
			break
		}
		c.handleMessage(msg)
	}
}

// handleMessage applies the per-socket rate limit, then the control
// message. Over the limit the message is dropped; a client that keeps
// going is closed with CloseRateLimited, and ReadPump keeps reading (and
// dropping) until WritePump has sent the close frame and closed the socket.
func (c *Client) handleMessage(msg []byte) {
	if c.limiter == nil {
		c.limiter = newControlLimiter(time.Now)
	}
	switch c.limiter.allow() {
	case limitAllow:
		c.handleControl(msg)
	case limitDrop:
		wsControlThrottled.Inc()
	case limitClose:
		wsControlThrottled.Inc()
		if c.closeWith(sharedws.CloseRateLimited, "rate_limited") {
			wsControlRateClosed.Inc()
			slog.Warn("ws: closing socket over the message rate limit", "player_id", c.PlayerID)
		}
	}
}

func (c *Client) handleControl(msg []byte) {
	var ctrl controlMessage
	if err := json.Unmarshal(msg, &ctrl); err != nil {
		return
	}
	c.roomMu.Lock()
	defer c.roomMu.Unlock()
	c.roomGen++
	switch ctrl.Action {
	case "subscribe_room":
		if c.OnRoomSubscribe == nil {
			return
		}
		roomID, err := uuid.Parse(ctrl.RoomID)
		if err != nil {
			return
		}
		// Unsubscribe from previous room if any.
		c.unsubscribeRoomLocked()
		c.OnRoomSubscribe(c, roomID)
	case "unsubscribe_room":
		c.unsubscribeRoomLocked()
	}
}

func (c *Client) unsubscribeRoomLocked() {
	if c.OnRoomUnsubscribe == nil || c.RoomID == uuid.Nil {
		return
	}
	c.OnRoomUnsubscribe(c)
}

// CurrentRoom returns the room the client is subscribed to, or uuid.Nil.
func (c *Client) CurrentRoom() uuid.UUID {
	c.roomMu.Lock()
	defer c.roomMu.Unlock()
	return c.RoomID
}

// roomSnapshot returns the current room and subscription generation.
func (c *Client) roomSnapshot() (uuid.UUID, uint64) {
	c.roomMu.Lock()
	defer c.roomMu.Unlock()
	return c.RoomID, c.roomGen
}

// leaveRoom removes a client that may no longer see roomID, provided its
// subscription is still the one seen at generation gen. A player socket
// leaves the room and stays open for its player channel; a dedicated room
// socket has nothing else to carry, so it is closed.
func (c *Client) leaveRoom(roomID uuid.UUID, gen uint64) {
	c.roomMu.Lock()
	defer c.roomMu.Unlock()
	if c.roomGone || c.RoomID != roomID || c.roomGen != gen {
		return
	}
	c.roomGen++
	if c.OnRoomUnsubscribe == nil {
		c.closeSend()
		return
	}
	c.OnRoomUnsubscribe(c)
	if msg, err := json.Marshal(Event{
		Type:    sharedws.EventRoomUnsubscribed,
		Payload: map[string]string{"room_id": roomID.String()},
	}); err == nil {
		c.trySendOrDrop(msg)
	}
}

// WritePump fans out messages from the send channel to the WebSocket.
// For participant clients it also runs a presence heartbeat every 15s.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	// The heartbeat always ticks: a player-channel client only gets a
	// presence store once it subscribes to a room, which happens after
	// WritePump has started.
	heartbeat := time.NewTicker(heartbeatPeriod)
	defer heartbeat.Stop()

	// The socket must not outlive the access token it was authenticated
	// with: at exp it is closed with CloseTokenExpired and the client
	// reconnects with a refreshed token (which the handshake checks again,
	// denylist included).
	var expired <-chan time.Time
	if !c.expiresAt.IsZero() {
		t := time.NewTimer(time.Until(c.expiresAt))
		defer t.Stop()
		expired = t.C
	}

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, c.closeFrame())
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				slog.Info("ws: write error", "error", err)
				return
			}

		case <-expired:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			_ = c.conn.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(sharedws.CloseTokenExpired, "token_expired"))
			return

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}

		case <-heartbeat.C:
			ps := c.presenceStore()
			if ps == nil || c.IsSpectator() {
				continue
			}
			go func() {
				if err := ps.Set(context.Background(), c.PlayerID, c.CurrentRoom(), c.connID); err != nil {
					slog.Error("ws: presence heartbeat", "error", err)
				}
			}()
		}
	}
}
