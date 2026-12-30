package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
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

// mutableGameClient answers IsParticipant from fields a test can change.
type mutableGameClient struct {
	gamev1.GameServiceClient
	mu          sync.Mutex
	participant bool
	spectators  bool
}

func (f *mutableGameClient) set(participant, spectators bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.participant, f.spectators = participant, spectators
}

func (f *mutableGameClient) IsParticipant(_ context.Context, _ *gamev1.IsParticipantRequest, _ ...grpc.CallOption) (*gamev1.IsParticipantResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &gamev1.IsParticipantResponse{IsParticipant: f.participant, SpectatorsAllowed: f.spectators}, nil
}

func (f *mutableGameClient) GetRoomPlayers(_ context.Context, _ *gamev1.GetRoomPlayersRequest, _ ...grpc.CallOption) (*gamev1.GetRoomPlayersResponse, error) {
	return &gamev1.GetRoomPlayersResponse{}, nil
}

// keepPublishing republishes ev every 50ms until the test's stop func runs.
// The hub's Redis room listener subscribes asynchronously, so a single
// publish right after connecting can be missed; the events used here are
// idempotent.
func keepPublishing(t *testing.T, rdb *redis.Client, roomID uuid.UUID, ev sharedws.Event) (stop func()) {
	t.Helper()
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			msg, _ := sharedws.NewRoomMessage(context.Background(), false, ev)
			_ = rdb.Publish(context.Background(), sharedws.RoomChannelKey(roomID), msg).Err()
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	return func() { close(done); <-finished }
}

// readUntil reads events until one of type want arrives; it fails the test
// if any event in forbidden arrives first or nothing arrives in time.
func readUntil(t *testing.T, conn *websocket.Conn, want sharedws.EventType, forbidden ...sharedws.EventType) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		var ev sharedws.Event
		if err := conn.ReadJSON(&ev); err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		for _, f := range forbidden {
			if ev.Type == f {
				t.Fatalf("received %s while waiting for %s", f, want)
			}
		}
		if ev.Type == want {
			return
		}
	}
}

// A player who leaves a room that admits no spectators used to keep its room
// subscription, and so the room's chat and game events, for as long as the
// socket stayed open.
func TestPlayerHandler_DropsRoomAfterPlayerLeaves(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	gc := &mutableGameClient{participant: true}
	h := hub.New(rdb)
	h.SetRoomAuthorizer(RoomAuthorizer(gc))
	playerID, roomID := uuid.New(), uuid.New()

	conn := connectAndSubscribe(t, gc, presence.New(rdb), h, playerID, roomID)
	defer func() { _ = conn.Close() }()

	gc.set(false, false) // left the room; spectators not allowed
	stop := keepPublishing(t, rdb, roomID, sharedws.Event{Type: sharedws.EventPlayerLeft, Payload: map[string]string{"player_id": playerID.String()}})
	readUntil(t, conn, sharedws.EventRoomUnsubscribed)
	stop()

	// The socket is out of the room index, so no later room event reaches it.
	if h.HasParticipant(roomID, playerID) || h.SpectatorCount(roomID) != 0 {
		t.Fatal("socket still subscribed to the room")
	}
}

// A participant who leaves is dropped even when the room admits spectators:
// watching again goes through subscribe_room and its checks.
func TestPlayerHandler_LeaverDroppedWhenSpectatorsAllowed(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	gc := &mutableGameClient{participant: true, spectators: true}
	h := hub.New(rdb)
	h.SetRoomAuthorizer(RoomAuthorizer(gc))
	playerID, roomID := uuid.New(), uuid.New()

	conn := connectAndSubscribe(t, gc, presence.New(rdb), h, playerID, roomID)
	defer func() { _ = conn.Close() }()

	gc.set(false, true)
	stop := keepPublishing(t, rdb, roomID, sharedws.Event{Type: sharedws.EventPlayerLeft, Payload: map[string]string{"player_id": playerID.String()}})
	readUntil(t, conn, sharedws.EventRoomUnsubscribed)
	stop()
	if h.HasParticipant(roomID, playerID) {
		t.Fatal("leaver still counted as a participant")
	}
}

// Switching spectators off closes dedicated room sockets held by spectators.
func TestRoomHandler_ClosesSpectatorWhenSpectatorsSwitchedOff(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	gc := &mutableGameClient{participant: false, spectators: true}
	h := hub.New(rdb)
	h.SetRoomAuthorizer(RoomAuthorizer(gc))
	playerID, roomID := uuid.New(), uuid.New()

	rh := RoomHandler(h, presence.New(rdb), allVisible{}, nil, gc)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(middleware.ContextWithPlayer(r.Context(), playerID, "p", "player"))
		rctx := chiRouteContext(r, "roomID", roomID.String())
		rh(w, rctx)
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	deadline := time.Now().Add(5 * time.Second)
	for h.SpectatorCount(roomID) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("spectator never joined")
		}
		time.Sleep(10 * time.Millisecond)
	}

	gc.set(false, false)
	stop := keepPublishing(t, rdb, roomID, sharedws.Event{Type: sharedws.EventSettingUpdated, Payload: map[string]string{"key": "allow_spectators", "value": "no"}})
	defer stop()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseNoStatusReceived) || websocket.IsUnexpectedCloseError(err) {
				return
			}
			t.Fatalf("expected the socket to be closed, got %v", err)
		}
	}
}

// chiRouteContext attaches a chi URL param the way the router would.
func chiRouteContext(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}
