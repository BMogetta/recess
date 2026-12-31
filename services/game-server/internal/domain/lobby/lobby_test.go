package lobby_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

func createPlayer(t *testing.T, s *fakeStore, username string) store.Player {
	t.Helper()
	p, err := s.CreatePlayer(context.Background(), username)
	if err != nil {
		t.Fatalf("createPlayer %s: %v", username, err)
	}
	return p
}

// --- CreateRoom --------------------------------------------------------------

func TestCreateRoom_Success(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")

	view, err := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	if view.Room.GameID != "chess" {
		t.Errorf("expected game_id chess, got %s", view.Room.GameID)
	}
	if view.Room.Status != store.RoomStatusWaiting {
		t.Errorf("expected status waiting, got %s", view.Room.Status)
	}
	if len(view.Players) != 1 {
		t.Errorf("expected 1 player in room, got %d", len(view.Players))
	}
	if view.Players[0].ID != owner.ID {
		t.Errorf("expected owner in seat 0")
	}
}

func TestCreateRoom_UnknownGame(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")

	_, err := svc.CreateRoom(context.Background(), "unknown_game", owner.ID, nil)
	if err != lobby.ErrGameNotFound {
		t.Errorf("expected ErrGameNotFound, got %v", err)
	}
}

// --- JoinRoom ----------------------------------------------------------------

func TestJoinRoom_Success(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)

	joined, err := svc.JoinRoom(context.Background(), view.Room.Code, guest.ID)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}

	if len(joined.Players) != 2 {
		t.Errorf("expected 2 players, got %d", len(joined.Players))
	}
}

func TestJoinRoom_NotFound(t *testing.T) {
	svc, _ := newTestService()

	_, err := svc.JoinRoom(context.Background(), "ZZZZZZ", uuid.New())
	if err != lobby.ErrRoomNotFound {
		t.Errorf("expected ErrRoomNotFound, got %v", err)
	}
}

func TestJoinRoom_Full(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	extra := createPlayer(t, s, "carol")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(context.Background(), view.Room.Code, guest.ID)

	_, err := svc.JoinRoom(context.Background(), view.Room.Code, extra.ID)
	if err != lobby.ErrRoomFull {
		t.Errorf("expected ErrRoomFull, got %v", err)
	}
}

func TestJoinRoom_AlreadyInRoom(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)

	_, err := svc.JoinRoom(context.Background(), view.Room.Code, owner.ID)
	if err != lobby.ErrPlayerBusy {
		t.Errorf("expected ErrPlayerBusy, got %v", err)
	}
}

// --- LeaveRoom ---------------------------------------------------------------

func TestLeaveRoom_Success(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(context.Background(), view.Room.Code, guest.ID)

	if _, err := svc.LeaveRoom(context.Background(), view.Room.ID, guest.ID); err != nil {
		t.Fatalf("LeaveRoom: %v", err)
	}

	updated, _ := svc.GetRoom(context.Background(), view.Room.ID)
	if len(updated.Players) != 1 {
		t.Errorf("expected 1 player after leave, got %d", len(updated.Players))
	}
}

// --- StartGame ---------------------------------------------------------------

func TestStartGame_Success(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(context.Background(), view.Room.Code, guest.ID)

	session, err := svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}

	if session.GameID != "chess" {
		t.Errorf("expected game_id chess, got %s", session.GameID)
	}

	updated, _ := svc.GetRoom(context.Background(), view.Room.ID)
	if updated.Room.Status != store.RoomStatusInProgress {
		t.Errorf("expected status in_progress, got %s", updated.Room.Status)
	}
}

func TestStartGame_NotOwner(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(context.Background(), view.Room.Code, guest.ID)

	_, err := svc.StartGame(context.Background(), view.Room.ID, guest.ID, store.SessionModeCasual)
	if err != lobby.ErrNotOwner {
		t.Errorf("expected ErrNotOwner, got %v", err)
	}
}

func TestStartGame_NotEnoughPlayers(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)

	_, err := svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != lobby.ErrNotEnoughPlayer {
		t.Errorf("expected ErrNotEnoughPlayer, got %v", err)
	}
}

