package lobby_test

import (
	"context"
	"errors"
	"testing"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil/sologame"
)

func newSoloService() (*lobby.Service, *fakeStore) {
	s := newFakeStore()
	reg := newFakeRegistry(
		&stubGame{id: "chess", minPlayers: 2, maxPlayers: 2},
		sologame.Game{},
	)
	return lobby.New(s, reg), s
}

func TestCreateSoloRoom_OneSeatPrivateNoSpectators(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")

	view, err := svc.CreateSoloRoom(ctx, sologame.ID, owner.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	if view.Room.MaxPlayers != 1 {
		t.Errorf("max_players = %d, want 1", view.Room.MaxPlayers)
	}
	if view.Settings["room_visibility"] != "private" {
		t.Errorf("room_visibility = %q, want private", view.Settings["room_visibility"])
	}
	if view.Settings["allow_spectators"] != "no" {
		t.Errorf("allow_spectators = %q, want no", view.Settings["allow_spectators"])
	}
	if len(view.Players) != 1 || view.Players[0].ID != owner.ID {
		t.Fatalf("players = %+v, want the owner alone", view.Players)
	}

	// The owner may still open the room to spectators.
	if err := svc.UpdateRoomSetting(ctx, view.Room.ID, owner.ID, "allow_spectators", "yes"); err != nil {
		t.Errorf("UpdateRoomSetting allow_spectators: %v", err)
	}
}

func TestCreateSoloRoom_GameWithoutSoloRefused(t *testing.T) {
	svc, s := newSoloService()
	owner := createPlayer(t, s, "alice")

	_, err := svc.CreateSoloRoom(context.Background(), "chess", owner.ID)
	if !errors.Is(err, lobby.ErrSoloNotSupported) {
		t.Fatalf("CreateSoloRoom chess = %v, want ErrSoloNotSupported", err)
	}
	if len(s.Rooms) != 0 {
		t.Errorf("a room was created: %d rooms", len(s.Rooms))
	}
}

func TestSoloRoom_JoinFailsAsFull(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, err := svc.CreateSoloRoom(ctx, sologame.ID, owner.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	if _, err := svc.JoinRoom(ctx, view.Room.Code, guest.ID); !errors.Is(err, lobby.ErrRoomFull) {
		t.Fatalf("JoinRoom = %v, want ErrRoomFull", err)
	}
}

func TestSoloRoom_NotInOpenRoomsList(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	alice := createPlayer(t, s, "alice")
	bob := createPlayer(t, s, "bob")

	if _, err := svc.CreateSoloRoom(ctx, sologame.ID, alice.ID); err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	table, err := svc.CreateRoom(ctx, sologame.ID, bob.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	views, total, err := svc.ListWaitingRooms(ctx, 20, 0)
	if err != nil {
		t.Fatalf("ListWaitingRooms: %v", err)
	}
	if total != 1 || len(views) != 1 || views[0].Room.ID != table.Room.ID {
		t.Fatalf("listed %d of %d rooms, want only the table %s: %+v", len(views), total, table.Room.ID, views)
	}
}

func TestStartGame_SoloRoomStartsSoloSession(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")

	view, err := svc.CreateSoloRoom(ctx, sologame.ID, owner.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	session, err := svc.StartGame(ctx, view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	if !session.Solo {
		t.Error("session is not marked solo")
	}
	if session.TurnTimeoutSecs != nil {
		t.Errorf("turn_timeout_secs = %d, want none", *session.TurnTimeoutSecs)
	}
	if session.Mode != store.SessionModeCasual {
		t.Errorf("mode = %s, want casual", session.Mode)
	}
	room, _ := svc.GetRoom(ctx, view.Room.ID)
	if room.Room.Status != store.RoomStatusInProgress {
		t.Errorf("room status = %s, want in_progress", room.Room.Status)
	}
}

func TestStartGame_SoloRankedRefused(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")

	view, err := svc.CreateSoloRoom(ctx, sologame.ID, owner.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	if _, err := svc.StartGame(ctx, view.Room.ID, owner.ID, store.SessionModeRanked); !errors.Is(err, lobby.ErrSoloRanked) {
		t.Fatalf("StartGame ranked = %v, want ErrSoloRanked", err)
	}
	room, _ := svc.GetRoom(ctx, view.Room.ID)
	if room.Room.Status != store.RoomStatusWaiting {
		t.Errorf("room status = %s, want waiting", room.Room.Status)
	}
	if len(s.Sessions) != 0 {
		t.Errorf("%d sessions created, want none", len(s.Sessions))
	}
}

// A table of a solo-capable game still needs the game's minimum: one player
// alone starts only from a solo room.
func TestStartGame_TableOfSoloGameNeedsMinimum(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, err := svc.CreateRoom(ctx, sologame.ID, owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if _, err := svc.StartGame(ctx, view.Room.ID, owner.ID, store.SessionModeCasual); !errors.Is(err, lobby.ErrNotEnoughPlayer) {
		t.Fatalf("StartGame alone at a table = %v, want ErrNotEnoughPlayer", err)
	}

	if _, err := svc.JoinRoom(ctx, view.Room.Code, guest.ID); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	session, err := svc.StartGame(ctx, view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame table: %v", err)
	}
	if session.Solo {
		t.Error("a table session is marked solo")
	}
	if session.TurnTimeoutSecs == nil {
		t.Error("a table session has no turn timeout")
	}
}

// A rematch in a solo room is a new solo session, started by the owner.
func TestStartGame_SoloRematchIsSolo(t *testing.T) {
	svc, s := newSoloService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")

	view, err := svc.CreateSoloRoom(ctx, sologame.ID, owner.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	first, err := svc.StartGame(ctx, view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	if err := s.FinishSession(ctx, first.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{
		SessionID: first.ID, GameID: sologame.ID, EndedBy: store.EndedByNormal,
		Players: []store.GameResultPlayer{{PlayerID: owner.ID, Outcome: store.OutcomeCooperative}},
		Team:    &store.TeamResult{Outcome: "completed", Score: 4, MaxScore: 6},
	}); err != nil {
		t.Fatalf("CreateGameResult: %v", err)
	}
	if err := s.UpdateRoomStatus(ctx, view.Room.ID, store.RoomStatusWaiting); err != nil {
		t.Fatalf("UpdateRoomStatus: %v", err)
	}

	second, err := svc.StartGame(ctx, view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("rematch StartGame: %v", err)
	}
	if !second.Solo || second.ID == first.ID {
		t.Errorf("rematch session = %+v, want a new solo session", second)
	}
}
