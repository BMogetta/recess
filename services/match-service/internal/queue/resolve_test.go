package queue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	sharedmw "github.com/recess/shared/middleware"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

// switchableRatingClient returns 1500 until fail is set, then errors.
type switchableRatingClient struct {
	ratingv1.RatingServiceClient
	mu   sync.Mutex
	fail bool
}

func (s *switchableRatingClient) GetRating(_ context.Context, _ *ratingv1.GetRatingRequest, _ ...grpc.CallOption) (*ratingv1.GetRatingResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return nil, errors.New("rating unavailable")
	}
	return &ratingv1.GetRatingResponse{Mmr: 1500}, nil
}

func (s *switchableRatingClient) setFail(v bool) {
	s.mu.Lock()
	s.fail = v
	s.mu.Unlock()
}

// proposeBackdated enqueues both players, backdates their join times and
// runs one tick. It returns the match ID and each player's original
// joined_at.
func proposeBackdated(t *testing.T, svc *Service, p1, p2 uuid.UUID) (uuid.UUID, map[uuid.UUID]string) {
	t.Helper()
	ctx := context.Background()
	for _, p := range []uuid.UUID{p1, p2} {
		if _, err := svc.Enqueue(ctx, p); err != nil {
			t.Fatalf("Enqueue %s: %v", p, err)
		}
	}
	joined := map[uuid.UUID]string{
		p1: backdateJoin(t, svc, p1, time.Now().Add(-4*time.Minute)),
		p2: backdateJoin(t, svc, p2, time.Now().Add(-3*time.Minute)),
	}
	svc.FindAndPropose(ctx)
	return pendingMatchID(t, svc), joined
}

func assertNoProposalState(t *testing.T, svc *Service, matchID uuid.UUID, players ...uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if n, _ := svc.rdb.Exists(ctx, pendingKey(matchID), shadowKey(matchID)).Result(); n != 0 {
		t.Errorf("pending or shadow record of %s left behind", matchID)
	}
	for _, p := range players {
		if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p)).Result(); n != 0 {
			t.Errorf("player %s still marked as confirming", p)
		}
	}
}

// A player who had not answered yet must learn that the opponent declined;
// otherwise the "Match found" prompt stays up until an accept fails.
func TestDecline_NotifiesOpponentWhoHadNotAccepted(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	drain := collectEvents(t, svc, p1, p2)

	if err := svc.Decline(ctx, p1, matchID); err != nil {
		t.Fatalf("Decline: %v", err)
	}
	events := drain()
	if !hasEvent(events[p2], sharedws.EventMatchCancelled, "opponent_declined") {
		t.Errorf("opponent not told about the decline: %+v", events[p2])
	}
	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p2.String()).Result(); err == nil {
		t.Error("opponent who had not accepted was re-queued")
	}
	assertNoProposalState(t, svc, matchID, p1, p2)
}

// The acceptor goes back to the queue with the MMR and wait time it had,
// without a new rating lookup that could fail or move it.
func TestDecline_RequeuedAcceptorKeepsWaitTime(t *testing.T) {
	rc := &switchableRatingClient{}
	svc, _ := newQueueTestService(t, rc)
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID, joined := proposeBackdated(t, svc, p1, p2)
	drain := collectEvents(t, svc, p1, p2)

	if err := svc.Accept(ctx, p2, matchID); err != nil {
		t.Fatal(err)
	}
	rc.setFail(true)
	if err := svc.Decline(ctx, p1, matchID); err != nil {
		t.Fatalf("Decline: %v", err)
	}

	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p2.String()).Result(); err != nil {
		t.Fatalf("acceptor not re-queued: %v", err)
	}
	if got, _ := svc.rdb.HGet(ctx, metaKey(p2), "joined_at").Result(); got != joined[p2] {
		t.Errorf("acceptor joined_at = %q, want original %q", got, joined[p2])
	}
	events := drain()
	if !hasEvent(events[p2], sharedws.EventQueueJoined, "opponent_declined") {
		t.Errorf("acceptor not notified of the re-queue: %+v", events[p2])
	}
	assertNoProposalState(t, svc, matchID, p1, p2)
}

func TestHandleMatchExpiry_RequeuedAcceptorKeepsWaitTime(t *testing.T) {
	rc := &switchableRatingClient{}
	svc, mr := newQueueTestService(t, rc)
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID, joined := proposeBackdated(t, svc, p1, p2)

	if err := svc.Accept(ctx, p1, matchID); err != nil {
		t.Fatal(err)
	}
	rc.setFail(true)
	mr.FastForward(ConfirmationWindowSecs*time.Second + time.Second)
	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatalf("handleMatchExpiry: %v", err)
	}

	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p1.String()).Result(); err != nil {
		t.Fatalf("acceptor not re-queued: %v", err)
	}
	if got, _ := svc.rdb.HGet(ctx, metaKey(p1), "joined_at").Result(); got != joined[p1] {
		t.Errorf("acceptor joined_at = %q, want original %q", got, joined[p1])
	}
	assertNoProposalState(t, svc, matchID, p1, p2)
}

