package queue

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/domain/matchmaking"
	"github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
)

// proposePair enqueues two players with equal MMR and runs one matchmaking
// tick, returning the match ID of the resulting proposal.
func proposePair(t *testing.T, svc *Service, p1, p2 uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	if _, err := svc.Enqueue(ctx, p1); err != nil {
		t.Fatalf("Enqueue p1: %v", err)
	}
	if _, err := svc.Enqueue(ctx, p2); err != nil {
		t.Fatalf("Enqueue p2: %v", err)
	}
	svc.FindAndPropose(ctx)

	keys, err := svc.rdb.Keys(ctx, keyPending+"*").Result()
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("expected 1 pending match, got %d", len(keys))
	}
	id, err := uuid.Parse(strings.TrimPrefix(keys[0], keyPending))
	if err != nil {
		t.Fatalf("parse match id: %v", err)
	}
	return id
}

func TestEnqueue_RejectsPlayerConfirmingMatch(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	proposePair(t, svc, p1, p2)

	_, err := svc.Enqueue(ctx, p1)
	if !errors.Is(err, ErrMatchPending) {
		t.Fatalf("Enqueue during confirmation: want ErrMatchPending, got %v", err)
	}
	if n, _ := svc.rdb.ZCard(ctx, keyQueueSortedSet).Result(); n != 0 {
		t.Errorf("player re-entered the queue while confirming: queue size %d", n)
	}
}

func TestDecline_ReleasesBothPlayersForRequeue(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)

	if err := svc.Decline(ctx, p1, matchID); err != nil {
		t.Fatalf("Decline: %v", err)
	}
	for _, p := range []uuid.UUID{p1, p2} {
		if _, err := svc.Enqueue(ctx, p); err != nil {
			t.Errorf("Enqueue %s after decline: %v", p, err)
		}
	}
}

func TestHandleMatchExpiry_ReleasesBothPlayers(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)

	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatalf("handleMatchExpiry: %v", err)
	}

	for _, p := range []uuid.UUID{p1, p2} {
		if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p)).Result(); n != 0 {
			t.Errorf("player match key for %s survived expiry", p)
		}
	}
}

// A player who leaves between the snapshot and the proposal must not be
// proposed, and their would-be opponent must stay queued.
func TestFindAndPropose_SkipsPlayerWhoLeftAfterSnapshot(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	if _, err := svc.Enqueue(ctx, p1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enqueue(ctx, p2); err != nil {
		t.Fatal(err)
	}

	svc.afterSnapshot = func() {
		if _, err := svc.Dequeue(ctx, p2); err != nil {
			t.Errorf("Dequeue: %v", err)
		}
	}
	svc.FindAndPropose(ctx)

	if keys, _ := svc.rdb.Keys(ctx, keyPending+"*").Result(); len(keys) != 0 {
		t.Errorf("proposed a match with a player who left: %v", keys)
	}
	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p1.String()).Result(); err != nil {
		t.Errorf("remaining player should stay queued: %v", err)
	}
	if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p2)).Result(); n != 0 {
		t.Error("player who left was marked as confirming a match")
	}
}

// A tick that outlives lockTTL must not delete the lock another instance
// acquired after it expired.
func TestFindAndPropose_DoesNotReleaseForeignLock(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	if _, err := svc.Enqueue(ctx, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enqueue(ctx, uuid.New()); err != nil {
		t.Fatal(err)
	}

	svc.afterSnapshot = func() {
		// Our lock expired and another instance took it.
		if err := svc.rdb.Set(ctx, keyMatchmakeLock, "other-instance", lockTTL).Err(); err != nil {
			t.Errorf("set: %v", err)
		}
	}
	svc.FindAndPropose(ctx)

	got, err := svc.rdb.Get(ctx, keyMatchmakeLock).Result()
	if err != nil {
		t.Fatalf("lock held by the other instance was deleted: %v", err)
	}
	if got != "other-instance" {
		t.Errorf("lock value = %q, want other-instance", got)
	}
}

// Two instances tick concurrently while every player keeps calling Enqueue
// and Dequeue. Against real Redis, no player may ever be in two pending
// matches, or in the queue and a pending match at once.
func TestQueue_ConcurrentEnqueueAndPropose_NoDoubleMatch(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	rdb := testutil.NewTestRedisContainer(t)
	ctx := context.Background()

	newSvc := func() *Service {
		return &Service{
			rdb:          rdb,
			ratingClient: &stubRatingClient{},
			rankedGameID: DefaultRankedGameID,
			queueCfg:     matchmaking.DefaultQueueConfig(),
		}
	}
	instances := []*Service{newSvc(), newSvc()}

	players := make([]uuid.UUID, 12)
	for i := range players {
		players[i] = uuid.New()
	}

	stop := make(chan struct{})
	var tickers sync.WaitGroup
	for _, svc := range instances {
		tickers.Add(1)
		go func(svc *Service) {
			defer tickers.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				svc.FindAndPropose(ctx)
				// Lock contention would otherwise serialize everything on
				// one instance; drop the lock so both instances interleave.
				_ = rdb.Del(ctx, keyMatchmakeLock).Err()
			}
		}(svc)
	}

	var clients sync.WaitGroup
	for i, p := range players {
		clients.Add(1)
		go func(i int, p uuid.UUID) {
			defer clients.Done()
			svc := instances[i%2]
			for j := 0; j < 150; j++ {
				_, _ = svc.Enqueue(ctx, p)
				if j%5 == 4 {
					_, _ = svc.Dequeue(ctx, p)
				}
			}
		}(i, p)
	}
	clients.Wait()
	close(stop)
	tickers.Wait()

	pendingKeys, err := rdb.Keys(ctx, keyPending+"*").Result()
	if err != nil {
		t.Fatal(err)
	}
	inMatches := map[string]int{}
	for _, k := range pendingKeys {
		f, err := rdb.HGetAll(ctx, k).Result()
		if err != nil {
			t.Fatal(err)
		}
		inMatches[f["player_a"]]++
		inMatches[f["player_b"]]++
	}
	if len(pendingKeys) == 0 {
		t.Fatal("no match was proposed; the test did not exercise the race")
	}
	for _, p := range players {
		id := p.String()
		if inMatches[id] > 1 {
			t.Errorf("player %s is in %d pending matches", id, inMatches[id])
		}
		_, err := rdb.ZScore(ctx, keyQueueSortedSet, id).Result()
		queued := err == nil
		if err != nil && err != redis.Nil {
			t.Fatal(err)
		}
		if queued && inMatches[id] > 0 {
			t.Errorf("player %s is queued while confirming a match", id)
		}
	}
}
