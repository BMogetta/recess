package consumer

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/auth-service/internal/revocation"
	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

func TestMain(m *testing.M) { testutil.Main(m) }

type countingRevoker struct{ calls atomic.Int64 }

func (r *countingRevoker) RevokeAllFamilies(context.Context, uuid.UUID, string) ([]uuid.UUID, error) {
	r.calls.Add(1)
	return []uuid.UUID{uuid.New()}, nil
}

// The player.banned consumer and the session announcer (denylist write and
// player.session.revoked) run as auth-service, fed by user-service.
func TestConsumer_RunsAsAuthServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "auth-service")
	user := acl.AddUser(t, "user-service")
	rdb := acl.Client(t)
	announcer := revocation.New(rdb)
	rev := &countingRevoker{}
	c := New(rdb, slog.New(slog.DiscardHandler), rev, announcer, "c1")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	select {
	case <-c.Worker().Started():
	case <-done:
		t.Fatal("consumer stopped before starting (group create refused?)")
	}

	evt := sharedevents.PlayerBanned{
		Meta:     sharedevents.Meta{EventID: uuid.NewString(), OccurredAt: time.Now(), Version: 1},
		PlayerID: uuid.NewString(),
	}
	if _, err := streams.NewProducer(user.Client(t)).Publish(ctx, streamPlayerBanned, evt); err != nil {
		t.Fatalf("publish player.banned as user-service: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for rev.calls.Load() < 1 || !groupDrained(ctx, acl) {
		if time.Now().After(deadline) {
			t.Fatalf("ban not handled: revoked %d times", rev.calls.Load())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := announcer.SessionsRevoked(ctx, uuid.New(), []uuid.UUID{uuid.New()}, "logout"); err != nil {
		t.Fatalf("SessionsRevoked: %v", err)
	}
	if _, err := c.Worker().DeadLetters(ctx, 10); err != nil {
		t.Fatalf("dead letters: %v", err)
	}

	cancel()
	<-done
	acl.AssertNoDenials(t)
	user.AssertNoDenials(t)
}

func groupDrained(ctx context.Context, acl *testutil.ACLRedis) bool {
	groups, err := acl.Admin.XInfoGroups(ctx, streamPlayerBanned).Result()
	if err != nil {
		return false
	}
	for _, g := range groups {
		if g.Name == consumerGroup {
			return g.EntriesRead >= 1 && g.Pending == 0
		}
	}
	return false
}
