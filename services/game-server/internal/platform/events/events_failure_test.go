package events

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// A failed insert keeps the stream, so the replay is not lost.
func TestPersist_BulkInsertFailureKeepsStream(t *testing.T) {
	s, rdb, _, fs := newTestStore(t)
	ctx := context.Background()
	sessionID := uuid.New()
	s.Append(ctx, sessionID, TypeGameStarted, nil, map[string]any{})
	fs.OnBulkCreateSessionEvents = func(context.Context, []store.CreateSessionEventParams) error {
		return errors.New("db down")
	}

	s.Persist(ctx, sessionID)

	if n, _ := rdb.Exists(ctx, streamKey(sessionID)).Result(); n != 1 {
		t.Fatal("stream deleted although the insert failed")
	}
}

// With Redis down, Append and Persist give up without panicking and Read
// falls back to the persisted events.
func TestRedisDown_AppendPersistAndReadDegrade(t *testing.T) {
	s, _, mr, fs := newTestStore(t)
	ctx := context.Background()
	sessionID := uuid.New()
	called := false
	fs.OnBulkCreateSessionEvents = func(context.Context, []store.CreateSessionEventParams) error {
		called = true
		return nil
	}
	mr.Close()

	s.Append(ctx, sessionID, TypeGameStarted, nil, map[string]any{})
	s.Persist(ctx, sessionID)
	if called {
		t.Error("Persist inserted events it could not read")
	}

	if _, err := s.Read(ctx, sessionID); err != nil {
		t.Fatalf("Read with Redis down: %v, want the database fallback", err)
	}
}
