package runner

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// A failed lookup never re-adds the bot: the next pass decides.
func TestReconcile_LookupFailuresDoNothing(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	ctx := context.Background()
	t0 := time.Now()

	queueDown := &availabilityReconciler{
		rdb:    rdb,
		botID:  uuid.NewString(),
		busy:   func() bool { return false },
		queued: func(context.Context) (int, error) { return 0, errors.New("asynq down") },
		log:    slog.Default(),
	}
	if queueDown.check(ctx, t0) || queueDown.check(ctx, t0.Add(2*reconcileGrace)) {
		t.Fatal("re-added although the activation queue could not be read")
	}

	redisDown := &availabilityReconciler{
		rdb:    rdb,
		botID:  uuid.NewString(),
		busy:   func() bool { return false },
		queued: func(context.Context) (int, error) { return 0, nil },
		log:    slog.Default(),
	}
	mr.Close()
	if redisDown.check(ctx, t0) || redisDown.check(ctx, t0.Add(2*reconcileGrace)) {
		t.Fatal("re-added although bot:available could not be read")
	}
	if !redisDown.absentSince.IsZero() {
		t.Fatal("a failed lookup started the grace period")
	}
}
