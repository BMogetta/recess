package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

func seedCommitSession(t *testing.T, s store.Store) (store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var ids []uuid.UUID
	for range 2 {
		p, err := s.CreatePlayer(ctx, "sc_"+uuid.NewString()[:8])
		if err != nil {
			t.Fatalf("CreatePlayer: %v", err)
		}
		ids = append(ids, p.ID)
	}
	room, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "simgame", OwnerID: ids[0], MaxPlayers: 2,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	gs, err := s.CreateGameSession(ctx, room.ID, "simgame", []byte(`{}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	return gs, ids
}

// One commit per player per phase, listed by phase, deleted per session.
func TestSimultaneousCommits(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	gs, ids := seedCommitSession(t, s)

	ok, err := s.InsertSimultaneousCommit(ctx, store.SimultaneousCommit{SessionID: gs.ID, PhaseID: 0, PlayerID: ids[1], Payload: []byte(`{"pick":3}`)})
	if err != nil || !ok {
		t.Fatalf("first insert: %v, %v", ok, err)
	}
	ok, err = s.InsertSimultaneousCommit(ctx, store.SimultaneousCommit{SessionID: gs.ID, PhaseID: 0, PlayerID: ids[1], Payload: []byte(`{"pick":1}`)})
	if err != nil || ok {
		t.Fatalf("duplicate insert: inserted %v err %v; want false, nil", ok, err)
	}
	if _, err := s.InsertSimultaneousCommit(ctx, store.SimultaneousCommit{SessionID: gs.ID, PhaseID: 0, PlayerID: ids[0], Payload: []byte(`{"pick":2}`), FromTimer: true}); err != nil {
		t.Fatalf("second player: %v", err)
	}
	// Another phase of the same session is a separate set.
	if _, err := s.InsertSimultaneousCommit(ctx, store.SimultaneousCommit{SessionID: gs.ID, PhaseID: 5, PlayerID: ids[1], Payload: []byte(`{"pick":1}`)}); err != nil {
		t.Fatalf("other phase: %v", err)
	}

	commits, err := s.ListSimultaneousCommits(ctx, gs.ID, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(commits) != 2 {
		t.Fatalf("phase 0 commits = %d, want 2", len(commits))
	}
	byPlayer := map[uuid.UUID]store.SimultaneousCommit{}
	for _, c := range commits {
		byPlayer[c.PlayerID] = c
	}
	var first map[string]any
	_ = json.Unmarshal(byPlayer[ids[1]].Payload, &first)
	if first["pick"] != float64(3) {
		t.Errorf("the first commit must stand, got %s", byPlayer[ids[1]].Payload)
	}
	if !byPlayer[ids[0]].FromTimer || byPlayer[ids[1]].FromTimer {
		t.Error("from_timer not round-tripped")
	}
	if byPlayer[ids[0]].CommittedAt.IsZero() || byPlayer[ids[0]].PhaseID != 0 || byPlayer[ids[0]].SessionID != gs.ID {
		t.Errorf("commit fields: %+v", byPlayer[ids[0]])
	}

	if err := s.DeleteSimultaneousCommits(ctx, gs.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	for _, phase := range []int{0, 5} {
		if left, _ := s.ListSimultaneousCommits(ctx, gs.ID, phase); len(left) != 0 {
			t.Errorf("phase %d: %d commits left", phase, len(left))
		}
	}
}

func TestLockSessionTurn(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	gs, _ := seedCommitSession(t, s)

	err := s.WithTx(ctx, func(tx store.Store) error { return tx.LockSessionTurn(ctx, gs.ID, 0) })
	if err != nil {
		t.Fatalf("lock at the current move count: %v", err)
	}
	err = s.WithTx(ctx, func(tx store.Store) error { return tx.LockSessionTurn(ctx, gs.ID, 1) })
	if !errors.Is(err, store.ErrStaleMoveCount) {
		t.Errorf("stale move count: err = %v, want ErrStaleMoveCount", err)
	}
	err = s.WithTx(ctx, func(tx store.Store) error { return tx.LockSessionTurn(ctx, uuid.New(), 0) })
	if !errors.Is(err, store.ErrSessionFinished) {
		t.Errorf("unknown session: err = %v, want ErrSessionFinished", err)
	}
	if err := s.FinishSession(ctx, gs.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	err = s.WithTx(ctx, func(tx store.Store) error { return tx.LockSessionTurn(ctx, gs.ID, 0) })
	if !errors.Is(err, store.ErrSessionFinished) {
		t.Errorf("finished session: err = %v, want ErrSessionFinished", err)
	}
}

// The lock holds until the transaction ends: a second locker waits, then
// sees the move_count the first one left.
func TestLockSessionTurn_SerializesPhaseWriters(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	gs, _ := seedCommitSession(t, s)

	locked := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.WithTx(ctx, func(tx store.Store) error {
			if err := tx.LockSessionTurn(ctx, gs.ID, 0); err != nil {
				return err
			}
			close(locked)
			<-release
			return tx.UpdateSessionState(ctx, gs.ID, []byte(`{}`), 0)
		})
	}()
	<-locked

	second := make(chan error, 1)
	go func() {
		second <- s.WithTx(ctx, func(tx store.Store) error { return tx.LockSessionTurn(ctx, gs.ID, 0) })
	}()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-second:
		t.Fatalf("second locker did not wait: %v", err)
	default:
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("first transaction: %v", err)
	}
	if err := <-second; !errors.Is(err, store.ErrStaleMoveCount) {
		t.Errorf("second locker: err = %v, want ErrStaleMoveCount", err)
	}
}
