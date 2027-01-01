package lobby_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// reaperStore answers CleanupOrphanRooms from a script and reports each call.
type reaperStore struct {
	store.Store
	results []error
	calls   chan struct{}
}

func (s *reaperStore) CleanupOrphanRooms(context.Context, time.Duration, time.Duration) (int, error) {
	var err error
	if len(s.results) > 0 {
		err, s.results = s.results[0], s.results[1:]
	}
	s.calls <- struct{}{}
	if err != nil {
		return 0, err
	}
	return 2, nil
}

func TestStartReaper_KeepsRunningAfterAFailureUntilCancelled(t *testing.T) {
	st := &reaperStore{results: []error{errors.New("db down")}, calls: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		lobby.StartReaper(ctx, st, time.Millisecond)
		close(done)
	}()

	// The first run fails; the reaper must still run again.
	for i := 0; i < 2; i++ {
		select {
		case <-st.calls:
		case <-time.After(5 * time.Second):
			t.Fatalf("reaper ran %d times, want 2", i)
		}
	}
	cancel()
	// Drain a run that may have started before the cancel.
	for {
		select {
		case <-st.calls:
			continue
		case <-done:
			return
		case <-time.After(5 * time.Second):
			t.Fatal("reaper did not stop after cancel")
		}
	}
}
