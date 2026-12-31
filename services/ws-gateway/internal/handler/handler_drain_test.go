package handler

import (
	"context"
	"errors"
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

// A rollout used to drop every socket of a replica at once. Drain closes
// them with CloseServiceRestart, refuses new sockets meanwhile, and returns
// as soon as the replica is empty.
func TestDrain_ClosesSocketsWithServiceRestartAndRefusesNewOnes(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	h := hub.New(rdb)
	ps := presence.New(rdb)
	handler := PlayerHandler(h, ps, allVisible{}, nil, &fakeGameClient{})
	players := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	next := make(chan uuid.UUID, len(players)+1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r.WithContext(middleware.ContextWithPlayer(r.Context(), <-next, "p", "player")))
	}))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	conns := make([]*websocket.Conn, 0, len(players))
	for _, id := range players {
		next <- id
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		t.Cleanup(func() { _ = c.Close() })
		conns = append(conns, c)
	}
	waitFor(t, func() bool { return h.ConnCount() == len(players) })

	codes := make(chan int, len(conns))
	for _, c := range conns {
		go func() {
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			for {
				if _, _, err := c.ReadMessage(); err != nil {
					var ce *websocket.CloseError
					if errors.As(err, &ce) {
						codes <- ce.Code
					} else {
						codes <- 0
					}
					return
				}
			}
		}()
	}

	const window = 300 * time.Millisecond
	done := make(chan struct{})
	start := time.Now()
	go func() {
		h.Drain(context.Background(), window)
		close(done)
	}()

	waitFor(t, h.Draining)
	next <- uuid.New()
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("a draining replica accepted a socket")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("handshake while draining: resp %v, err %v", resp, err)
	}

	for range conns {
		if code := <-codes; code != sharedws.CloseServiceRestart {
			t.Fatalf("socket closed with %d, want %d", code, sharedws.CloseServiceRestart)
		}
	}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("drain did not return once the replica was empty")
	}
	if elapsed := time.Since(start); elapsed > window+2*time.Second {
		t.Fatalf("drain took %v, want it to end once empty", elapsed)
	}
	if n := h.ConnCount(); n != 0 {
		t.Fatalf("%d sockets left after drain", n)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
