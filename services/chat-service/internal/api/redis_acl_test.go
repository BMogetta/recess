package api

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/testutil"
)

func TestMain(m *testing.M) { testutil.Main(m) }

// Chat events go to rooms and players, and audit:record tasks to
// user-service's queue through an Asynq client built from the go-redis
// client, the way main builds it. The ACL server has the default user
// disabled, so a client without the ACL user name would fail to enqueue.
func TestPublisher_RunsAsChatServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "chat-service")
	rdb := acl.Client(t)
	ctx := context.Background()

	p := NewPublisher(rdb)
	p.PublishRoomEvent(ctx, uuid.New(), eventChatMessage, map[string]string{"body": "hi"})
	p.PublishPlayerEvent(ctx, uuid.New(), eventDMReceived, map[string]string{"body": "hi"})

	ac := asynq.NewClient(asynqx.RedisOpt(rdb.Options()))
	t.Cleanup(func() { _ = ac.Close() })
	if _, err := ac.Enqueue(asynq.NewTask("audit:record", []byte(`{}`)), asynq.Queue("user")); err != nil {
		t.Fatalf("enqueue audit:record: %v", err)
	}

	acl.AssertNoDenials(t)
}
