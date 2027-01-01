package queue

import (
	"context"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
)

// publishToPlayer is best effort: an event it cannot encode or send is
// dropped without a panic, and a later event still goes out.
func TestPublishToPlayer_DropsWhatItCannotSend(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := &Service{rdb: rdb}
	ctx := context.Background()
	player := uuid.New()

	sub := rdb.Subscribe(ctx, sharedws.PlayerChannelKey(player))
	t.Cleanup(func() { _ = sub.Close() })
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}

	svc.publishToPlayer(ctx, player, sharedws.Event{Type: "bad", Payload: make(chan int)})
	svc.publishToPlayer(ctx, player, sharedws.Event{Type: "match_found"})
	msg, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg.Payload, `"match_found"`) {
		t.Fatalf("first published event = %s, want match_found (the bad one dropped)", msg.Payload)
	}

	mr.Close()
	svc.publishToPlayer(ctx, player, sharedws.Event{Type: "match_found"})
}
