package runtime_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
)

// countingStore counts player lookups.
type countingStore struct {
	*testutil.FakeStore
	getPlayer atomic.Int32
}

func (s *countingStore) GetPlayer(ctx context.Context, id uuid.UUID) (store.Player, error) {
	s.getPlayer.Add(1)
	return s.FakeStore.GetPlayer(ctx, id)
}

// Every human move calls MaybeFireBot for the next player. Once a player is
// known to be human, later calls must not query the store again (#464).
func TestMaybeFireBot_CachesHumanLookups(t *testing.T) {
	ctx := context.Background()
	cs := &countingStore{FakeStore: testutil.NewFakeStore()}
	svc := runtime.New(cs, &fakeRegistry{game: &stubTicTacToe{}}, nil, nil, nil)
	human, _ := cs.CreatePlayer(ctx, "alice")
	session := uuid.New()

	for range 3 {
		svc.MaybeFireBot(ctx, nil, session, human.ID)
	}
	if got := cs.getPlayer.Load(); got != 1 {
		t.Errorf("GetPlayer called %d times for 3 human moves, want 1", got)
	}
}

// A failed lookup says nothing about the player, so it is not cached.
func TestMaybeFireBot_DoesNotCacheFailedLookups(t *testing.T) {
	ctx := context.Background()
	cs := &countingStore{FakeStore: testutil.NewFakeStore()}
	svc := runtime.New(cs, &fakeRegistry{game: &stubTicTacToe{}}, nil, nil, nil)
	unknown := uuid.New()

	svc.MaybeFireBot(ctx, nil, uuid.New(), unknown)
	svc.MaybeFireBot(ctx, nil, uuid.New(), unknown)
	if got := cs.getPlayer.Load(); got != 2 {
		t.Errorf("GetPlayer called %d times, want 2 (failed lookups are retried)", got)
	}
}
