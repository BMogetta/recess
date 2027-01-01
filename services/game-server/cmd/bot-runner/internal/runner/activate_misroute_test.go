package runner

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/testutil"
)

// An activation for another bot is acknowledged and ignored.
func TestHandleActivate_IgnoresTaskForAnotherBot(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	f := newFakeAPI(t)
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	payload, _ := json.Marshal(activateMessage{PlayerID: uuid.NewString()})
	task := asynq.NewTask(botActivateTaskType(f.botID), payload)
	if err := r.handleActivate(context.Background(), context.Background(), rdb, task); err != nil {
		t.Fatalf("handleActivate: %v", err)
	}
	if r.busy.Load() {
		t.Error("misrouted activation marked the bot busy")
	}
	select {
	case <-f.playerJoined:
		t.Error("bot joined a game for another bot's activation")
	default:
	}
}

// release clears the busy flag even when the re-add cannot reach Redis, so
// the reconciler can put the bot back later.
func TestRelease_ClearsBusyWhenRedisIsDown(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	f := newFakeAPI(t)
	srv := f.start()
	r := newFakeRunner(t, f, srv)
	r.busy.Store(true)
	mr.Close()

	r.release(context.Background(), rdb)

	if r.busy.Load() {
		t.Fatal("busy flag still set after release")
	}
}
