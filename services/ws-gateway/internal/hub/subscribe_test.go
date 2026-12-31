package hub

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	sharedws "github.com/recess/shared/ws"
)

// The listener used to subscribe in the background, so an event published
// right after Subscribe* returned could reach Redis before the SUBSCRIBE
// and be dropped. Subscribe* now returns only once Redis confirmed it.
// Each round uses a new channel so every round races a fresh SUBSCRIBE.
func TestSubscribePlayer_EventPublishedRightAfterIsDelivered(t *testing.T) {
	h := newRedisHub(t)
	for i := range 50 {
		playerID := uuid.New()
		c := newTestClient(h, uuid.Nil, playerID, false)
		h.SubscribePlayer(playerID, c)
		if err := h.rdb.Publish(context.Background(), sharedws.PlayerChannelKey(playerID), `{"type":"match_found"}`).Err(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-c.send:
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: event published right after SubscribePlayer was lost", i)
		}
		stopListener(h, h.playerCancels, playerID)
	}
}

func TestSubscribeRoom_EventPublishedRightAfterIsDelivered(t *testing.T) {
	h := newRedisHub(t)
	for i := range 50 {
		roomID := uuid.New()
		c := newTestClient(h, roomID, uuid.New(), false)
		h.SubscribeRoom(roomID, c)
		h.Publish(context.Background(), roomID, Event{Type: sharedws.EventMoveApplied})
		select {
		case <-c.send:
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: event published right after SubscribeRoom was lost", i)
		}
		stopListener(h, h.roomCancels, roomID)
	}
}

// A second socket of the same player joins a listener that is already
// running and must not wait again.
func TestSubscribePlayer_SecondSocketDoesNotWait(t *testing.T) {
	h := newRedisHub(t)
	playerID := uuid.New()
	h.SubscribePlayer(playerID, newTestClient(h, uuid.Nil, playerID, false))
	t.Cleanup(func() { stopListener(h, h.playerCancels, playerID) })

	start := time.Now()
	h.SubscribePlayer(playerID, newTestClient(h, uuid.Nil, playerID, false))
	if d := time.Since(start); d > time.Second {
		t.Fatalf("second subscribe waited %v", d)
	}
}
