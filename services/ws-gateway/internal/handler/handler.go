// Package handler contains the WebSocket upgrade handlers for ws-gateway.
//
// All external data access uses gRPC:
//   - game.v1.GameService/IsParticipant — participant vs spectator check
//   - game.v1.GameService/GetRoomPlayers — presence snapshot on connect
//   - user.v1.UserService/CheckBan — ban check
//   - user.v1.UserService/GetPresenceVisibility, through presence.Visibility:
//     who may be shown online
package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/recess/services/ws-gateway/internal/hub"
	"github.com/recess/services/ws-gateway/internal/presence"
	"github.com/recess/shared/config"
	"github.com/recess/shared/middleware"
	gamev1 "github.com/recess/shared/proto/game/v1"
	userv1 "github.com/recess/shared/proto/user/v1"
	sharedws "github.com/recess/shared/ws"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// allowedOrigins is parsed once from the ALLOWED_ORIGINS env var (comma-separated).
// When empty, only same-origin handshakes are accepted (see checkOrigin).
var allowedOrigins = parseAllowedOrigins()

func parseAllowedOrigins() map[string]struct{} {
	raw := config.Env("ALLOWED_ORIGINS", "")
	if raw == "" {
		return nil
	}
	m := make(map[string]struct{})
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			m[o] = struct{}{}
		}
	}
	return m
}

// checkOrigin rejects cross-site WebSocket hijacking: a page on another
// origin opening a socket that rides the player's session cookie. With
// ALLOWED_ORIGINS set, the Origin must be listed. Without it, the Origin host
// must match the Host the request was sent to, which still covers local
// setups (Traefik on localhost, the Vite proxy, which keeps the Host). A
// missing Origin is accepted there, since browsers always send one.
func checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if len(allowedOrigins) == 0 {
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		return err == nil && strings.EqualFold(u.Host, r.Host)
	}
	_, ok := allowedOrigins[origin]
	return ok
}

// refuseWhileDraining answers 503 once the replica is draining, so a client
// reconnecting before readiness has pulled this replica out of rotation
// retries and reaches another one instead of a socket about to close.
func refuseWhileDraining(w http.ResponseWriter, h *hub.Hub) bool {
	if !h.Draining() {
		return false
	}
	w.Header().Set("Retry-After", "1")
	http.Error(w, "shutting down", http.StatusServiceUnavailable)
	return true
}

// refuseBadHandshake rejects what Upgrade would reject (not a WebSocket
// handshake, a foreign Origin) before the handler subscribes the client:
// subscribing costs a Redis round trip, so a refused request must not.
func refuseBadHandshake(w http.ResponseWriter, r *http.Request) bool {
	if !websocket.IsWebSocketUpgrade(r) {
		http.Error(w, "websocket handshake required", http.StatusBadRequest)
		return true
	}
	if !checkOrigin(r) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return true
	}
	return false
}

// subscribeBeforeUpgrade: the handlers subscribe a client to its Redis
// channels, and wait for Redis to confirm, before answering the upgrade. The
// browser sees the socket open only once the upgrade answers, so an event
// published right after that (a match found, a DM) is already routed to the
// client; it waits in the client's send buffer until the write pump starts.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     checkOrigin,
}

