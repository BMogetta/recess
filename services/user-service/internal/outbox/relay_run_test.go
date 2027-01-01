package outbox

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"github.com/recess/services/user-service/internal/store"
)

// scriptStore fails every other relay and every prune, and counts calls.
type scriptStore struct {
	mu     sync.Mutex
	relays int
	prunes int
}

func (s *scriptStore) RelayOutboxTasks(context.Context, []uuid.UUID, int, func(store.OutboxTask) error) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relays++
	if s.relays%2 == 1 {
		return 0, errors.New("db down")
	}
	return 1, nil
}

func (s *scriptStore) PruneOutboxTasks(context.Context, time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prunes++
	return 0, errors.New("db down")
}

// Run keeps relaying after failed ticks and still prunes once an hour.
func TestRun_SurvivesFailuresAndPrunesHourly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &scriptStore{}
		r := NewRelay(st, nil, slog.Default())
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			r.Run(ctx, time.Minute, retention)
			close(done)
		}()

		time.Sleep(61*time.Minute + time.Second)
		cancel()
		<-done

		st.mu.Lock()
		defer st.mu.Unlock()
		if st.relays != 61 {
			t.Errorf("relayed %d times in 61 minutes, want 61", st.relays)
		}
		if st.prunes != 1 {
			t.Errorf("pruned %d times in 61 minutes, want 1", st.prunes)
		}
	})
}

// Relay gives up quietly on a store error: Run retries the task later.
func TestRelay_StoreErrorIsNotFatal(t *testing.T) {
	st := &scriptStore{}
	NewRelay(st, nil, slog.Default()).Relay(context.Background(), []uuid.UUID{uuid.New()})
	if st.relays != 1 {
		t.Fatalf("relays = %d, want 1", st.relays)
	}
}
