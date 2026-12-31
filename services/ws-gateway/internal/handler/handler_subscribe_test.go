package handler

import (
	"context"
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

// A player event published the moment the socket opens (a match found, a
// DM) used to be lost: the gateway subscribed to the player channel in the
// background after the upgrade. The handshake now answers only after the
// subscription is confirmed.
func TestPlayerHandler_EventPublishedRightAfterConnectIsDelivered(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	handler := PlayerHandler(h, presence.New(rdb), allVisible{}, nil, &fakeGameClient{})
	ids := make(chan uuid.UUID, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r.WithContext(middleware.ContextWithPlayer(r.Context(), <-ids, "p", "player")))
	}))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	for i := range 20 {
		playerID := uuid.New()
		ids <- playerID
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		msg := `{"type":"match_found","payload":{"match_id":"m"}}`
		if err := rdb.Publish(context.Background(), sharedws.PlayerChannelKey(playerID), msg).Err(); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, got, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("round %d: event published right after connect was lost: %v", i, err)
		}
		if string(got) != msg {
			t.Fatalf("round %d: got %s", i, got)
		}
		_ = conn.Close()
	}
}

// A request that is not a WebSocket handshake is refused before any Redis
// subscription is made, and leaves no reserved socket slot behind.
func TestPlayerHandler_FailedUpgradeCleansUp(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	playerID := uuid.New()
	handler := PlayerHandler(h, presence.New(rdb), allVisible{}, nil, &fakeGameClient{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ws/players/x", nil)
	handler(rec, req.WithContext(middleware.ContextWithPlayer(req.Context(), playerID, "p", "player")))
	if rec.Code == http.StatusSwitchingProtocols {
		t.Fatal("a plain GET was upgraded")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("plain GET: got %d, want 400", rec.Code)
	}
	if n := h.PlayerSocketCount(playerID); n != 0 {
		t.Fatalf("%d sockets left in the player index", n)
	}
	subs, err := rdb.PubSubNumSub(context.Background(), sharedws.PlayerChannelKey(playerID)).Result()
	if err != nil || subs[sharedws.PlayerChannelKey(playerID)] != 0 {
		t.Fatalf("a refused handshake left a Redis subscription: %v %v", subs, err)
	}
	for range hub.MaxConnsPerPlayer {
		if !h.AcquireConn(playerID) {
			t.Fatal("the failed upgrade kept its socket slot")
		}
	}
}
