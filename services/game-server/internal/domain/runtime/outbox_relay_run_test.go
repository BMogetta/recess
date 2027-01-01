package runtime_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
)

// outboxScriptStore fails every other relay and every prune, and counts calls.
type outboxScriptStore struct {
	store.Store
	mu     sync.Mutex
	relays int
	prunes int
}

func (s *outboxScriptStore) RelayOutbox(context.Context, store.OutboxFilter, func(store.OutboxEvent) error) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relays++
	if s.relays%2 == 1 {
		return 0, errors.New("db down")
	}
	return 1, nil
}

func (s *outboxScriptStore) PruneOutbox(context.Context, time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prunes++
	return 0, errors.New("db down")
}

// The relay loop keeps going after failed ticks and still prunes hourly.
func TestRunOutboxRelay_SurvivesFailuresAndPrunesHourly(t *testing.T) {
	// The client never connects: the scripted store does not publish.
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = rdb.Close() })

	synctest.Test(t, func(t *testing.T) {
		st := &outboxScriptStore{}
		svc := runtime.New(st, nil, nil, rdb, nil)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			svc.RunOutboxRelay(ctx, time.Minute, 24*time.Hour)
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
