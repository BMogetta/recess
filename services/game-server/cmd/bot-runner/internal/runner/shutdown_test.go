package runner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// Cancelling RunBackfill's context, without a signal, must stop its Asynq
// server and return, deregistering the bot (#560).
func TestRunBackfill_ReturnsWhenContextCancelled(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	f := newFakeAPI(t)
	r := newFakeRunner(t, f, f.start())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.RunBackfill(ctx, rdb, asynq.RedisClientOpt{Addr: mr.Addr()}) }()
	waitUntil(t, "bot registered", func() bool { return isAvailable(t, rdb, f.botID) })

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("RunBackfill returned %v, want context.Canceled", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("RunBackfill did not return after its context was cancelled")
	}
	if isAvailable(t, rdb, f.botID) {
		t.Error("bot still in bot:available after RunBackfill returned")
	}
}
