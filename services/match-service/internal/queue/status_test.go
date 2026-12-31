package queue

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestStatus_Idle(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	got, err := svc.Status(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateIdle || got.JoinedAt != nil || got.MatchID != nil {
		t.Errorf("Status = %+v, want bare idle", got)
	}
}

func TestStatus_Queued(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	before := time.Now().UTC().Truncate(time.Second)
	if _, err := svc.Enqueue(ctx, p); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	got, err := svc.Status(ctx, p)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateQueued || got.JoinedAt == nil {
		t.Fatalf("Status = %+v, want queued with joined_at", got)
	}
	if got.JoinedAt.Before(before) || got.JoinedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("joined_at = %v, want about now", got.JoinedAt)
	}
	if got.MatchID != nil || got.Accepted != nil || got.ExpiresInSecs != nil {
		t.Errorf("queued status carries proposal fields: %+v", got)
	}
}

// A re-queue after a failed proposal keeps the original join time, and the
// status reports that one, so the client's elapsed timer stays right.
func TestStatus_QueuedKeepsOriginalJoinTime(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	joined := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Second)
	if _, err := svc.runEnqueue(ctx, p, 1500, joined.Format(time.RFC3339)); err != nil {
		t.Fatalf("runEnqueue: %v", err)
	}
	got, err := svc.Status(ctx, p)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.JoinedAt == nil || !got.JoinedAt.Equal(joined) {
		t.Errorf("joined_at = %v, want %v", got.JoinedAt, joined)
	}
}

// Without its metadata the entry is evicted on the next tick, so it is not
// reported as a search the player could watch.
func TestStatus_QueuedWithoutMetadataIsIdle(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p := uuid.New()
	if _, err := svc.Enqueue(ctx, p); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	svc.rdb.Del(ctx, metaKey(p))
	got, err := svc.Status(ctx, p)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateIdle {
		t.Errorf("Status = %q, want idle", got.Status)
	}
}

func TestStatus_MatchFound(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)

	for _, p := range []uuid.UUID{p1, p2} {
		got, err := svc.Status(ctx, p)
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if got.Status != StateMatchFound || got.MatchID == nil || *got.MatchID != matchID {
			t.Fatalf("Status = %+v, want match_found for %s", got, matchID)
		}
		if got.Accepted == nil || *got.Accepted {
			t.Errorf("accepted = %v, want false", got.Accepted)
		}
		if got.ExpiresInSecs == nil || *got.ExpiresInSecs <= 0 || *got.ExpiresInSecs > ConfirmationWindowSecs {
			t.Errorf("expires_in_secs = %v, want 1..%d", got.ExpiresInSecs, ConfirmationWindowSecs)
		}
		if got.JoinedAt != nil {
			t.Errorf("match_found status carries joined_at: %+v", got)
		}
	}
}

// Each player sees their own acceptance, not the opponent's.
func TestStatus_MatchFoundReportsOwnAcceptance(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	if err := svc.Accept(ctx, p1, matchID); err != nil {
		t.Fatalf("Accept: %v", err)
	}

	for p, want := range map[uuid.UUID]bool{p1: true, p2: false} {
		got, err := svc.Status(ctx, p)
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if got.Accepted == nil || *got.Accepted != want {
			t.Errorf("player %s accepted = %v, want %v", p, got.Accepted, want)
		}
	}
}

// Once the pending record expired, the proposal is no longer offered; until
// the expiry task resolves it (per-player key still set) it reads as
// resolving, so a client keeps its prompt until the outcome event.
func TestStatus_ExpiredProposalIsResolving(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	proposePair(t, svc, p1, p2)
	mr.FastForward(ConfirmationWindowSecs*time.Second + time.Second)

	got, err := svc.Status(ctx, p1)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateResolving || got.MatchID != nil {
		t.Errorf("Status = %+v, want bare resolving", got)
	}
}

// Both accepted: the pending record is gone while the game starts.
func TestStatus_StartingMatchIsResolving(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	svc.rdb.Del(ctx, pendingKey(matchID))

	got, err := svc.Status(ctx, p2)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateResolving {
		t.Errorf("Status = %+v, want resolving", got)
	}
}

// A pending record without an expiry is never written; if one existed it
// would not be offered as a proposal with an unknown deadline.
func TestStatus_PendingWithoutTTLIsNotOffered(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	svc.rdb.Persist(ctx, pendingKey(matchID))

	got, err := svc.Status(ctx, p1)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateResolving {
		t.Errorf("Status = %+v, want resolving", got)
	}
}

// After the proposal is resolved and the player-match key cleared, the
// player reads as idle.
func TestStatus_ResolvedProposalIsIdle(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2 := uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	if err := svc.handleMatchExpiry(ctx, matchID); err != nil {
		t.Fatalf("expiry: %v", err)
	}
	got, err := svc.Status(ctx, p1)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status != StateIdle {
		t.Errorf("Status = %+v, want idle", got)
	}
}

// A player whose match key points at someone else's proposal is not shown
// that proposal.
func TestStatus_OtherPlayersProposalIsNotReported(t *testing.T) {
	svc, _ := newQueueTestService(t, &stubRatingClient{})
	ctx := context.Background()
	p1, p2, stranger := uuid.New(), uuid.New(), uuid.New()
	matchID := proposePair(t, svc, p1, p2)
	svc.rdb.Set(ctx, playerMatchKey(stranger), matchID.String(), time.Minute)

	got, err := svc.Status(ctx, stranger)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Status == StateMatchFound || got.MatchID != nil {
		t.Errorf("Status = %+v, want no proposal", got)
	}
}

func TestStatus_RedisError(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	mr.Close()
	if _, err := svc.Status(context.Background(), uuid.New()); err == nil {
		t.Fatal("Status with Redis down: want error")
	}
}
