package runner

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/testutil"
)

// A full backfill cycle, run as the bot-runner ACL user documented in
// shared/redis-keymap.md: registration in the bot sets, the activation
// enqueued by the match-service user, the stale check against queue:ranked,
// the game, the return to bot:available, the reconciler and its queue
// inspection, and deregistration. The server must refuse nothing.
func TestRunBackfill_RunsAsBotRunnerACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "bot-runner")
	match := acl.AddUser(t, "match-service")
	rdb := acl.Client(t)
	admin := acl.Admin

	f := newFakeAPI(t)
	r := newFakeRunner(t, f, f.start())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Cancelling ctx stops RunBackfill (see shutdown_test.go); this test does
	// not wait for it and runs the deregistration itself below.
	go func() { _ = r.RunBackfill(ctx, rdb, aclAsynqOpt(acl)) }()
	waitUntil(t, "bot registered", func() bool { return isAvailable(t, admin, f.botID) })

	human := uuid.NewString()
	if err := admin.ZAdd(ctx, keyRankedQueue, redis.Z{Score: 1500, Member: human}).Err(); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(activateMessage{PlayerID: f.botID, HumanID: human, IssuedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	mc := asynq.NewClient(aclAsynqOpt(match))
	defer func() { _ = mc.Close() }()
	if _, err := mc.Enqueue(asynq.NewTask(botActivateTaskType(f.botID), payload),
		asynq.Queue(activateQueue(f.botID)), asynq.MaxRetry(0),
		asynq.Timeout(2*time.Minute), asynq.Retention(2*time.Minute)); err != nil {
		t.Fatalf("enqueue activation as match-service: %v", err)
	}

	select {
	case <-f.gameOver:
	case <-time.After(backfillGameLimit):
		t.Fatal("activation never reached game_over")
	}
	waitUntil(t, "bot back in bot:available", func() bool { return isAvailable(t, admin, f.botID) && !r.busy.Load() })

	insp := asynq.NewInspector(aclAsynqOpt(acl))
	defer func() { _ = insp.Close() }()
	if _, err := pendingActivations(insp, activateQueue(f.botID)); err != nil {
		t.Fatalf("pendingActivations: %v", err)
	}
	if err := admin.SRem(ctx, keyBotAvailable, f.botID).Err(); err != nil {
		t.Fatal(err)
	}
	rec := &availabilityReconciler{
		rdb:    rdb,
		botID:  f.botID,
		busy:   r.busy.Load,
		queued: func(context.Context) (int, error) { return pendingActivations(insp, activateQueue(f.botID)) },
		log:    r.log,
	}
	now := time.Now()
	rec.check(ctx, now)
	if !rec.check(ctx, now.Add(reconcileGrace)) {
		t.Fatal("reconciler did not re-add the idle bot")
	}

	// Deregistration as RunBackfill does it on exit.
	for _, k := range []string{keyBotKnown, keyBotAvailable} {
		if err := rdb.SRem(ctx, k, f.botID).Err(); err != nil {
			t.Fatalf("srem %s: %v", k, err)
		}
	}

	acl.AssertNoDenials(t)
	match.AssertNoDenials(t)
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(backfillGameLimit)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// aclAsynqOpt returns Asynq connection options authenticated as the ACL user.
func aclAsynqOpt(a *testutil.ACLRedis) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{Addr: a.Addr, Username: a.User, Password: a.Password}
}
