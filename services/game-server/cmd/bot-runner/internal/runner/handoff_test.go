package runner

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/testutil"
)

// activateTask builds an activation for the fake API's bot. The payload has
// no human or issue time, so the stale check passes without Redis state.
func activateTask(t *testing.T, f *fakeAPI) *asynq.Task {
	t.Helper()
	payload, err := json.Marshal(activateMessage{PlayerID: f.botID})
	if err != nil {
		t.Fatal(err)
	}
	return asynq.NewTask(botActivateTaskType(f.botID), payload)
}

func isAvailable(t *testing.T, rdb *redis.Client, botID string) bool {
	t.Helper()
	ok, err := rdb.SIsMember(context.Background(), keyBotAvailable, botID).Result()
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// The activation task covers only login, queue, accept and join: it returns
// once the bot is in its game, and the game goes on after the task context
// is gone. The bot returns to bot:available only when the game ends.
func TestHandleActivate_ReturnsOnceInTheGame(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	f := newFakeAPI(t)
	f.humanDelay = 300 * time.Millisecond // several human moves: the game outlives the task
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	taskCtx, cancelTask := context.WithTimeout(context.Background(), 10*time.Second)
	if err := r.handleActivate(taskCtx, context.Background(), rdb, activateTask(t, f)); err != nil {
		t.Fatalf("handleActivate: %v", err)
	}
	// Asynq cancels the task context once the handler returns.
	cancelTask()

	select {
	case <-f.gameOver:
		t.Fatal("handleActivate waited for the whole game")
	default:
	}
	if !r.busy.Load() {
		t.Error("bot not marked busy while its game runs")
	}
	if isAvailable(t, rdb, f.botID) {
		t.Error("bot back in bot:available while still playing")
	}

	select {
	case <-f.gameOver:
	case <-time.After(backfillGameLimit):
		t.Fatal("the handed-off game never reached game_over")
	}
	r.games.Wait()
	if r.busy.Load() {
		t.Error("bot still busy after its game")
	}
	if !isAvailable(t, rdb, f.botID) {
		t.Error("bot not returned to bot:available after its game")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.leaves != 0 {
		t.Errorf("bot left the queue %d times after its match started", f.leaves)
	}
}

// An activation whose task runs out of time before the match starts leaves
// the queue, so the bot is not left queued, and goes back to bot:available.
func TestHandleActivate_TaskTimeoutLeavesQueue(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	f := newFakeAPI(t)
	f.noMatch = true
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	// The task timeout fires well before the 45 s match wait.
	taskCtx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.handleActivate(taskCtx, context.Background(), rdb, activateTask(t, f)) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("handleActivate: %v", err)
		}
	case <-time.After(backfillGameLimit):
		t.Fatal("handleActivate ignored the task deadline")
	}

	f.mu.Lock()
	leaves := f.leaves
	f.mu.Unlock()
	if leaves != 1 {
		t.Errorf("LeaveQueue called %d times, want 1", leaves)
	}
	if !isAvailable(t, rdb, f.botID) {
		t.Error("bot not returned to bot:available")
	}
	if r.busy.Load() {
		t.Error("bot still busy after a failed activation")
	}
}

// A leftover activation that arrives while the bot plays is acknowledged
// without joining the queue, and does not put the bot back in the pool
// mid-game.
func TestHandleActivate_DropsActivationWhileBusy(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	f := newFakeAPI(t)
	srv := f.start()
	r := newFakeRunner(t, f, srv)
	r.busy.Store(true)

	if err := r.handleActivate(context.Background(), context.Background(), rdb, activateTask(t, f)); err != nil {
		t.Fatalf("handleActivate: %v", err)
	}
	select {
	case <-f.playerJoined:
		t.Error("bot opened a player socket for an activation while busy")
	default:
	}
	if isAvailable(t, rdb, f.botID) {
		t.Error("bot added to bot:available while busy")
	}
	if !r.busy.Load() {
		t.Error("dropped activation cleared the busy flag of the running game")
	}
}

// match-service releases a queued backfill bot whose human was matched with
// someone else by sending queue_left. The activation must end at once, not
// wait out the match wait, and return the bot to bot:available.
func TestHandleActivate_ReleasedBotEndsTheActivation(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	f := newFakeAPI(t)
	f.released = true
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	start := time.Now()
	if err := r.handleActivate(context.Background(), context.Background(), rdb, activateTask(t, f)); err != nil {
		t.Fatalf("handleActivate: %v", err)
	}
	if took := time.Since(start); took > backfillJoinTimeout/2 {
		t.Errorf("activation took %s after queue_left", took)
	}
	if !isAvailable(t, rdb, f.botID) {
		t.Error("bot not returned to bot:available")
	}
	if r.busy.Load() {
		t.Error("bot still busy")
	}
}
