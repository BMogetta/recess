package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// Withdrawals come back in surrender order, a player withdraws once per
// session, and a withdrawn player no longer sees the session as active.
func TestWithdrawals(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	var ids []uuid.UUID
	for range 3 {
		p, err := s.CreatePlayer(ctx, "wd_"+uuid.NewString()[:8])
		if err != nil {
			t.Fatalf("CreatePlayer: %v", err)
		}
		ids = append(ids, p.ID)
	}
	room, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "rootaccess", OwnerID: ids[0], MaxPlayers: 3,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	for i, id := range ids {
		if err := s.AddPlayerToRoom(ctx, room.ID, id, i); err != nil {
			t.Fatalf("AddPlayerToRoom: %v", err)
		}
	}
	gs, err := s.CreateGameSession(ctx, room.ID, "rootaccess", []byte(`{}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}

	if err := s.RecordWithdrawal(ctx, gs.ID, ids[2], 7); err != nil {
		t.Fatalf("RecordWithdrawal: %v", err)
	}
	if err := s.RecordWithdrawal(ctx, gs.ID, ids[0], 3); err != nil {
		t.Fatalf("RecordWithdrawal: %v", err)
	}
	if err := s.RecordWithdrawal(ctx, gs.ID, ids[0], 9); err == nil {
		t.Error("expected a second withdrawal of the same player to fail")
	}

	got, err := s.ListWithdrawals(ctx, gs.ID)
	if err != nil {
		t.Fatalf("ListWithdrawals: %v", err)
	}
	if want := []uuid.UUID{ids[0], ids[2]}; !slices.Equal(got, want) {
		t.Errorf("ListWithdrawals = %v, want %v (by move number)", got, want)
	}

	// Pause consensus counts only players still in the session: ids[1]'s vote
	// completes it, and a withdrawn player's vote never counts.
	if done, err := s.VotePause(ctx, gs.ID, ids[0]); err != nil || done {
		t.Fatalf("VotePause(withdrawn) = %v, %v; want not done", done, err)
	}
	if done, err := s.VotePause(ctx, gs.ID, ids[1]); err != nil || !done {
		t.Errorf("VotePause(last remaining) = %v, %v; want done", done, err)
	}

	for i, want := range []int{0, 1, 0} {
		active, err := s.ListActiveSessions(ctx, ids[i])
		if err != nil {
			t.Fatalf("ListActiveSessions: %v", err)
		}
		if len(active) != want {
			t.Errorf("player %d sees %d active sessions, want %d", i, len(active), want)
		}
	}
}