// A backfill bot that accepted must not be put back in the queue when the
// human declines or times out: bot-runner only queues it on an activation
// and does not answer a second match_found.
func TestProposalFallsThrough_DoesNotRequeueBotAcceptor(t *testing.T) {
	cases := []struct {
		name    string
		resolve func(svc *Service, human uuid.UUID, matchID uuid.UUID)
		reason  string
	}{
		{"human declines", func(svc *Service, human, matchID uuid.UUID) {
			if err := svc.Decline(context.Background(), human, matchID); err != nil {
				t.Fatal(err)
			}
		}, "opponent_declined"},
		{"human times out", func(svc *Service, _, matchID uuid.UUID) {
			// The outcome is asserted through the emitted events below.
			_ = svc.handleMatchExpiry(context.Background(), matchID)
		}, "opponent_timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newQueueTestService(t, &stubRatingClient{})
			ctx := context.Background()
			human, bot := uuid.New(), uuid.New()
			if err := svc.rdb.SAdd(ctx, keyBotKnown, bot.String()).Err(); err != nil {
				t.Fatal(err)
			}
			matchID := proposePair(t, svc, human, bot)
			drain := collectEvents(t, svc, human, bot)
			if err := svc.Accept(ctx, bot, matchID); err != nil {
				t.Fatal(err)
			}

			tc.resolve(svc, human, matchID)

			if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, bot.String()).Result(); err == nil {
				t.Error("bot was re-queued")
			}
			if !hasEvent(drain()[bot], sharedws.EventMatchCancelled, tc.reason) {
				t.Errorf("bot not told the match was cancelled (%s)", tc.reason)
			}
		})
	}
}

// Accept, Decline and the expiry task race on the same proposal. Whatever
// the interleaving, no proposal key may be left behind (a write after the
// resolution recreated them without a TTL), and a player who accepted must
// end up queued, in a started match, or told the match is gone.
func TestProposal_ConcurrentResolution_NoLostPlayerOrLeakedKeys(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	svc.lobbyClient = &fakeLobbyClient{}
	svc.gameClient = &fakeGameClient{}
	ctx := context.Background()

	for i := 0; i < 150; i++ {
		p1, p2 := uuid.New(), uuid.New()
		matchID := proposePair(t, svc, p1, p2)

		var wg sync.WaitGroup
		var acceptErr error
		wg.Add(3)
		go func() { defer wg.Done(); acceptErr = svc.Accept(ctx, p2, matchID) }()
		go func() { defer wg.Done(); _ = svc.Decline(ctx, p1, matchID) }()
		go func() {
			defer wg.Done()
			if i%3 == 0 {
				// Racing a concurrent decline may legitimately error.
				_ = svc.handleMatchExpiry(ctx, matchID)
			}
		}()
		wg.Wait()

		if n, _ := svc.rdb.Exists(ctx, pendingKey(matchID), shadowKey(matchID)).Result(); n != 0 {
			t.Fatalf("iteration %d: proposal keys left behind", i)
		}
		for _, p := range []uuid.UUID{p1, p2} {
			if n, _ := svc.rdb.Exists(ctx, playerMatchKey(p)).Result(); n != 0 {
				t.Fatalf("iteration %d: player %s still marked as confirming", i, p)
			}
		}
		if acceptErr == nil {
			// p2's accept landed before the proposal was resolved, so the
			// resolution must have put p2 back in the queue.
			if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p2.String()).Result(); err != nil {
				t.Fatalf("iteration %d: accepted player neither queued nor notified: %v", i, err)
			}
		}
		_ = svc.ResetPlayer(ctx, p1)
		_ = svc.ResetPlayer(ctx, p2)
	}
}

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

// An entry whose metadata expired (QueueMetaTTL) is evicted and told so,
// instead of staying in queue:ranked forever with no join time.
func TestFindAndPropose_EvictsEntryPastMaxWait(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	stale, fresh := uuid.New(), uuid.New()
	if _, err := svc.Enqueue(ctx, stale); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(QueueMetaTTL + time.Second)
	if _, err := svc.Enqueue(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	drain := collectEvents(t, svc, stale)

	svc.FindAndPropose(ctx)

	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, stale.String()).Result(); err == nil {
		t.Error("entry past the max wait still queued")
	}
	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, fresh.String()).Result(); err != nil {
		t.Errorf("fresh entry evicted: %v", err)
	}
	if !hasEvent(drain()[stale], sharedws.EventQueueLeft, "queue_timeout") {
		t.Error("evicted player not notified")
	}
	if _, err := svc.Enqueue(ctx, stale); err != nil {
		t.Errorf("evicted player cannot queue again: %v", err)
	}
}