func TestStartGame_AlreadyStarted(t *testing.T) {
	svc, s := newTestService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, _ := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(context.Background(), view.Room.Code, guest.ID)
	_, _ = svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeCasual)

	_, err := svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeCasual)
	if !errors.Is(err, lobby.ErrGameAlreadyStarted) {
		t.Errorf("expected ErrGameAlreadyStarted, got %v", err)
	}
	if !errors.Is(err, lobby.ErrRoomNotWaiting) {
		t.Errorf("ErrGameAlreadyStarted should still match ErrRoomNotWaiting, got %v", err)
	}
}

// --- StartRematch ------------------------------------------------------------

// finishFirstGame plays out a room's first game: started, finished with a
// result, and the room back to waiting as the rematch claim leaves it.
func finishFirstGame(t *testing.T, svc *lobby.Service, s *fakeStore, roomID, ownerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	first, err := svc.StartGame(ctx, roomID, ownerID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	if err := s.FinishSession(ctx, first.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{SessionID: first.ID, GameID: "chess", IsDraw: true}); err != nil {
		t.Fatalf("CreateGameResult: %v", err)
	}
	if err := s.UpdateRoomStatus(ctx, roomID, store.RoomStatusWaiting); err != nil {
		t.Fatalf("UpdateRoomStatus: %v", err)
	}
}

// StartRematch acts for the room, so it starts the next game with no
// requester and no owner check.
func TestStartRematch_StartsNextGame(t *testing.T) {
	svc, s := newTestService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	view, _ := svc.CreateRoom(ctx, "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(ctx, view.Room.Code, guest.ID)
	finishFirstGame(t, svc, s, view.Room.ID, owner.ID)

	session, err := svc.StartRematch(ctx, view.Room.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartRematch: %v", err)
	}
	if session.Mode != store.SessionModeCasual {
		t.Errorf("expected a casual session, got %s", session.Mode)
	}
	updated, _ := svc.GetRoom(ctx, view.Room.ID)
	if updated.Room.Status != store.RoomStatusInProgress {
		t.Errorf("expected status in_progress, got %s", updated.Room.Status)
	}
}

// StartRematch never starts a room's first game: that stays owner-only.
func TestStartRematch_RefusesFirstGame(t *testing.T) {
	svc, s := newTestService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	view, _ := svc.CreateRoom(ctx, "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(ctx, view.Room.Code, guest.ID)

	if _, err := svc.StartRematch(ctx, view.Room.ID, store.SessionModeCasual); err != lobby.ErrNotRematch {
		t.Fatalf("expected ErrNotRematch, got %v", err)
	}
	updated, _ := svc.GetRoom(ctx, view.Room.ID)
	if updated.Room.Status != store.RoomStatusWaiting {
		t.Errorf("expected the room to stay waiting, got %s", updated.Room.Status)
	}
}

// Ranked matches go back through matchmaking, never a same-room rematch.
func TestStartRematch_RefusesRanked(t *testing.T) {
	svc, s := newTestService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	view, _ := svc.CreateRoom(ctx, "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(ctx, view.Room.Code, guest.ID)
	finishFirstGame(t, svc, s, view.Room.ID, owner.ID)

	if _, err := svc.StartRematch(ctx, view.Room.ID, store.SessionModeRanked); err != lobby.ErrNotRematch {
		t.Fatalf("expected ErrNotRematch, got %v", err)
	}
}

// A room that already started its rematch is not started again.
func TestStartRematch_RoomNotWaiting(t *testing.T) {
	svc, s := newTestService()
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	view, _ := svc.CreateRoom(ctx, "chess", owner.ID, nil)
	_, _ = svc.JoinRoom(ctx, view.Room.Code, guest.ID)
	finishFirstGame(t, svc, s, view.Room.ID, owner.ID)
	if _, err := svc.StartRematch(ctx, view.Room.ID, store.SessionModeCasual); err != nil {
		t.Fatalf("StartRematch: %v", err)
	}

	if _, err := svc.StartRematch(ctx, view.Room.ID, store.SessionModeCasual); !errors.Is(err, lobby.ErrGameAlreadyStarted) {
		t.Fatalf("expected ErrGameAlreadyStarted, got %v", err)
	}
}
