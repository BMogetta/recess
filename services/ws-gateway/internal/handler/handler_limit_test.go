package handler

import (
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
)

// One account used to be able to open sockets without limit, each pinning
// two goroutines, a send buffer and a Redis subscription.
func TestPlayerHandler_CapsSocketsPerPlayer(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	playerID := uuid.New()
	handler := PlayerHandler(h, presence.New(rdb), allVisible{}, nil, &fakeGameClient{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r.WithContext(middleware.ContextWithPlayer(r.Context(), playerID, "p", "player")))
	}))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	conns := make([]*websocket.Conn, 0, hub.MaxConnsPerPlayer)
	t.Cleanup(func() {
		for _, c := range conns {
			_ = c.Close()
		}
	})
	for i := range hub.MaxConnsPerPlayer {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		conns = append(conns, c)
	}

	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("socket over the cap was accepted")
	}
	if resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("over the cap: resp %v, err %v", resp, err)
	}

	// Closing a socket frees its slot.
	_ = conns[0].Close()
	conns = conns[1:]
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err == nil {
			conns = append(conns, c)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("slot not released after close: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
