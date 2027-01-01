package hub

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedws "github.com/recess/shared/ws"
)

// A failed SUBSCRIBE confirmation still releases the waiter, so a join
// never hangs on Redis.
func TestSubscribeConfirmed_ReleasesWaiterOnError(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	mr.Close()

	ready := make(chan struct{})
	sub := rdb.Subscribe(context.Background(), "ws:room:x")
	t.Cleanup(func() { _ = sub.Close() })
	go subscribeConfirmed(context.Background(), sub, ready, "room", uuid.New())

	select {
	case <-ready:
	case <-time.After(subscribeTimeout + 2*time.Second):
		t.Fatal("waiter not released after a failed confirmation")
	}
}

// A message that is not a room envelope is skipped; the listener keeps
// its subscription until the room empties.
func TestListenRoom_SkipsMalformedMessages(t *testing.T) {
	h := newRedisHub(t)
	roomID := uuid.New()
	channel := sharedws.RoomChannelKey(roomID)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready := make(chan struct{})
	go func() {
		h.listenRoom(ctx, roomID, ready)
		close(done)
	}()
	<-ready

	h.rdb.Publish(context.Background(), channel, "not an envelope")
	time.Sleep(50 * time.Millisecond)
	n, err := h.rdb.PubSubNumSub(context.Background(), channel).Result()
	if err != nil || n[channel] != 1 {
		t.Fatalf("subscribers after a malformed message = %v (%v), want 1", n[channel], err)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("listener did not stop after cancel")
	}
}
