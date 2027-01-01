package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// seatWithdrawalTable seats three new players (the first owns the room) at
// an in-progress room with an active rootaccess session.
func seatWithdrawalTable(t *testing.T, s store.Store) (store.Room, store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var ids []uuid.UUID
	for range 3 {
		p, err := s.CreatePlayer(ctx, "ws_"+uuid.NewString()[:8])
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
	if err := s.UpdateRoomStatus(ctx, room.ID, store.RoomStatusInProgress); err != nil {
		t.Fatalf("UpdateRoomStatus: %v", err)
	}
	gs, err := s.CreateGameSession(ctx, room.ID, "rootaccess", []byte(`{}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	return room, gs, ids
}

func busy(t *testing.T, s store.Store, id uuid.UUID) bool {
	t.Helper()
	b, err := s.IsPlayerInActiveRoom(context.Background(), id)
	if err != nil {
		t.Fatalf("IsPlayerInActiveRoom: %v", err)
	}
	return b
}

// A player who withdrew from the room's running session is no longer held
// by the room; the players still in it are. The seat itself stays.
func TestIsPlayerInActiveRoom_IgnoresWithdrawnSeat(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	room, gs, ids := seatWithdrawalTable(t, s)

	if err := s.RecordWithdrawal(ctx, gs.ID, ids[1], 1); err != nil {
		t.Fatalf("RecordWithdrawal: %v", err)
	}
	if busy(t, s, ids[1]) {
		t.Error("the withdrawn player is still held by the room")
	}
	if !busy(t, s, ids[0]) || !busy(t, s, ids[2]) {
		t.Error("a player still in the session was freed")
	}
	players, err := s.ListRoomPlayers(ctx, room.ID)
	if err != nil || len(players) != 3 {
		t.Fatalf("ListRoomPlayers = %d, %v; the seat stays for the result", len(players), err)
	}

	// The session finishes before the room is marked finished: the seat
	// stays free in between.
	if err := s.FinishSession(ctx, gs.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	if busy(t, s, ids[1]) {
		t.Error("the withdrawn player is held again once the session finished")
	}
}

// A withdrawal from an earlier, finished session of the room does not free
// the player from the room's next game.
func TestIsPlayerInActiveRoom_OldWithdrawalDoesNotFree(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	room, gs, ids := seatWithdrawalTable(t, s)

	if err := s.RecordWithdrawal(ctx, gs.ID, ids[1], 1); err != nil {
		t.Fatalf("RecordWithdrawal: %v", err)
	}
	if err := s.FinishSession(ctx, gs.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	if _, err := s.CreateGameSession(ctx, room.ID, "rootaccess", []byte(`{}`), nil, store.SessionModeCasual); err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	if !busy(t, s, ids[1]) {
		t.Error("a withdrawal from a finished session freed the player from the next one")
	}
}

// RemoveWithdrawnSeats deletes only the seats of the session's withdrawn
// players, inside the caller's transaction.
func TestRemoveWithdrawnSeats(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	room, gs, ids := seatWithdrawalTable(t, s)
	for i, id := range []uuid.UUID{ids[0], ids[2]} {
		if err := s.RecordWithdrawal(ctx, gs.ID, id, i+1); err != nil {
			t.Fatalf("RecordWithdrawal: %v", err)
		}
	}

	var freed []uuid.UUID
	if err := s.WithTx(ctx, func(tx store.Store) error {
		var err error
		freed, err = tx.RemoveWithdrawnSeats(ctx, room.ID, gs.ID)
		if err != nil {
			return err
		}
		return tx.UpdateRoomOwner(ctx, room.ID, ids[1])
	}); err != nil {
		t.Fatalf("WithTx: %v", err)
	}
	slices.SortFunc(freed, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	want := []uuid.UUID{ids[0], ids[2]}
	slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if !slices.Equal(freed, want) {
		t.Errorf("freed = %v, want %v", freed, want)
	}

	players, err := s.ListRoomPlayers(ctx, room.ID)
	if err != nil {
		t.Fatalf("ListRoomPlayers: %v", err)
	}
	if len(players) != 1 || players[0].PlayerID != ids[1] || players[0].Seat != 0 {
		t.Errorf("seats left = %+v, want only %s, renumbered to seat 0", players, ids[1])
	}
	r, err := s.GetRoom(ctx, room.ID)
	if err != nil || r.OwnerID != ids[1] {
		t.Errorf("owner = %s, %v; want %s", r.OwnerID, err, ids[1])
	}

	again, err := s.RemoveWithdrawnSeats(ctx, room.ID, gs.ID)
	if err != nil || len(again) != 0 {
		t.Errorf("second RemoveWithdrawnSeats = %v, %v; want nothing left to free", again, err)
	}
}

// Freeing seat 0 of three renumbers the two left to 0 and 1, in seat order,
// as the service role (which may update only the seat column).
func TestRemoveWithdrawnSeats_RenumbersSeatsLeft(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	room, gs, ids := seatWithdrawalTable(t, s)
	if err := s.RecordWithdrawal(ctx, gs.ID, ids[0], 1); err != nil {
		t.Fatalf("RecordWithdrawal: %v", err)
	}
	if _, err := s.RemoveWithdrawnSeats(ctx, room.ID, gs.ID); err != nil {
		t.Fatalf("RemoveWithdrawnSeats: %v", err)
	}
	players, err := s.ListRoomPlayers(ctx, room.ID)
	if err != nil {
		t.Fatalf("ListRoomPlayers: %v", err)
	}
	if len(players) != 2 || players[0].PlayerID != ids[1] || players[0].Seat != 0 ||
		players[1].PlayerID != ids[2] || players[1].Seat != 1 {
		t.Errorf("seats = %+v, want %s at 0 and %s at 1", players, ids[1], ids[2])
	}
}

// A player who withdrew, had the seat freed by the rematch claim and takes a
// seat again in the reopened room is held by that new seat: they cannot sit
// in a second room at the same time.
func TestIsPlayerInActiveRoom_SeatRetakenAfterWithdrawal(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	room, gs, ids := seatWithdrawalTable(t, s)
	if err := s.RecordWithdrawal(ctx, gs.ID, ids[1], 1); err != nil {
		t.Fatalf("RecordWithdrawal: %v", err)
	}
	if err := s.FinishSession(ctx, gs.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	if _, err := s.RemoveWithdrawnSeats(ctx, room.ID, gs.ID); err != nil {
		t.Fatalf("RemoveWithdrawnSeats: %v", err)
	}
	if err := s.UpdateRoomStatus(ctx, room.ID, store.RoomStatusWaiting); err != nil {
		t.Fatalf("UpdateRoomStatus: %v", err)
	}
	if busy(t, s, ids[1]) {
		t.Fatal("the freed player is held before taking a seat again")
	}
	if _, err := s.AddPlayerToRoomNextSeat(ctx, room.ID, ids[1]); err != nil {
		t.Fatalf("AddPlayerToRoomNextSeat: %v", err)
	}
	if !busy(t, s, ids[1]) {
		t.Error("a seat taken again after the withdrawal does not hold the player")
	}
}
