package consumer

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

// One container serves the package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }

type countingQueue struct{ banned, cleared atomic.Int64 }

func (q *countingQueue) RemoveBanned(context.Context, uuid.UUID, *time.Time) (bool, error) {
	q.banned.Add(1)
	return true, nil
}

func (q *countingQueue) ClearSession(context.Context, string, []uuid.UUID) error {
	q.cleared.Add(1)
	return nil
}

func (q *countingQueue) RecordNoShow(context.Context, string, uuid.UUID) (time.Duration, error) {
	return 0, nil
}

func (q *countingQueue) ResetNoShows(context.Context, []uuid.UUID) error { return nil }

// Both match-service consumers, run as the match-service ACL user documented
// in shared/redis-keymap.md, fed by the user-service and game-server users.
// A redelivered player.banned (same event_id) goes through the dedupe keys.
func TestConsumers_RunAsMatchServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "match-service")
	user := acl.AddUser(t, "user-service")
	game := acl.AddUser(t, "game-server")
	rdb := acl.Client(t)
	log := slog.New(slog.DiscardHandler)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q := &countingQueue{}
	banned := New(rdb, q, log, "c1")
	finished := NewSessionFinished(rdb, q, log, "c1")
	bannedDone, finishedDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(bannedDone); _ = banned.Run(ctx) }()
	go func() { defer close(finishedDone); _ = finished.Run(ctx) }()
	for _, w := range []struct {
		started <-chan struct{}
		done    <-chan struct{}
	}{{banned.worker.Started(), bannedDone}, {finished.worker.Started(), finishedDone}} {
		select {
		case <-w.started:
		case <-w.done:
			t.Fatal("consumer stopped before starting (group create refused?)")
		}
	}

	evt := sharedevents.PlayerBanned{
		Meta:     sharedevents.Meta{EventID: uuid.NewString(), OccurredAt: time.Now(), Version: 1},
		PlayerID: uuid.NewString(),
	}
	userProd := streams.NewProducer(user.Client(t))
	for i := 0; i < 2; i++ {
		if _, err := userProd.Publish(ctx, streamPlayerBanned, evt); err != nil {
			t.Fatalf("publish player.banned: %v", err)
		}
	}
	session := sharedevents.GameSessionFinished{
		Meta:      sharedevents.Meta{EventID: uuid.NewString(), OccurredAt: time.Now(), Version: 1},
		SessionID: uuid.NewString(),
		Players:   []sharedevents.SessionPlayer{{PlayerID: uuid.NewString()}},
	}
	if _, err := streams.NewProducer(game.Client(t)).Publish(ctx, streamGameSessionFinished, session); err != nil {
		t.Fatalf("publish game.session.finished: %v", err)
	}

	// Done once both player.banned entries were read and acked (the
	// duplicate included) and the session event was handled.
	deadline := time.Now().Add(10 * time.Second)
	for q.cleared.Load() < 1 || !dedupeMarked(ctx, acl, evt.EventID) || !groupDrained(ctx, acl, streamPlayerBanned, 2) {
		if time.Now().After(deadline) {
			t.Fatalf("consumers did not finish: banned=%d cleared=%d", q.banned.Load(), q.cleared.Load())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := q.banned.Load(); n != 1 {
		t.Errorf("RemoveBanned ran %d times, want 1 (duplicate not skipped)", n)
	}

	acl.AssertNoDenials(t)
	user.AssertNoDenials(t)
	game.AssertNoDenials(t)
}

func dedupeMarked(ctx context.Context, acl *testutil.ACLRedis, eventID string) bool {
	n, err := acl.Admin.Exists(ctx, dedupeKeyPrefix+eventID).Result()
	return err == nil && n == 1
}

// groupDrained reports whether match-service's group on stream has read at
// least n entries and has none pending.
func groupDrained(ctx context.Context, acl *testutil.ACLRedis, stream string, n int64) bool {
	groups, err := acl.Admin.XInfoGroups(ctx, stream).Result()
	if err != nil {
		return false
	}
	for _, g := range groups {
		if g.Name == consumerGroup {
			return g.EntriesRead >= n && g.Pending == 0
		}
	}
	return false
}
