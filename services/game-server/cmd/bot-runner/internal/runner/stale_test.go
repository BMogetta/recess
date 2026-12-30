package runner

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	botpkg "github.com/recess/game-server/internal/bot"
	"github.com/recess/shared/testutil"
)

func TestStaleReason(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ctx := context.Background()
	now := time.Now()
	queued, gone := uuid.NewString(), uuid.NewString()
	if err := rdb.ZAdd(ctx, keyRankedQueue, redisZ(queued)).Err(); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		msg  activateMessage
		want string
	}{
		{"fresh, human still queued", activateMessage{HumanID: queued, IssuedAt: now.Add(-5 * time.Second)}, ""},
		{"left pending past the max age", activateMessage{HumanID: queued, IssuedAt: now.Add(-2 * activationMaxAge)}, "expired"},
		{"human left the queue", activateMessage{HumanID: gone, IssuedAt: now}, "human no longer queued"},
		{"legacy payload without the fields", activateMessage{}, ""},
	}
	for _, tc := range cases {
		if got := staleReason(ctx, rdb, tc.msg, now); got != tc.want {
			t.Errorf("%s: staleReason = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A stale activation is acknowledged without joining the queue, and the bot
// goes back to bot:available so the detector can use it again.
func TestHandleActivate_DropsStaleActivation(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ctx := context.Background()
	botID := uuid.New()
	r := &Runner{log: slog.Default(), bot: &botpkg.BotPlayer{ID: botID}} // nil client: joining would panic

	payload, _ := json.Marshal(activateMessage{
		PlayerID: botID.String(),
		HumanID:  uuid.NewString(),
		IssuedAt: time.Now().Add(-10 * time.Minute),
	})
	if err := r.handleActivate(ctx, ctx, rdb, asynq.NewTask(botActivateTaskType(botID.String()), payload)); err != nil {
		t.Fatalf("handleActivate: %v", err)
	}
	if ok, _ := rdb.SIsMember(ctx, keyBotAvailable, botID.String()).Result(); !ok {
		t.Error("bot not returned to bot:available after a dropped activation")
	}
}

func redisZ(member string) redis.Z { return redis.Z{Score: 1000, Member: member} }
