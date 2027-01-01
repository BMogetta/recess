package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/recess/services/ws-gateway/internal/presence"
	"github.com/recess/shared/testutil"
)

// Two hubs on one Redis are two replicas. A socket leaving on replica A
// while replica B holds one of the same player in the room does not mark
// the player offline; the last one does.
func TestLeavePresence_SocketOnAnotherReplica(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ps := presence.New(rdb)
	replicaA, replicaB := New(rdb), New(rdb)
	ctx := context.Background()
	playerID, roomID := uuid.New(), uuid.New()
	a := NewClient(replicaA, roomID, playerID, nil, false, ps)
	b := NewClient(replicaB, roomID, playerID, nil, false, ps)
	if a.ConnID() == b.ConnID() {
		t.Fatal("two sockets share a connection id")
	}
	for _, c := range []*Client{a, b} {
		if err := ps.Set(ctx, playerID, roomID, c.ConnID()); err != nil {
			t.Fatalf("Set: %v", err)
		}
	}

	if a.LeavePresence(ctx, ps, roomID) {
		t.Fatal("offline while replica B holds a socket in the room")
	}
	if online, _ := ps.IsOnline(ctx, playerID); !online {
		t.Fatal("presence cleared while replica B holds a socket")
	}
	if !b.LeavePresence(ctx, ps, roomID) {
		t.Fatal("not offline after the last socket left")
	}
}

// A socket of this replica that joined the room but has not written
// presence yet still keeps the player in the room.
func TestLeavePresence_LocalSocketNotYetInSharedSet(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ps := presence.New(rdb)
	h := New(rdb)
	ctx := context.Background()
	playerID, roomID := uuid.New(), uuid.New()
	leaving := NewClient(h, roomID, playerID, nil, false, ps)
	joining := newTestClient(h, roomID, playerID, false)
	h.SubscribeRoom(roomID, joining)
	t.Cleanup(func() { h.UnsubscribeRoom(roomID, joining) })
	if err := ps.Set(ctx, playerID, roomID, leaving.ConnID()); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if leaving.LeavePresence(ctx, ps, roomID) {
		t.Fatal("offline while a local socket is in the room")
	}
}

// Without Redis, this replica's sockets decide, as before presence was
// shared.
func TestLeavePresence_RedisDownFallsBackToLocal(t *testing.T) {
	rdb, mr := testutil.NewTestRedis(t)
	ps := presence.New(rdb)
	h := New(nil)
	playerID, roomID := uuid.New(), uuid.New()
	c := NewClient(h, roomID, playerID, nil, false, ps)
	mr.Close()
	if !c.LeavePresence(context.Background(), ps, roomID) {
		t.Fatal("no local socket left: want offline")
	}
	other := newTestClient(h, roomID, playerID, false)
	h.SubscribeRoom(roomID, other)
	t.Cleanup(func() { h.UnsubscribeRoom(roomID, other) })
	if c.LeavePresence(context.Background(), ps, roomID) {
		t.Fatal("a local socket is still in the room: want online")
	}
}

// Closing a participant socket leaves the shared presence in ReadPump and
// records the outcome for the room leave event.
func TestReadPump_CloseLeavesPresence(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ps := presence.New(rdb)
	h := New(rdb)
	playerID, roomID := uuid.New(), uuid.New()
	c := NewClient(h, roomID, playerID, nil, false, ps)
	if err := ps.Set(context.Background(), playerID, roomID, c.ConnID()); err != nil {
		t.Fatalf("Set: %v", err)
	}

	done := make(chan struct{})
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		c.Attach(conn)
		h.SubscribeRoom(roomID, c)
		h.SubscribePlayer(playerID, c)
		go func() {
			c.ReadPump()
			close(done)
		}()
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ReadPump did not return after the close")
	}
	if !c.WentOffline() {
		t.Fatal("WentOffline = false after the player's only socket closed")
	}
	if online, _ := ps.IsOnline(context.Background(), playerID); online {
		t.Fatal("presence kept after the only socket closed")
	}
}