// A platform-banned player keeps a valid access token for a while; the
// queue must refuse them during that window, including re-queues.
func TestRemoveBanned_BlocksEnqueue(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	if _, err := svc.Enqueue(ctx, p); err != nil {
		t.Fatal(err)
	}

	drain := collectEvents(t, svc, p)

	removed, err := svc.RemoveBanned(ctx, p, nil)
	if err != nil || !removed {
		t.Fatalf("RemoveBanned = (%v, %v), want (true, nil)", removed, err)
	}
	if !hasEvent(drain()[p], sharedws.EventQueueLeft, "banned") {
		t.Error("dequeued player not told")
	}
	if _, err := svc.Enqueue(ctx, p); !errors.Is(err, ErrPlatformBanned) {
		t.Fatalf("Enqueue after ban: want ErrPlatformBanned, got %v", err)
	}
	if ttl := mr.TTL(banGuardKey(p)); ttl <= 0 || ttl > sharedmw.JWTTTL {
		t.Errorf("ban guard TTL = %v, want (0, JWTTTL]", ttl)
	}

	// A short ban only blocks until it ends.
	q := uuid.New()
	exp := time.Now().Add(2 * time.Minute)
	if _, err := svc.RemoveBanned(ctx, q, &exp); err != nil {
		t.Fatal(err)
	}
	if ttl := mr.TTL(banGuardKey(q)); ttl <= 0 || ttl > 2*time.Minute {
		t.Errorf("short ban guard TTL = %v, want (0, 2m]", ttl)
	}
	mr.FastForward(2*time.Minute + time.Second)
	if _, err := svc.Enqueue(ctx, q); err != nil {
		t.Errorf("Enqueue after the ban ended: %v", err)
	}
}

func TestRemoveBanned_CancelsPendingProposal(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	banned, other := uuid.New(), uuid.New()
	matchID, joined := proposeBackdated(t, svc, banned, other)
	if err := svc.Accept(ctx, other, matchID); err != nil {
		t.Fatal(err)
	}
	drain := collectEvents(t, svc, banned, other)

	removed, err := svc.RemoveBanned(ctx, banned, nil)
	if err != nil || !removed {
		t.Fatalf("RemoveBanned = (%v, %v), want (true, nil)", removed, err)
	}
	if err := svc.Accept(ctx, banned, matchID); !errors.Is(err, ErrMatchNotFound) {
		t.Errorf("banned player could still accept: %v", err)
	}
	if got, _ := svc.rdb.HGet(ctx, metaKey(other), "joined_at").Result(); got != joined[other] {
		t.Errorf("opponent joined_at = %q, want original %q", got, joined[other])
	}
	if n, _ := svc.rdb.LLen(ctx, declinesKey(banned)).Result(); n != 0 {
		t.Errorf("banned player got %d decline strikes", n)
	}
	events := drain()
	if !hasEvent(events[other], sharedws.EventQueueJoined, "opponent_left") {
		t.Errorf("opponent not re-queued with a notice: %+v", events[other])
	}
	if !hasEvent(events[banned], sharedws.EventMatchCancelled, "banned") {
		t.Errorf("banned player not told: %+v", events[banned])
	}
	assertNoProposalState(t, svc, matchID, banned, other)
}

// The common stale case is a lone player who closed the app: one queued
// entry must still be evicted.
func TestFindAndPropose_EvictsLoneEntryPastMaxWait(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	if _, err := svc.Enqueue(ctx, p); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(QueueMetaTTL + time.Second)

	svc.FindAndPropose(ctx)

	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p.String()).Result(); err == nil {
		t.Error("lone entry past the max wait still queued")
	}
}

// An expiry task that runs well after the confirmation window (worker
// restart, backlog) must still re-queue the acceptor and tell both players.
func TestHandleMatchExpiry_LateTaskStillResolves(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	if err := svc.Accept(ctx, p1, matchID); err != nil {
		t.Fatal(err)
	}
	drain := collectEvents(t, svc, p1, p2)
	mr.FastForward(2 * time.Minute)

	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatal(err)
	}
	events := drain()
	if !hasEvent(events[p1], sharedws.EventQueueJoined, "opponent_timeout") {
		t.Errorf("acceptor not re-queued after a late expiry: %+v", events[p1])
	}
	if !hasEvent(events[p2], sharedws.EventMatchCancelled, "timeout_penalty") {
		t.Errorf("player who timed out not told: %+v", events[p2])
	}
}

// A failed bot lookup must not re-queue a possible bot.
func TestRequeue_BotLookupFailureCancels(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	// A wrong type on bot:known makes SISMEMBER fail.
	if err := svc.rdb.Set(ctx, keyBotKnown, "x", 0).Err(); err != nil {
		t.Fatal(err)
	}
	drain := collectEvents(t, svc, p)
	matchID := uuid.New()
	svc.requeue(ctx, matchID, requeueEntry{playerID: p, mmr: 1500}, "opponent_declined", "opponent_declined")

	if _, err := svc.rdb.ZScore(ctx, keyQueueSortedSet, p.String()).Result(); err == nil {
		t.Error("player re-queued although the bot lookup failed")
	}
	if !hasEvent(drain()[p], sharedws.EventMatchCancelled, "opponent_declined") {
		t.Error("player not told")
	}
}