// RoomHandler upgrades a WebSocket connection for a room.
// Determines participant vs spectator status via game.v1.IsParticipant gRPC.
func RoomHandler(h *hub.Hub, ps *presence.Store, vis presence.Visibility, uc userv1.UserServiceClient, gc gamev1.GameServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		playerID, ok := middleware.PlayerIDFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		// Drop the request's cancellation for the pre-upgrade gRPC checks: the
		// HTTP request context is canceled when the browser closes the
		// connection during fast React re-renders, causing "context canceled"
		// on the gRPC round-trip.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()

		// Ban check via user-service gRPC.
		if uc != nil {
			resp, err := uc.CheckBan(ctx, &userv1.CheckBanRequest{PlayerId: playerID.String()})
			if err != nil {
				http.Error(w, "failed to verify player status", http.StatusInternalServerError)
				return
			}
			if resp.IsBanned {
				http.Error(w, "player is banned", http.StatusForbidden)
				return
			}
		}

		// Participant + spectator check via game-server gRPC.
		isParticipant, spectatorsAllowed, err := checkParticipant(ctx, gc, roomID, playerID)
		if err != nil {
			if status.Code(err) == codes.Unavailable {
				http.Error(w, "room access check unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "room not found", http.StatusNotFound)
			return
		}

		if !isParticipant && !spectatorsAllowed {
			http.Error(w, "spectators not allowed in this room", http.StatusForbidden)
			return
		}

		if refuseWhileDraining(w, h) {
			return
		}
		// The 429 comes before the handshake check: the client reads it
		// with a plain GET (the browser hides a failed handshake's status).
		if !h.AcquireConn(playerID) {
			http.Error(w, "too many connections", http.StatusTooManyRequests)
			return
		}
		if refuseBadHandshake(w, r) {
			h.ReleaseConn(playerID)
			return
		}
		spectator := !isParticipant
		c := hub.NewClient(h, roomID, playerID, nil, spectator, ps)
		setSession(c, r)
		// Subscribe before the upgrade (see subscribeBeforeUpgrade).
		h.SubscribeRoom(roomID, c)     //nolint:contextcheck // the room listener follows its subscribers, not this request
		h.SubscribePlayer(playerID, c) //nolint:contextcheck // the player listener follows its connections, not this request
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			h.UnsubscribeRoom(roomID, c)
			h.UnsubscribePlayer(playerID, c)
			h.ReleaseConn(playerID)
			// While subscribed, the client counted for HasParticipant and
			// SpectatorCount: undo what a close in that window skipped.
			offline := !spectator && ps != nil && c.LeavePresence(context.WithoutCancel(r.Context()), ps, roomID)
			publishRoomLeave(h, vis, roomID, playerID, spectator, offline) //nolint:contextcheck // same background publish as on a socket close
			return
		}
		c.Attach(conn)

		if spectator {
			h.Publish(ctx, roomID, hub.Event{
				Type:    sharedws.EventSpectatorJoined,
				Payload: map[string]any{"spectator_count": h.SpectatorCount(roomID)},
			})
		}

		if !spectator && ps != nil {
			_ = ps.Set(ctx, playerID, roomID, c.ConnID())

			// Publish presence_on to the room channel.
			publishPresence(ctx, h, vis, roomID, playerID, true)

			// Send presence snapshot directly to this client. Everyone in it
			// is seated with this participant, so it ignores the setting.
			roomPlayerIDs, _ := getRoomPlayerIDs(ctx, gc, roomID)
			if onlineMap, err := ps.ListOnline(ctx, roomPlayerIDs); err == nil {
				for id, online := range onlineMap {
					snapshot, _ := json.Marshal(hub.Event{
						Type: sharedws.EventPresenceUpdate,
						Payload: map[string]any{
							"player_id": id.String(),
							"online":    online,
						},
					})
					h.SendDirect(c, snapshot)
				}
			}
		}

		go func() { //nolint:contextcheck // the read pump runs for the connection, after the handler returns
			c.ReadPump()
			h.ReleaseConn(playerID)
			publishRoomLeave(h, vis, roomID, playerID, spectator, c.WentOffline())
		}()
		go c.WritePump() //nolint:contextcheck // the write pump runs for the connection, after the handler returns
	}
}

