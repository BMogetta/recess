package queue

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// A tick that cannot read the queue proposes nothing and still releases the
// matchmaking lock for the next tick.
func TestFindAndPropose_UnreadableQueueReleasesLock(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	if err := mr.Set(keyQueueSortedSet, "x"); err != nil {
		t.Fatal(err)
	}

	svc.FindAndPropose(context.Background())

	if mr.Exists(keyMatchmakeLock) {
		t.Fatal("matchmaking lock left behind")
	}
}

// A claim that fails in Redis proposes nothing.
func TestPropose_ClaimFailureProposesNothing(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	if err := mr.Set(keyQueueSortedSet, "x"); err != nil {
		t.Fatal(err)
	}
	if svc.propose(context.Background(), uuid.NewString(), uuid.NewString(), 1000, 1000, 1) {
		t.Fatal("propose reported a match although the claim failed")
	}
}

// Without a readable bot registry there are no reservations: bots go
// through the matchmaker like anyone else for that tick.
func TestQueuedReservations_UnreadableRegistryMeansNone(t *testing.T) {
	svc, mr := newQueueTestService(t, &stubRatingClient{})
	if err := mr.Set(keyBotKnown, "x"); err != nil {
		t.Fatal(err)
	}
	if res := svc.queuedReservations(context.Background()); res != nil {
		t.Fatalf("reservations = %v, want none", res)
	}
}
