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
	gamev1 "github.com/recess/shared/proto/game/v1"
	"github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

// fakeGameClient answers the two game-server calls the WS handlers make.
type fakeGameClient struct {
	gamev1.GameServiceClient
	participant bool
	players     []string
}

func (f *fakeGameClient) IsParticipant(_ context.Context, _ *gamev1.IsParticipantRequest, _ ...grpc.CallOption) (*gamev1.IsParticipantResponse, error) {
	return &gamev1.IsParticipantResponse{IsParticipant: f.participant, SpectatorsAllowed: true}, nil
}

func (f *fakeGameClient) GetRoomPlayers(_ context.Context, _ *gamev1.GetRoomPlayersRequest, _ ...grpc.CallOption) (*gamev1.GetRoomPlayersResponse, error) {
	return &gamev1.GetRoomPlayersResponse{PlayerIds: f.players}, nil
}

// connectAndSubscribe opens a player socket, subscribes it to roomID and
// waits for the room_subscribed ack.
func connectAndSubscribe(t *testing.T, gc gamev1.GameServiceClient, ps *presence.Store, h *hub.Hub, playerID, roomID uuid.UUID) *websocket.Conn {
	t.Helper()
	handler := PlayerHandler(h, ps, nil, gc)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r.WithContext(middleware.ContextWithPlayer(r.Context(), playerID, "p", "user")))
	}))
	t.Cleanup(srv.Close)

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if err := conn.WriteJSON(map[string]string{"action": "subscribe_room", "room_id": roomID.String()}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		var ev sharedws.Event
		if err := conn.ReadJSON(&ev); err != nil {
			t.Fatalf("waiting for room_subscribed: %v", err)
		}
		if ev.Type == "room_subscribed" {
			return conn
		}
	}
}

// nextRoomEvent reads room-channel envelopes until one of the wanted type arrives.
func nextRoomEvent(t *testing.T, ch <-chan *redisMessage, want sharedws.EventType) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case msg := <-ch:
			var env sharedws.FilteredEnvelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				t.Fatalf("envelope: %v", err)
			}
			var ev struct {
				Type    sharedws.EventType `json:"type"`
				Payload map[string]any     `json:"payload"`
			}
			if err := json.Unmarshal(env.Data, &ev); err != nil {
				t.Fatalf("event: %v", err)
			}
			if ev.Type == want {
				return ev.Payload
			}
		case <-deadline:
			t.Fatalf("no %s event published", want)
			return nil
		}
	}
}

type redisMessage struct{ Payload string }

// watchRoom subscribes to the room's Redis channel before the test acts so no
// published event is missed.
func watchRoom(t *testing.T, rdb *redis.Client, roomID uuid.UUID) <-chan *redisMessage {
	t.Helper()
	sub := rdb.Subscribe(context.Background(), sharedws.RoomChannelKey(roomID))
	t.Cleanup(func() { _ = sub.Close() })
	if _, err := sub.Receive(context.Background()); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	ch := make(chan *redisMessage, 16)
	go func() {
		for m := range sub.Channel() {
			ch <- &redisMessage{Payload: m.Payload}
		}
	}()
	return ch
}

func TestPlayerHandler_ParticipantCloseBroadcastsOffline(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	ps := presence.New(rdb)
	playerID, roomID := uuid.New(), uuid.New()
	gc := &fakeGameClient{participant: true, players: []string{playerID.String()}}

	ch := watchRoom(t, rdb, roomID)

	conn := connectAndSubscribe(t, gc, ps, h, playerID, roomID)
	if p := nextRoomEvent(t, ch, sharedws.EventPresenceUpdate); p["online"] != true {
		t.Fatalf("expected online=true on subscribe, got %v", p)
	}

	_ = conn.Close()

	p := nextRoomEvent(t, ch, sharedws.EventPresenceUpdate)
	if p["online"] != false || p["player_id"] != playerID.String() {
		t.Fatalf("expected presence offline for %s, got %v", playerID, p)
	}
}

func TestPlayerHandler_SpectatorCloseBroadcastsSpectatorLeft(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	ps := presence.New(rdb)
	playerID, roomID := uuid.New(), uuid.New()
	gc := &fakeGameClient{participant: false}

	ch := watchRoom(t, rdb, roomID)

	conn := connectAndSubscribe(t, gc, ps, h, playerID, roomID)
	if p := nextRoomEvent(t, ch, sharedws.EventSpectatorJoined); p["spectator_count"] != float64(1) {
		t.Fatalf("expected spectator_count=1 on join, got %v", p)
	}

	_ = conn.Close()

	if p := nextRoomEvent(t, ch, sharedws.EventSpectatorLeft); p["spectator_count"] != float64(0) {
		t.Fatalf("expected spectator_count=0 after close, got %v", p)
	}
}

// Closing one of two sockets of the same player (second tab, or a reconnect
// overlapping the old socket's close) must not mark the player offline.
func TestPlayerHandler_CloseWithAnotherSocketStaysOnline(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	ps := presence.New(rdb)
	playerID, roomID := uuid.New(), uuid.New()
	gc := &fakeGameClient{participant: true, players: []string{playerID.String()}}
	ch := watchRoom(t, rdb, roomID)

	first := connectAndSubscribe(t, gc, ps, h, playerID, roomID)
	second := connectAndSubscribe(t, gc, ps, h, playerID, roomID)
	_ = first.Close()

	deadline := time.After(500 * time.Millisecond)
	for done := false; !done; {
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
				t.Fatal("player marked offline while another socket is still in the room")
			}
		case <-deadline:
			done = true
		}
	}
	if online, _ := ps.IsOnline(context.Background(), playerID); !online {
		t.Error("presence key deleted while another socket is still connected")
	}

	_ = second.Close()
	if p := nextRoomEvent(t, ch, sharedws.EventPresenceUpdate); p["online"] != false {
		t.Fatalf("expected offline after the last socket closed, got %v", p)
	}
}
