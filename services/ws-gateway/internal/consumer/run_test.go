package consumer

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// chanDisconnector reports each disconnect on a channel.
type chanDisconnector struct{ players chan uuid.UUID }

func (c chanDisconnector) DisconnectPlayer(id uuid.UUID)            { c.players <- id }
func (c chanDisconnector) DisconnectSession(id uuid.UUID, _ string) { c.players <- id }

// Run keeps consuming after a message it cannot handle and stops cleanly
// when its context is cancelled.
func TestRun_SkipsBadMessagesAndStopsOnCancel(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	hub := chanDisconnector{players: make(chan uuid.UUID, 1)}
	c := New(rdb, hub, &mockBroadcaster{}, slog.Default())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for {
		n, _ := rdb.PubSubNumSub(ctx, channelSessionRevoked).Result()
		if n[channelSessionRevoked] > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("consumer never subscribed")
		}
		time.Sleep(10 * time.Millisecond)
	}

	player := uuid.New()
	rdb.Publish(ctx, channelSessionRevoked, "not json")
	rdb.Publish(ctx, channelSessionRevoked, revokedMessage(t, player, "", "ban").Payload)

	select {
	case got := <-hub.players:
		if got != player {
			t.Fatalf("disconnected %s, want %s", got, player)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("valid event after a bad one was not handled")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v after cancel, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}
