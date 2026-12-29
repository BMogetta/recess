package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/notification-service/internal/store"
	"github.com/recess/shared/events"
	"github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

// --- mocks -------------------------------------------------------------------

type mockStore struct {
	params store.CreateParams
	result store.Notification
	err    error
	calls  int
	// failFirst makes the first N calls return errFail without persisting,
	// to simulate a transient DB failure.
	failFirst int
	errFail   error
	seen      map[string]bool // key "playerID:sourceEventID"
}

func (m *mockStore) Create(_ context.Context, p store.CreateParams) (store.Notification, error) {
	m.calls++
	m.params = p
	if m.calls <= m.failFirst {
		return store.Notification{}, m.errFail
	}
	if m.err != nil {
		return store.Notification{}, m.err
	}
	if m.seen == nil {
		m.seen = make(map[string]bool)
	}
	if p.SourceEventID != nil {
		key := p.PlayerID.String() + ":" + p.SourceEventID.String()
		if m.seen[key] {
			return store.Notification{}, store.ErrDuplicateNotification
		}
		m.seen[key] = true
	}
	return m.result, nil
}

type mockPublisher struct {
	playerID uuid.UUID
	event    sharedws.Event
	called   bool
	calls    int
}

func (m *mockPublisher) PublishToPlayer(_ context.Context, playerID uuid.UUID, event sharedws.Event) {
	m.called = true
	m.calls++
	m.playerID = playerID
	m.event = event
}

func newTestConsumer(st *mockStore, pub *mockPublisher) *Consumer {
	return &Consumer{store: st, pub: pub, log: slog.Default()}
}

func newTestConsumerWithRedis(t *testing.T, st *mockStore, pub *mockPublisher) *Consumer {
	t.Helper()
	rdb, _ := testutil.NewTestRedis(t)
	return &Consumer{rdb: rdb, store: st, pub: pub, log: slog.Default()}
}

func newTask(taskType string, payload any) *asynq.Task {
	b, _ := json.Marshal(payload)
	return asynq.NewTask(taskType, b)
}

// --- friendship.requested (Asynq) --------------------------------------------

func TestHandleFriendshipRequested_CreatesNotification(t *testing.T) {
	st := &mockStore{result: store.Notification{ID: uuid.New()}}
	pub := &mockPublisher{}
	c := newTestConsumer(st, pub)

	addresseeID := uuid.New()
	evt := events.FriendshipRequested{
		RequesterID:       uuid.NewString(),
		RequesterUsername: "alice",
		AddresseeID:       addresseeID.String(),
	}
	if err := c.handleFriendshipRequested(context.Background(), newTask(taskFriendshipRequested, evt)); err != nil {
		t.Fatalf("handle: %v", err)
	}

	if st.params.PlayerID != addresseeID {
		t.Errorf("expected notification for addressee %s, got %s", addresseeID, st.params.PlayerID)
	}
	if st.params.Type != store.NotificationTypeFriendRequest {
		t.Errorf("expected type friend_request, got %s", st.params.Type)
	}
	if st.params.ActionExpiresAt == nil {
		t.Error("expected action_expires_at to be set")
	}
	if !pub.called {
		t.Error("expected PublishToPlayer to be called")
	}
	if pub.playerID != addresseeID {
		t.Errorf("expected publish to %s, got %s", addresseeID, pub.playerID)
	}
	if pub.event.Type != sharedws.EventNotificationReceived {
		t.Errorf("expected event type notification_received, got %s", pub.event.Type)
	}
}

func TestHandleFriendshipRequested_InvalidJSON(t *testing.T) {
	c := newTestConsumer(&mockStore{}, &mockPublisher{})
	if err := c.handleFriendshipRequested(context.Background(), asynq.NewTask(taskFriendshipRequested, []byte("bad"))); err == nil {
		t.Fatal("expected error")
	}
}

func TestHandleFriendshipRequested_InvalidAddresseeID(t *testing.T) {
	c := newTestConsumer(&mockStore{}, &mockPublisher{})
	evt := events.FriendshipRequested{AddresseeID: "bad"}
	if err := c.handleFriendshipRequested(context.Background(), newTask(taskFriendshipRequested, evt)); err == nil {
		t.Fatal("expected error for invalid addressee_id")
	}
}

// --- friendship.accepted (Asynq) ---------------------------------------------

func TestHandleFriendshipAccepted_CreatesNotification(t *testing.T) {
	st := &mockStore{result: store.Notification{ID: uuid.New()}}
	pub := &mockPublisher{}
	c := newTestConsumer(st, pub)

	requesterID := uuid.New()
	addresseeID := uuid.New()
	evt := events.FriendshipAccepted{
		RequesterID:       requesterID.String(),
		AddresseeID:       addresseeID.String(),
		AddresseeUsername: "bob",
	}
	if err := c.handleFriendshipAccepted(context.Background(), newTask(taskFriendshipAccepted, evt)); err != nil {
		t.Fatalf("handle: %v", err)
	}

	if st.params.PlayerID != requesterID {
		t.Errorf("expected notification for requester %s, got %s", requesterID, st.params.PlayerID)
	}
	if st.params.Type != store.NotificationTypeFriendRequestAccepted {
		t.Errorf("expected type friend_request_accepted, got %s", st.params.Type)
	}
	if !pub.called || pub.playerID != requesterID {
		t.Error("expected PublishToPlayer to requester")
	}
}