// PlayerHandler upgrades a WebSocket connection for a player's personal channel.
// Starts with player-scoped events only (DMs, notifications, queue). The client
// can dynamically subscribe to a room channel by sending a subscribe_room
// control message — this replaces opening a separate RoomSocket connection.
func PlayerHandler(h *hub.Hub, ps *presence.Store, vis presence.Visibility, uc userv1.UserServiceClient, gc gamev1.GameServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := middleware.PlayerIDFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		// Detached from the request's cancellation, as in RoomHandler.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()

		// Ban check via user-service gRPC.
		if uc != nil {
			resp, err := uc.CheckBan(ctx, &userv1.CheckBanRequest{PlayerId: playerID.String()})
			if err != nil {
				http.Error(w, "failed to verify player status", http.StatusInternalServerError)
				return
			}
			if resp.IsBanned {
				http.Error(w, "player is banned", http.StatusForbidden)
				return
			}
		}

		if refuseWhileDraining(w, h) {
			return
		}
		// The 429 comes before the handshake check: the client reads it
		// with a plain GET (the browser hides a failed handshake's status).
		if !h.AcquireConn(playerID) {
			http.Error(w, "too many connections", http.StatusTooManyRequests)
			return
		}
		if refuseBadHandshake(w, r) {
			h.ReleaseConn(playerID)
			return
		}
		c := hub.NewClient(h, uuid.Nil, playerID, nil, false, nil)
		setSession(c, r)

		// Room subscription callbacks — called from ReadPump when the client
		// sends subscribe_room / unsubscribe_room control messages.
		c.OnRoomSubscribe = func(c *hub.Client, roomID uuid.UUID) { //nolint:contextcheck // runs on a client control message, after the handler returns
			rctx, rcancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer rcancel()

			isParticipant, spectatorsAllowed, err := checkParticipant(rctx, gc, roomID, c.PlayerID)
			if err != nil {
				slog.WarnContext(rctx, "ws: subscribe_room check failed", "room_id", roomID, "error", err)
				return
			}
			if !isParticipant && !spectatorsAllowed {
				return
			}

			spectator := !isParticipant
			c.RoomID = roomID
			c.SetSpectator(spectator)

			if !spectator {
				c.SetPresence(ps)
			}

			h.SubscribeRoom(roomID, c)

			if spectator {
				h.Publish(rctx, roomID, hub.Event{
					Type:    sharedws.EventSpectatorJoined,
					Payload: map[string]any{"spectator_count": h.SpectatorCount(roomID)},
				})
			}

			if !spectator && ps != nil {
				_ = ps.Set(rctx, c.PlayerID, roomID, c.ConnID())
				publishPresence(rctx, h, vis, roomID, c.PlayerID, true)
				roomPlayerIDs, _ := getRoomPlayerIDs(rctx, gc, roomID)
				if onlineMap, err := ps.ListOnline(rctx, roomPlayerIDs); err == nil {
					for id, online := range onlineMap {
						snapshot, _ := json.Marshal(hub.Event{
							Type: sharedws.EventPresenceUpdate,
							Payload: map[string]any{
								"player_id": id.String(),
								"online":    online,
							},
						})
						h.SendDirect(c, snapshot)
					}
				}
			}

			// Ack so the client knows the subscription is active.
			ack, _ := json.Marshal(hub.Event{
				Type: "room_subscribed",
				Payload: map[string]any{
					"room_id":   roomID.String(),
					"spectator": spectator,
				},
			})
			h.SendDirect(c, ack)
		}

		c.OnRoomUnsubscribe = func(c *hub.Client) { //nolint:contextcheck // runs on a client control message, after the handler returns
			roomID := c.RoomID
			spectator := c.IsSpectator()

			h.UnsubscribeRoom(roomID, c)
			offline := !spectator && ps != nil && c.LeavePresence(context.Background(), ps, roomID)
			publishRoomLeave(h, vis, roomID, c.PlayerID, spectator, offline)

			c.RoomID = uuid.Nil
			c.SetSpectator(false)
			c.SetPresence(nil)
		}

		// Subscribe before the upgrade (see subscribeBeforeUpgrade).
		h.SubscribePlayer(playerID, c) //nolint:contextcheck // the player listener follows its connections, not this request
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			h.UnsubscribePlayer(playerID, c)
			h.ReleaseConn(playerID)
			return
		}
		c.Attach(conn)

		go func() { //nolint:contextcheck // the read pump runs for the connection, after the handler returns
			c.ReadPump()
			h.ReleaseConn(playerID)
			// ReadPump already left the room and the shared presence, but
			// the rest of the room still has to learn that this player (or
			// spectator) is gone.
			if roomID := c.CurrentRoom(); roomID != uuid.Nil {
				publishRoomLeave(h, vis, roomID, c.PlayerID, c.IsSpectator(), c.WentOffline())
			}
		}()
		go c.WritePump() //nolint:contextcheck // the write pump runs for the connection, after the handler returns
	}
}

// setSession copies the access token's family and expiry, which the auth
// middleware put in the request context, onto the client.
func setSession(c *hub.Client, r *http.Request) {
	sid, _ := middleware.SessionIDFromContext(r.Context())
	exp, _ := middleware.TokenExpiryFromContext(r.Context())
	c.SetSession(sid, exp)
}

