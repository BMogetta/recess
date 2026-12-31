package consumer

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/notification-service/internal/store"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/events"
	deadletterv1 "github.com/recess/shared/proto/deadletter/v1"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

func TestMain(m *testing.M) { testutil.Main(m) }

// syncStore records created notifications; the stream worker and the Asynq
// server call it from their own goroutines.
type syncStore struct {
	mu    sync.Mutex
	types []store.NotificationType
}

func (s *syncStore) Create(_ context.Context, p store.CreateParams) (store.Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.types = append(s.types, p.Type)
	return store.Notification{ID: uuid.New()}, nil
}

func (s *syncStore) snapshot() []store.NotificationType {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]store.NotificationType(nil), s.types...)
}

func (s *syncStore) has(typ store.NotificationType) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.types {
		if t == typ {
			return true
		}
	}
	return false
}

type nopPublisher struct{}

func (nopPublisher) PublishToPlayer(context.Context, uuid.UUID, sharedws.Event) {}

// The consumer builds its Asynq connections from the go-redis client, the
// way main does. The ACL server has the default user disabled, so an Asynq
// connection without the ACL user name would fail here.
func TestConsumer_RunsAsNotificationServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "notification-service")
	user := acl.AddUser(t, "user-service")
	st := &syncStore{}
	c := New(acl.Client(t), st, nopPublisher{}, slog.New(slog.DiscardHandler), "c1")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	select {
	case <-c.banWorker.Started():
	case <-done:
		t.Fatal("consumer stopped before starting (group create refused?)")
	}

	// user-service enqueues friendship notifications and publishes bans.
	uc := asynq.NewClient(asynqx.RedisOpt(user.Options()))
	t.Cleanup(func() { _ = uc.Close() })
	payload, _ := json.Marshal(events.FriendshipRequested{
		RequesterID: uuid.NewString(), RequesterUsername: "alice", AddresseeID: uuid.NewString(),
	})
	if _, err := uc.Enqueue(asynq.NewTask(taskFriendshipRequested, payload), asynq.Queue(queueNotification)); err != nil {
		t.Fatalf("enqueue as user-service: %v", err)
	}
	ban := events.PlayerBanned{
		Meta:     events.Meta{EventID: uuid.NewString(), OccurredAt: time.Now(), Version: 1},
		PlayerID: uuid.NewString(),
	}
	if _, err := streams.NewProducer(user.Client(t)).Publish(ctx, streamPlayerBanned, ban); err != nil {
		t.Fatalf("publish player.banned as user-service: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for !st.has(store.NotificationTypeFriendRequest) || !st.has(store.NotificationTypeBanIssued) {
		if time.Now().After(deadline) {
			t.Fatalf("notifications created: %v", st.snapshot())
		}
		time.Sleep(50 * time.Millisecond)
	}

	dl, closeDL := c.DeadLetters()
	t.Cleanup(func() { _ = closeDL() })
	if _, err := dl.ListDeadLetters(ctx, &deadletterv1.ListDeadLettersRequest{}); err != nil {
		t.Fatalf("list dead letters: %v", err)
	}

	// Not waiting for Run: asynq.Server.Run keeps waiting for a signal after
	// the shutdown that cancel triggers. The leaked goroutine has a stopped
	// server, so it issues no more commands; keep this the only
	// notification-service ACL test in the package all the same.
	cancel()
	// Wait for the server's shutdown commands (heartbeat and worker key
	// cleanup), so their grants are checked too.
	deadline = time.Now().Add(15 * time.Second)
	for {
		n, err := acl.Admin.ZCard(context.Background(), "asynq:servers").Result()
		if err == nil && n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("asynq server still registered after shutdown: %d, %v", n, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	acl.AssertNoDenials(t)
	user.AssertNoDenials(t)
}
