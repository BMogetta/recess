package runner

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/shared/testutil"
)

func newTestReconciler(t *testing.T) (*availabilityReconciler, *bool, *int) {
	t.Helper()
	rdb, _ := testutil.NewTestRedis(t)
	busy, queued := false, 0
	return &availabilityReconciler{
		rdb:    rdb,
		botID:  uuid.NewString(),
		busy:   func() bool { return busy },
		queued: func(context.Context) (int, error) { return queued, nil },
		log:    slog.Default(),
	}, &busy, &queued
}

func (a *availabilityReconciler) available(t *testing.T) bool {
	t.Helper()
	ok, err := a.rdb.SIsMember(context.Background(), keyBotAvailable, a.botID).Result()
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// An idle bot with no activation queued that stays missing from
// bot:available past the grace period is put back.
func TestReconcile_ReaddsStrandedBot(t *testing.T) {
	a, _, _ := newTestReconciler(t)
	ctx := context.Background()
	t0 := time.Now()

	if a.check(ctx, t0) || a.available(t) {
		t.Fatal("re-added on the first sighting, before the grace period")
	}
	if a.check(ctx, t0.Add(reconcileGrace/2)) || a.available(t) {
		t.Fatal("re-added inside the grace period")
	}
	if !a.check(ctx, t0.Add(reconcileGrace)) || !a.available(t) {
		t.Fatal("stranded bot not re-added after the grace period")
	}
}

// A bot that is playing, or has an activation waiting (the detector's claim
// window), must not be advertised as available.
func TestReconcile_LeavesClaimedOrBusyBotAlone(t *testing.T) {
	ctx := context.Background()
	t0 := time.Now()

	a, busy, _ := newTestReconciler(t)
	*busy = true
	for i := 0; i < 3; i++ {
		a.check(ctx, t0.Add(time.Duration(i)*reconcileGrace))
	}
	if a.available(t) {
		t.Error("busy bot re-added")
	}

	a, _, queued := newTestReconciler(t)
	*queued = 1
	for i := 0; i < 3; i++ {
		a.check(ctx, t0.Add(time.Duration(i)*reconcileGrace))
	}
	if a.available(t) {
		t.Error("bot with a queued activation re-added")
	}

	// Busy periods reset the clock: absence only counts while idle.
	a, busy, _ = newTestReconciler(t)
	a.check(ctx, t0)
	*busy = true
	a.check(ctx, t0.Add(reconcileGrace/2))
	*busy = false
	if a.check(ctx, t0.Add(reconcileGrace)) || a.available(t) {
		t.Error("absence before a busy period counted toward the grace")
	}
}

func TestPendingActivations(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	rdb := testutil.NewTestRedisContainer(t)
	opts := asynq.RedisClientOpt{Addr: rdb.Options().Addr, DB: rdb.Options().DB}
	insp := asynq.NewInspector(opts)
	t.Cleanup(func() { _ = insp.Close() })
	botID := uuid.NewString()

	if n, err := pendingActivations(insp, activateQueue(botID)); err != nil || n != 0 {
		t.Fatalf("unknown queue: n=%d err=%v, want 0 and no error", n, err)
	}

	client := asynq.NewClient(opts)
	t.Cleanup(func() { _ = client.Close() })
	if _, err := client.Enqueue(asynq.NewTask(botActivateTaskType(botID), []byte(`{}`)),
		asynq.Queue(activateQueue(botID)), asynq.MaxRetry(0)); err != nil {
		t.Fatal(err)
	}
	if n, err := pendingActivations(insp, activateQueue(botID)); err != nil || n != 1 {
		t.Fatalf("after enqueue: n=%d err=%v, want 1", n, err)
	}
}
