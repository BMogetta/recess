package lobby_test

import (
	"context"
	"errors"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// coopStub is a cooperative stubGame.
type coopStub struct{ stubGame }

func (g *coopStub) AbandonedResult(engine.GameState) engine.TeamResult {
	return engine.TeamResult{Outcome: engine.TeamDefeat, MaxScore: 25}
}

func newCoopService() (*lobby.Service, *fakeStore) {
	s := newFakeStore()
	reg := newFakeRegistry(
		&stubGame{id: "chess", minPlayers: 2, maxPlayers: 2},
		&coopStub{stubGame{id: "coop", minPlayers: 2, maxPlayers: 5}},
	)
	return lobby.New(s, reg), s
}

func TestStartGame_CooperativeRankedRefused(t *testing.T) {
	svc, s := newCoopService()
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	view, err := svc.CreateRoom(context.Background(), "coop", owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if _, err := svc.JoinRoom(context.Background(), view.Room.Code, guest.ID); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}

	_, err = svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeRanked)
	if !errors.Is(err, lobby.ErrCooperativeRanked) {
		t.Fatalf("StartGame ranked = %v, want ErrCooperativeRanked", err)
	}
	room, _ := svc.GetRoom(context.Background(), view.Room.ID)
	if room.Room.Status != store.RoomStatusWaiting {
		t.Errorf("room status = %s, want waiting", room.Room.Status)
	}

	if _, err := svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeCasual); err != nil {
		t.Fatalf("StartGame casual: %v", err)
	}
}

func TestCheckRankable(t *testing.T) {
	svc, _ := newCoopService()
	if err := svc.CheckRankable("chess"); err != nil {
		t.Errorf("chess: %v", err)
	}
	if err := svc.CheckRankable("coop"); !errors.Is(err, lobby.ErrCooperativeRanked) {
		t.Errorf("coop: %v, want ErrCooperativeRanked", err)
	}
	if err := svc.CheckRankable("nope"); !errors.Is(err, lobby.ErrGameNotFound) {
		t.Errorf("unknown: %v, want ErrGameNotFound", err)
	}
}
