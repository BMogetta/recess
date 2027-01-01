package lobby_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

func withdrawnByID(view lobby.RoomView) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, p := range view.Players {
		out[p.ID] = p.Withdrawn
	}
	return out
}

// The room view marks a player who withdrew from the running session, and
// keeps marking them once that session finished.
func TestGetRoom_MarksWithdrawnPlayers(t *testing.T) {
	svc, s := newTestService()
	ctx := context.Background()
	a, _ := s.CreatePlayer(ctx, "wa")
	b, _ := s.CreatePlayer(ctx, "wb")
	created, err := svc.CreateRoom(ctx, "chess", a.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	roomID := created.Room.ID
	_ = s.AddPlayerToRoom(ctx, roomID, b.ID, 1)
	_ = s.UpdateRoomStatus(ctx, roomID, store.RoomStatusInProgress)
	gs, _ := s.CreateGameSession(ctx, roomID, "chess", []byte(`{}`), nil, store.SessionModeCasual)
	_ = s.RecordWithdrawal(ctx, gs.ID, a.ID, 1)

	view, err := svc.GetRoom(ctx, roomID)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if got := withdrawnByID(view); !got[a.ID] || got[b.ID] {
		t.Errorf("running session: withdrawn = %v, want only %s", got, a.ID)
	}

	_ = s.FinishSession(ctx, gs.ID)
	_ = s.UpdateRoomStatus(ctx, roomID, store.RoomStatusFinished)
	view, err = svc.GetRoom(ctx, roomID)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if got := withdrawnByID(view); !got[a.ID] || got[b.ID] {
		t.Errorf("finished session: withdrawn = %v, want only %s", got, a.ID)
	}
}

// A room whose seats have a gap (seat 0 freed) still starts: the players
// are numbered by position.
func TestStartGame_SeatGap(t *testing.T) {
	svc, s := newTestService()
	ctx := context.Background()
	a, _ := s.CreatePlayer(ctx, "ga")
	b, _ := s.CreatePlayer(ctx, "gb")
	room, _ := s.CreateRoom(ctx, store.CreateRoomParams{Code: "GAP001", GameID: "chess", OwnerID: a.ID, MaxPlayers: 3})
	_ = s.AddPlayerToRoom(ctx, room.ID, a.ID, 1)
	_ = s.AddPlayerToRoom(ctx, room.ID, b.ID, 2)

	if _, err := svc.StartGame(ctx, room.ID, a.ID, store.SessionModeCasual); err != nil {
		t.Fatalf("StartGame with a seat gap: %v", err)
	}
}