// publishRoomLeave tells the rest of a room that a client left it: the new
// spectator count for spectators, presence offline for a participant when
// offline says no other socket of theirs is in the room on any replica
// (hub.Client.LeavePresence). It must run after the client is removed from
// the room index so the count is right. It uses a background context
// because the HTTP request context is gone by the time a socket closes.
func publishRoomLeave(h *hub.Hub, vis presence.Visibility, roomID, playerID uuid.UUID, spectator, offline bool) {
	ctx := context.Background()
	if spectator {
		h.Publish(ctx, roomID, hub.Event{
			Type:    sharedws.EventSpectatorLeft,
			Payload: map[string]any{"spectator_count": h.SpectatorCount(roomID)},
		})
		return
	}
	// Another socket of the same player is still in the room (second tab, or
	// a reconnect that overlapped this socket's close, on any replica): they
	// are not gone.
	if !offline {
		return
	}
	publishPresence(ctx, h, vis, roomID, playerID, false)
}

// publishPresence tells a room that a participant came online or went
// offline. Players seated together always see each other: presence is part
// of play there. Spectators only see players who show their online status;
// for anyone else, or when visibility cannot be determined (or vis is nil),
// the event goes to participants only.
func publishPresence(ctx context.Context, h *hub.Hub, vis presence.Visibility, roomID, playerID uuid.UUID, online bool) {
	event := hub.Event{
		Type: sharedws.EventPresenceUpdate,
		Payload: map[string]any{
			"player_id": playerID.String(),
			"online":    online,
		},
	}
	if vis != nil && vis.Visible(ctx, []uuid.UUID{playerID})[playerID] {
		h.Publish(ctx, roomID, event)
		return
	}
	h.PublishParticipants(ctx, roomID, event)
}

// PresenceHandler returns the online/offline status for a list of player IDs.
// GET /api/v1/presence?ids=uuid1,uuid2,...
//
// A player who turned "show online status" off is reported offline to
// everyone but themselves, as is one whose visibility cannot be determined
// (vis fails closed). Seated players see each other through room presence
// events instead.
func PresenceHandler(ps *presence.Store, vis presence.Visibility) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idsParam := r.URL.Query().Get("ids")
		if idsParam == "" {
			http.Error(w, "ids query param required", http.StatusBadRequest)
			return
		}

		parts := strings.Split(idsParam, ",")
		ids := make([]uuid.UUID, 0, len(parts))
		for _, s := range parts {
			id, err := uuid.Parse(strings.TrimSpace(s))
			if err != nil {
				continue
			}
			ids = append(ids, id)
		}

		if len(ids) == 0 {
			http.Error(w, "no valid ids", http.StatusBadRequest)
			return
		}

		// Cap at 100 to prevent abuse.
		if len(ids) > 100 {
			ids = ids[:100]
		}

		online, err := ps.ListOnline(r.Context(), ids)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		viewer, _ := middleware.PlayerIDFromContext(r.Context())
		var others []uuid.UUID
		for id, ok := range online {
			if ok && id != viewer {
				others = append(others, id)
			}
		}
		visible := map[uuid.UUID]bool{}
		if vis != nil && len(others) > 0 {
			visible = vis.Visible(r.Context(), others)
		}

		result := make(map[string]bool, len(online))
		for id, ok := range online {
			result[id.String()] = ok && (id == viewer || visible[id])
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

// RoomAuthorizer adapts game.v1.IsParticipant for hub revalidation.
func RoomAuthorizer(gc gamev1.GameServiceClient) hub.RoomAuthorizer {
	return func(ctx context.Context, roomID, playerID uuid.UUID) (bool, bool, error) {
		return checkParticipant(ctx, gc, roomID, playerID)
	}
}

// checkParticipant calls game.v1.IsParticipant gRPC.
// Returns (isParticipant, spectatorsAllowed, error).
func checkParticipant(ctx context.Context, gc gamev1.GameServiceClient, roomID, playerID uuid.UUID) (bool, bool, error) {
	resp, err := gc.IsParticipant(ctx, &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: playerID.String(),
	})
	if err != nil {
		return false, false, err
	}
	return resp.IsParticipant, resp.SpectatorsAllowed, nil
}

// getRoomPlayerIDs fetches room player IDs via game.v1.GetRoomPlayers gRPC.
func getRoomPlayerIDs(ctx context.Context, gc gamev1.GameServiceClient, roomID uuid.UUID) ([]uuid.UUID, error) {
	resp, err := gc.GetRoomPlayers(ctx, &gamev1.GetRoomPlayersRequest{RoomId: roomID.String()})
	if err != nil {
		slog.ErrorContext(ctx, "ws-gateway: get room players gRPC failed", "room_id", roomID, "error", err)
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(resp.PlayerIds))
	for _, s := range resp.PlayerIds {
		id, err := uuid.Parse(s)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}
