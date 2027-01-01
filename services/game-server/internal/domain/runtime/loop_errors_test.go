package runtime_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
)

// listFailStore fails the listings the startup and idle loops read.
type listFailStore struct {
	store.Store
	mu        sync.Mutex
	idleCalls int
}

func (s *listFailStore) ListSessionsNeedingTimer(context.Context) ([]store.GameSession, error) {
	return nil, errors.New("db down")
}

func (s *listFailStore) ListIdleSoloSessions(context.Context, time.Time, int) ([]store.GameSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idleCalls++
	return nil, errors.New("db down")
}

// A failed listing at startup leaves the timers to Asynq instead of
// crashing the service.
func TestReschedulePending_ListFailureIsNotFatal(t *testing.T) {
	st := &listFailStore{}
	h := runtime.NewTimerHandlers(runtime.New(st, nil, nil, nil, nil), nil, st, nil, nil, nil)
	h.ReschedulePending(context.Background())
}

// The idle expiry loop keeps checking after a failed pass.
func TestRunSoloIdleExpiry_KeepsRunningAfterFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &listFailStore{}
		svc := runtime.New(st, nil, nil, nil, nil)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			svc.RunSoloIdleExpiry(ctx, nil, time.Minute)
			close(done)
		}()

		time.Sleep(3*time.Minute + time.Second)
		cancel()
		<-done

		st.mu.Lock()
		defer st.mu.Unlock()
		if st.idleCalls < 2 {
			t.Fatalf("idle passes = %d, want the loop to keep going after a failure", st.idleCalls)
		}
	})
}
