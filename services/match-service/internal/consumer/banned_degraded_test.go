package consumer

import (
	"context"
	"log/slog"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// With the dedupe store down the ban is still applied: dequeuing a banned
// player matters more than skipping a rare duplicate.
func TestHandlePlayerBanned_DedupeDownStillDequeues(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	mr.Close()
	mock := &mockDequeuer{removed: true}
	c := &Consumer{rdb: rdb, queue: mock, log: slog.Default()}

	playerID := uuid.New()
	payload := []byte(`{"event_id":"` + uuid.NewString() + `","player_id":"` + playerID.String() + `"}`)
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if mock.calls != 1 || mock.calledWith != playerID {
		t.Fatalf("RemoveBanned calls = %d with %s, want 1 with %s", mock.calls, mock.calledWith, playerID)
	}
}

// An unreadable expiry is treated as a permanent ban.
func TestHandlePlayerBanned_InvalidExpiryIsPermanent(t *testing.T) {
	mock := &mockDequeuer{}
	c := newTestConsumer(mock)
	payload := []byte(`{"player_id":"` + uuid.NewString() + `","expires_at":"next tuesday"}`)
	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if mock.calls != 1 || mock.expiresAt != nil {
		t.Fatalf("RemoveBanned calls = %d, expiresAt = %v; want 1 call, permanent", mock.calls, mock.expiresAt)
	}
}
