package cleanup

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakePruner struct {
	mu        sync.Mutex
	calls     int
	retention time.Duration
	fail      bool
}

func (f *fakePruner) PruneSessions(_ context.Context, retention time.Duration) (int64, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.retention = retention
	if f.fail {
		return 0, 0, errors.New("db down")
	}
	return 1, 2, nil
}

func (f *fakePruner) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Run prunes at start, keeps pruning on every tick (also after a failed
// pass) and stops with its context.
func TestRun_PrunesAtStartAndOnEveryTick(t *testing.T) {
	p := &fakePruner{fail: true}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Run(ctx, p, 10*time.Millisecond, 7*24*time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for p.count() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("pruned %d times, want at least 3", p.count())
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop with its context")
	}
	if p.retention != 7*24*time.Hour {
		t.Errorf("retention = %v", p.retention)
	}
}
