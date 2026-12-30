package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

// lateVoteStore delivers one player's ready vote right after the ready
// timeout handler has read the session, the window in which the last player
// readying up used to be lost.
type lateVoteStore struct {
	*store.PGStore
	sessionID, voter uuid.UUID
	voted            bool
	// onAllReady, when set, runs after the late vote, as the ready endpoint
	// does when the vote completes the set.
	onAllReady func(ctx context.Context) error
}

func (s *lateVoteStore) ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]store.RoomPlayer, error) {
	if !s.voted {
		s.voted = true
		if _, err := s.PGStore.VoteReady(ctx, s.sessionID, s.voter); err != nil {
			return nil, err
		}
		if s.onAllReady != nil {
			if err := s.onAllReady(ctx); err != nil {
				return nil, err
			}
		}
	}
	return s.PGStore.ListRoomPlayers(ctx, roomID)
}

func TestReadyTimeout_LastVoteAfterCheckKeepsSessionAlive(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	gs, p1, p2 := seedPGSession(t, rt.st)
	if _, err := rt.st.VoteReady(ctx, gs.ID, p1); err != nil {
		t.Fatal(err)
	}

	st := &lateVoteStore{PGStore: rt.st, sessionID: gs.ID, voter: p2}
	h := runtime.NewTimerHandlers(rt.svc, ws.NewHub(), st, nil, &noopTimer{}, &fakeRegistry{game: endsOnMoveGame{}})
	if err := h.HandleReadyTimeout(ctx, makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("HandleReadyTimeout: %v", err)
	}

	after, err := rt.st.GetGameSession(ctx, gs.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.FinishedAt != nil {
		t.Error("session ended as ready_timeout although every player had readied up")
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, gs.ID); n != 0 {
		t.Errorf("expected no game result, got %d", n)
	}
}

// Same race, but the game has already started (OnAllReady ran) before the
// timeout takes the lock. The started game must not end as a ready_timeout.
func TestReadyTimeout_GameStartedBeforeFinishKeepsSessionAlive(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	gs, p1, p2 := seedPGSession(t, rt.st)
	if _, err := rt.st.VoteReady(ctx, gs.ID, p1); err != nil {
		t.Fatal(err)
	}

	st := &lateVoteStore{PGStore: rt.st, sessionID: gs.ID, voter: p2, onAllReady: func(ctx context.Context) error {
		session, err := rt.st.GetGameSession(ctx, gs.ID)
		if err != nil {
			return err
		}
		rt.svc.OnAllReady(ctx, session, nil)
		return nil
	}}
	h := runtime.NewTimerHandlers(rt.svc, ws.NewHub(), st, nil, &noopTimer{}, &fakeRegistry{game: endsOnMoveGame{}})
	if err := h.HandleReadyTimeout(ctx, makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("HandleReadyTimeout: %v", err)
	}

	after, err := rt.st.GetGameSession(ctx, gs.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.FinishedAt != nil {
		t.Error("started game ended as ready_timeout")
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, gs.ID); n != 0 {
		t.Errorf("expected no game result, got %d", n)
	}
}

// A ready vote that lands after the timeout finished the session is refused,
// so the game cannot start on a finished session.
func TestVoteReady_AfterReadyTimeoutFinish(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	gs, p1, p2 := seedPGSession(t, rt.st)
	if _, err := rt.st.VoteReady(ctx, gs.ID, p1); err != nil {
		t.Fatal(err)
	}
	if err := rt.st.FinishSession(ctx, gs.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := rt.st.VoteReady(ctx, gs.ID, p2); !errors.Is(err, store.ErrSessionFinished) {
		t.Errorf("store VoteReady after finish: got %v, want ErrSessionFinished", err)
	}
	after, _ := rt.st.GetGameSession(ctx, gs.ID)
	if len(after.ReadyPlayers) != 1 {
		t.Errorf("vote recorded on a finished session: %v", after.ReadyPlayers)
	}
	if _, err := rt.svc.VoteReady(ctx, gs.ID, p2); !errors.Is(err, runtime.ErrGameOver) {
		t.Errorf("runtime VoteReady after finish: got %v, want ErrGameOver", err)
	}
}
