package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/recess/services/ws-gateway/internal/hub"
	"github.com/recess/services/ws-gateway/internal/presence"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

// A player whose connection drops reconnects to another ws-gateway replica
// before the first replica notices the old socket is gone. When the old
// socket finally closes, the player must stay online: the other replica
// still holds a socket in the room. Two hubs on one Redis are two replicas.
func TestReconnectToAnotherReplicaStaysOnline(t *testing.T) {
	for _, tc := range []struct {
		name string
		// dialB opens the player's second socket on replica B.
		dialB func(t *testing.T, gc *fakeGameClient, ps *presence.Store, h *hub.Hub, playerID, roomID uuid.UUID) *websocket.Conn
	}{
		{"player socket", connectAndSubscribeGC},
		{"room socket", connectRoomSocket},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rdb, _ := testutil.NewTestRedis(t)
			replicaA, replicaB := hub.New(rdb), hub.New(rdb)
			ps := presence.New(rdb)
			playerID, roomID := uuid.New(), uuid.New()
			gc := &fakeGameClient{participant: true, players: []string{playerID.String()}}
			ch := watchRoom(t, rdb, roomID)

			oldConn := connectAndSubscribe(t, gc, ps, replicaA, playerID, roomID)
			newConn := tc.dialB(t, gc, ps, replicaB, playerID, roomID)
			waitOnlineEvents(t, ch, 2)

			_ = oldConn.Close()
			waitParticipantGone(t, replicaA, roomID, playerID)
			expectNoOffline(t, ch, 300*time.Millisecond)
			if online, _ := ps.IsOnline(context.Background(), playerID); !online {
				t.Fatal("presence key cleared while replica B still holds a socket")
			}

			_ = newConn.Close()
			if p := nextRoomEvent(t, ch, sharedws.EventPresenceUpdate); p["online"] != false {
				t.Fatalf("expected offline once the last socket closed, got %v", p)
			}
			if online, _ := ps.IsOnline(context.Background(), playerID); online {
				t.Fatal("presence key kept after the last socket closed")
			}
		})
	}
}

func connectAndSubscribeGC(t *testing.T, gc *fakeGameClient, ps *presence.Store, h *hub.Hub, playerID, roomID uuid.UUID) *websocket.Conn {
	t.Helper()
	return connectAndSubscribe(t, gc, ps, h, playerID, roomID)
}

// connectRoomSocket opens a room socket (RoomHandler) for a participant.
func connectRoomSocket(t *testing.T, gc *fakeGameClient, ps *presence.Store, h *hub.Hub, playerID, roomID uuid.UUID) *websocket.Conn {
	t.Helper()
	rh := RoomHandler(h, ps, allVisible{}, nil, gc)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(middleware.ContextWithPlayer(r.Context(), playerID, "p", "player"))
		rh(w, chiRouteContext(r, "roomID", roomID.String()))
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial room socket: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// waitOnlineEvents reads n presence online events, one per socket joining.
func waitOnlineEvents(t *testing.T, ch <-chan *redisMessage, n int) {
	t.Helper()
	for range n {
		if p := nextRoomEvent(t, ch, sharedws.EventPresenceUpdate); p["online"] != true {
			t.Fatalf("expected online on join, got %v", p)
		}
	}
}

// waitParticipantGone waits until the replica dropped the closed socket, so
// its presence leave has run.
func waitParticipantGone(t *testing.T, h *hub.Hub, roomID, playerID uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.HasParticipant(roomID, playerID) {
		if time.Now().After(deadline) {
			t.Fatal("replica never dropped the closed socket")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// expectNoOffline fails if a presence offline event arrives within d.
func expectNoOffline(t *testing.T, ch <-chan *redisMessage, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case msg := <-ch:
			var env sharedws.FilteredEnvelope
			_ = json.Unmarshal([]byte(msg.Payload), &env)
			var ev struct {
				Type    sharedws.EventType `json:"type"`
				Payload map[string]any     `json:"payload"`
			}
			_ = json.Unmarshal(env.Data, &ev)
			if ev.Type == sharedws.EventPresenceUpdate && ev.Payload["online"] == false {
				t.Fatal("player marked offline while another replica holds a socket in the room")
			}
		case <-deadline:
			return
		}
	}
}