func TestHandleFriendshipAccepted_InvalidJSON(t *testing.T) {
	c := newTestConsumer(&mockStore{}, &mockPublisher{})
	if err := c.handleFriendshipAccepted(context.Background(), asynq.NewTask(taskFriendshipAccepted, []byte("bad"))); err == nil {
		t.Fatal("expected error")
	}
}

// --- player.banned (Streams; handler called directly with bytes) -------------

func TestHandlePlayerBanned_CreatesNotification(t *testing.T) {
	st := &mockStore{result: store.Notification{ID: uuid.New()}}
	pub := &mockPublisher{}
	c := newTestConsumer(st, pub)

	playerID := uuid.New()
	expiry := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	evt := events.PlayerBanned{
		PlayerID:  playerID.String(),
		Reason:    "cheating",
		ExpiresAt: &expiry,
	}
	payload, _ := json.Marshal(evt)

	if err := c.handlePlayerBanned(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}

	if st.params.PlayerID != playerID {
		t.Errorf("expected notification for %s, got %s", playerID, st.params.PlayerID)
	}
	if st.params.Type != store.NotificationTypeBanIssued {
		t.Errorf("expected type ban_issued, got %s", st.params.Type)
	}
	if !pub.called || pub.playerID != playerID {
		t.Error("expected PublishToPlayer to banned player")
	}
}

func TestHandlePlayerBanned_PermanentBan(t *testing.T) {
	st := &mockStore{result: store.Notification{ID: uuid.New()}}
	pub := &mockPublisher{}
	c := newTestConsumer(st, pub)

	playerID := uuid.New()
	evt := events.PlayerBanned{
		PlayerID:  playerID.String(),
		Reason:    "permanent",
		ExpiresAt: nil,
	}
	payload, _ := json.Marshal(evt)

	if err := c.handlePlayerBanned(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}

	if st.params.PlayerID != playerID {
		t.Errorf("expected notification for %s", playerID)
	}
	if !pub.called {
		t.Error("expected PublishToPlayer even for permanent bans")
	}
}

func TestHandlePlayerBanned_InvalidJSON(t *testing.T) {
	c := newTestConsumer(&mockStore{}, &mockPublisher{})
	if err := c.handlePlayerBanned(context.Background(), []byte("bad")); err == nil {
		t.Fatal("expected error")
	}
}

func TestHandlePlayerBanned_InvalidPlayerID(t *testing.T) {
	c := newTestConsumer(&mockStore{}, &mockPublisher{})
	evt := events.PlayerBanned{PlayerID: "bad"}
	payload, _ := json.Marshal(evt)
	if err := c.handlePlayerBanned(context.Background(), payload); err == nil {
		t.Fatal("expected error for invalid player_id")
	}
}

// --- dedupe ------------------------------------------------------------------

func TestHandle_DedupesByEventID(t *testing.T) {
	st := &mockStore{result: store.Notification{ID: uuid.New()}}
	pub := &mockPublisher{}
	c := newTestConsumerWithRedis(t, st, pub)

	addresseeID := uuid.New()
	eventID := uuid.NewString()
	evt := events.FriendshipRequested{
		Meta:              events.Meta{EventID: eventID},
		RequesterID:       uuid.NewString(),
		RequesterUsername: "alice",
		AddresseeID:       addresseeID.String(),
	}
	task := newTask(taskFriendshipRequested, evt)

	if err := c.handleFriendshipRequested(context.Background(), task); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if err := c.handleFriendshipRequested(context.Background(), task); err != nil {
		t.Fatalf("second handle: %v", err)
	}

	// The second delivery reaches the store, is rejected by the unique index,
	// and must be acked without a second WS push.
	if st.calls != 2 {
		t.Errorf("expected both deliveries to reach the store, got %d calls", st.calls)
	}
	if pub.calls != 1 {
		t.Errorf("expected exactly one WS publish, got %d", pub.calls)
	}
}

// A failed attempt must not be recorded as processed: the retry has to run
// the side effect again.
func TestHandle_RetryAfterStoreFailureCreatesNotification(t *testing.T) {
	st := &mockStore{
		result:    store.Notification{ID: uuid.New()},
		failFirst: 1,
		errFail:   errors.New("db down"),
	}
	pub := &mockPublisher{}
	c := newTestConsumerWithRedis(t, st, pub)

	evt := events.AchievementUnlocked{
		Meta:           events.Meta{EventID: uuid.NewString()},
		PlayerID:       uuid.NewString(),
		AchievementKey: "games_played",
		Tier:           1,
	}
	task := newTask(taskAchievementUnlocked, evt)

	if err := c.handleAchievementUnlocked(context.Background(), task); err == nil {
		t.Fatal("first attempt: expected error from failing store")
	}
	if pub.called {
		t.Fatal("first attempt: publisher must not fire when the store fails")
	}
	if err := c.handleAchievementUnlocked(context.Background(), task); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if st.calls != 2 {
		t.Errorf("expected the retry to reach the store, got %d calls", st.calls)
	}
	if !pub.called {
		t.Error("retry: expected notification to be published")
	}
}
