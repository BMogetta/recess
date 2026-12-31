package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/testutil"
)

type mockDequeuer struct {
	calls      int
	calledWith uuid.UUID
	expiresAt  *time.Time
	removed    bool
	err        error
}

func (m *mockDequeuer) RemoveBanned(_ context.Context, playerID uuid.UUID, expiresAt *time.Time) (bool, error) {
	m.calls++
	m.calledWith = playerID
	m.expiresAt = expiresAt
	return m.removed, m.err
}

func newTestConsumer(q *mockDequeuer) *Consumer {
	return &Consumer{queue: q, log: slog.Default()}
}

func newTestConsumerWithRedis(t *testing.T, q *mockDequeuer) *Consumer {
	t.Helper()
	rdb, _ := testutil.NewTestRedis(t)
	return &Consumer{rdb: rdb, queue: q, log: slog.Default()}
}

func playerBannedJSON(playerID string) []byte {
	evt := sharedevents.PlayerBanned{PlayerID: playerID, Reason: "cheating"}
	b, _ := json.Marshal(evt)
	return b
}

func TestHandlePlayerBanned_Dequeues(t *testing.T) {
	mock := &mockDequeuer{removed: true}
	c := newTestConsumer(mock)

	playerID := uuid.New()
	if err := c.handle(context.Background(), playerBannedJSON(playerID.String())); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if mock.calledWith != playerID {
		t.Errorf("expected RemoveBanned(%s), got RemoveBanned(%s)", playerID, mock.calledWith)
	}
}

func TestHandlePlayerBanned_NotInQueue(t *testing.T) {
	mock := &mockDequeuer{removed: false}
	c := newTestConsumer(mock)

	if err := c.handle(context.Background(), playerBannedJSON(uuid.NewString())); err != nil {
		t.Fatalf("handle: %v", err)
	}
}

func TestHandlePlayerBanned_InvalidJSON(t *testing.T) {
	c := newTestConsumer(&mockDequeuer{})
	if err := c.handle(context.Background(), []byte("not json")); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestHandlePlayerBanned_InvalidPlayerID(t *testing.T) {
	c := newTestConsumer(&mockDequeuer{})
	if err := c.handle(context.Background(), playerBannedJSON("bad-uuid")); err == nil {
		t.Fatal("expected error for invalid player_id")
	}
}

func TestHandlePlayerBanned_DequeueError(t *testing.T) {
	mock := &mockDequeuer{err: errors.New("redis down")}
	c := newTestConsumer(mock)

	playerID := uuid.New()
	if err := c.handle(context.Background(), playerBannedJSON(playerID.String())); err == nil {
		t.Fatal("expected error when Dequeue fails")
	}
	if mock.calledWith != playerID {
		t.Errorf("expected RemoveBanned(%s), got RemoveBanned(%s)", playerID, mock.calledWith)
	}
}

func TestHandlePlayerBanned_EmptyPlayerID(t *testing.T) {
	c := newTestConsumer(&mockDequeuer{})
	if err := c.handle(context.Background(), []byte(`{"player_id":"","reason":"test"}`)); err == nil {
		t.Fatal("expected error for empty player_id")
	}
}

func TestHandlePlayerBanned_WithEventID(t *testing.T) {
	mock := &mockDequeuer{removed: true}
	c := newTestConsumer(mock)

	playerID := uuid.New()
	payload := []byte(`{"event_id":"` + uuid.NewString() + `","player_id":"` + playerID.String() + `","reason":"cheating"}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if mock.calledWith != playerID {
		t.Errorf("expected RemoveBanned(%s), got RemoveBanned(%s)", playerID, mock.calledWith)
	}
}

func TestHandlePlayerBanned_DedupeByEventID(t *testing.T) {
	mock := &mockDequeuer{removed: true}
	c := newTestConsumerWithRedis(t, mock)

	playerID := uuid.New()
	eventID := uuid.NewString()
	payload := []byte(`{"event_id":"` + eventID + `","player_id":"` + playerID.String() + `","reason":"cheating"}`)

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("second handle: %v", err)
	}

	if mock.calls != 1 {
		t.Errorf("expected RemoveBanned to run once, got %d calls", mock.calls)
	}
}

func TestHandlePlayerBanned_RetriesAfterFailedDequeue(t *testing.T) {
	mock := &mockDequeuer{err: errors.New("redis down")}
	c := newTestConsumerWithRedis(t, mock)

	playerID := uuid.New()
	payload := []byte(`{"event_id":"` + uuid.NewString() + `","player_id":"` + playerID.String() + `","reason":"cheating"}`)

	if err := c.handle(context.Background(), payload); err == nil {
		t.Fatal("expected first attempt to fail")
	}

	// The Streams retry of the same event must run the dequeue again, not be
	// skipped as a duplicate.
	mock.err = nil
	mock.removed = true
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if mock.calls != 2 {
		t.Errorf("expected RemoveBanned to run on the retry (2 calls), got %d", mock.calls)
	}
}

func TestHandlePlayerBanned_PassesExpiry(t *testing.T) {
	mock := &mockDequeuer{}
	c := newTestConsumer(mock)

	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	payload := []byte(`{"player_id":"` + uuid.NewString() + `","expires_at":"` + exp.Format(time.RFC3339) + `"}`)
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if mock.expiresAt == nil || !mock.expiresAt.Equal(exp) {
		t.Errorf("expiresAt = %v, want %v", mock.expiresAt, exp)
	}

	if err := c.handle(context.Background(), playerBannedJSON(uuid.NewString())); err != nil {
		t.Fatalf("handle permanent: %v", err)
	}
	if mock.expiresAt != nil {
		t.Errorf("permanent ban passed expiresAt %v", mock.expiresAt)
	}
}

func TestNew(t *testing.T) {
	c := New(nil, &mockDequeuer{}, slog.Default(), "test")
	if c == nil {
		t.Fatal("New returned nil")
	}
	if c.queue == nil {
		t.Error("queue should not be nil")
	}
}

type recordingClearer struct {
	sessionID string
	players   []uuid.UUID
	noShows   []uuid.UUID
	resets    []uuid.UUID
	// steps records the order of calls: "noshow", "reset", "clear".
	steps []string
}

func (r *recordingClearer) ClearSession(_ context.Context, sessionID string, players []uuid.UUID) error {
	r.sessionID, r.players = sessionID, players
	r.steps = append(r.steps, "clear")
	return nil
}

func (r *recordingClearer) RecordNoShow(_ context.Context, _ string, player uuid.UUID) (time.Duration, error) {
	r.noShows = append(r.noShows, player)
	r.steps = append(r.steps, "noshow")
	return time.Minute, nil
}

func (r *recordingClearer) ResetNoShows(_ context.Context, players []uuid.UUID) error {
	r.resets = append(r.resets, players...)
	r.steps = append(r.steps, "reset")
	return nil
}

func TestSessionFinished_ClearsSessionGuard(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	session, p1, p2 := uuid.NewString(), uuid.New(), uuid.New()
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		SessionID: session,
		Mode:      "ranked",
		Players:   []sharedevents.SessionPlayer{{PlayerID: p1.String()}, {PlayerID: p2.String()}},
	})

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if clr.sessionID != session || len(clr.players) != 2 || clr.players[0] != p1 || clr.players[1] != p2 {
		t.Errorf("ClearSession(%s, %v), want (%s, [%s %s])", clr.sessionID, clr.players, session, p1, p2)
	}
}
