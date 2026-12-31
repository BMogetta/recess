package api

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/testutil"
)

func TestMain(m *testing.M) { testutil.Main(m) }

// The publisher's Asynq client is built from the go-redis client, the way
// main does. The ACL server has the default user disabled, so a client
// without the ACL user name would fail to enqueue.
func TestPublisher_RunsAsUserServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "user-service")
	rdb := acl.Client(t)
	ac := asynq.NewClient(asynqx.RedisOpt(rdb.Options()))
	t.Cleanup(func() { _ = ac.Close() })
	p := NewPublisher(rdb, ac)
	ctx := context.Background()

	player := uuid.New()
	p.PublishPlayerBanned(ctx, store.Ban{ID: uuid.New(), PlayerID: player, BannedBy: uuid.New()})
	p.PublishPlayerUnbanned(ctx, uuid.New(), player, uuid.New())
	p.PublishSessionsRevoked(ctx, player, []uuid.UUID{uuid.New()}, "role_change")
	p.PublishFriendshipRequested(ctx, uuid.NewString(), "alice", player.String())
	p.PublishFriendshipAccepted(ctx, store.Friendship{RequesterID: uuid.New(), AddresseeID: player}, "bob")
	if err := p.PublishBroadcast(ctx, "hello", "info", uuid.NewString()); err != nil {
		t.Fatalf("broadcast: %v", err)
	}

	if n, err := acl.Admin.XLen(ctx, streamPlayerBanned).Result(); err != nil || n != 1 {
		t.Fatalf("player.banned entries = %d, %v; want 1", n, err)
	}
	if n, err := acl.Admin.LLen(ctx, "asynq:{"+QueueNotification+"}:pending").Result(); err != nil || n != 2 {
		t.Fatalf("pending notification tasks = %d, %v; want 2", n, err)
	}
	acl.AssertNoDenials(t)
}
