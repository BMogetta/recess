package lobby_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// rankedRoom creates a ranked room with two seated players, as
// CreateRankedRoom does for match-service.
func rankedRoom(t *testing.T, svc *lobby.Service, s *fakeStore) (owner store.Player, roomID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	owner = createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	view, err := svc.CreateRankedRoom(ctx, "chess", owner.ID)
	if err != nil {
		t.Fatalf("CreateRankedRoom: %v", err)
	}
	if err := s.AddPlayerToRoom(ctx, view.Room.ID, guest.ID, 1); err != nil {
		t.Fatalf("AddPlayerToRoom: %v", err)
	}
	return owner, view.Room.ID
}

func TestCreateRankedRoom_MarkedRankedAtCreation(t *testing.T) {
	svc, s := newTestService()
	_, roomID := rankedRoom(t, svc, s)

	settings, _ := s.GetRoomSettings(context.Background(), roomID)
	if settings[store.RankedRoomSetting] != string(store.SessionModeRanked) {
		t.Errorf("%s = %q, want ranked", store.RankedRoomSetting, settings[store.RankedRoomSetting])
	}
}

// The owner's Start (casual) of a ranked room is refused and creates nothing.
func TestStartGame_RankedRoomRefusesCasualStart(t *testing.T) {
	svc, s := newTestService()
	owner, roomID := rankedRoom(t, svc, s)
	ctx := context.Background()

	_, err := svc.StartGame(ctx, roomID, owner.ID, store.SessionModeCasual)
	if !errors.Is(err, lobby.ErrRankedRoom) {
		t.Fatalf("StartGame casual = %v, want ErrRankedRoom", err)
	}
	if len(s.Sessions) != 0 {
		t.Errorf("%d sessions created, want none", len(s.Sessions))
	}
	room, _ := s.GetRoom(ctx, roomID)
	if room.Status != store.RoomStatusWaiting {
		t.Errorf("room status = %s, want waiting", room.Status)
	}
}

// match-service's ranked start (gRPC StartSession calls StartGame with the
// ranked mode and the owner's id) still starts a ranked room.
func TestStartGame_RankedRoomStartsRanked(t *testing.T) {
	svc, s := newTestService()
	owner, roomID := rankedRoom(t, svc, s)

	session, err := svc.StartGame(context.Background(), roomID, owner.ID, store.SessionModeRanked)
	if err != nil {
		t.Fatalf("StartGame ranked: %v", err)
	}
	if session.Mode != store.SessionModeRanked {
		t.Errorf("mode = %s, want ranked", session.Mode)
	}
}

// The rematch auto-start never starts a ranked room either.
func TestStartRematch_RankedRoomRefused(t *testing.T) {
	svc, s := newTestService()
	_, roomID := rankedRoom(t, svc, s)

	_, err := svc.StartRematch(context.Background(), roomID, store.SessionModeCasual)
	if !errors.Is(err, lobby.ErrRankedRoom) {
		t.Fatalf("StartRematch = %v, want ErrRankedRoom", err)
	}
	if len(s.Sessions) != 0 {
		t.Errorf("%d sessions created, want none", len(s.Sessions))
	}
}

// Ranked rooms never show in the open rooms list or its count.
func TestListWaitingRooms_ExcludesRankedRooms(t *testing.T) {
	svc, s := newTestService()
	rankedRoom(t, svc, s)
	host := createPlayer(t, s, "carol")
	open, err := svc.CreateRoom(context.Background(), "chess", host.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	rooms, total, err := svc.ListWaitingRooms(context.Background(), 20, 0)
	if err != nil {
		t.Fatalf("ListWaitingRooms: %v", err)
	}
	if total != 1 || len(rooms) != 1 || rooms[0].Room.ID != open.Room.ID {
		t.Fatalf("ListWaitingRooms = %d rooms, total %d, want only the casual room", len(rooms), total)
	}
}
