package queue

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Dequeue and a re-enqueue race. A queued player must always keep its
// metadata, or the next tick treats the entry as expired.
func TestDequeue_ConcurrentEnqueue_KeepsMetadata(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()

	// Reads both keys in one step, so a hit is a real state, not a
	// half-applied Dequeue.
	queuedWithoutMeta := redis.NewScript(`
if redis.call('ZSCORE', KEYS[1], ARGV[1]) and redis.call('EXISTS', KEYS[2]) == 0 then return 1 end
return 0`)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, op := range []func(){
		func() { _, _ = svc.Dequeue(ctx, p) },
		func() { _, _ = svc.Enqueue(ctx, p) },
		func() { _, _ = svc.Enqueue(ctx, p) },
	} {
		wg.Add(1)
		go func(op func()) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					op()
				}
			}
		}(op)
	}
	deadline := time.Now().Add(time.Second)
	found := false
	for time.Now().Before(deadline) && !found {
		n, err := queuedWithoutMeta.Run(ctx, svc.rdb, []string{keyQueueSortedSet, metaKey(p)}, p.String()).Int()
		if err != nil {
			t.Fatal(err)
		}
		found = n == 1
	}
	close(stop)
	wg.Wait()
	if found {
		t.Fatal("player was queued without metadata")
	}
}