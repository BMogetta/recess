package runtime_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
)

// roomWithBot seeds a two-seat session of game in a new room, with a human
// in seat 0 on the move and a bot in seat 1 registered for the room.
func roomWithBot(t *testing.T, fs *testutil.FakeStore, svc *runtime.Service, game engine.Game) (store.GameSession, uuid.UUID, uuid.UUID) {
	t.Helper()
	human, botID := uuid.New(), uuid.New()
	state, _ := game.Init([]engine.Player{{ID: engine.PlayerID(human.String())}, {ID: engine.PlayerID(botID.String())}})
	stateJSON, _ := json.Marshal(state)
	gs, err := fs.CreateGameSession(context.Background(), uuid.New(), game.ID(), stateJSON, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatal(err)
	}
	fs.RoomPlayers[gs.RoomID] = []store.RoomPlayer{{PlayerID: human, Seat: 0}, {PlayerID: botID, Seat: 1}}
	svc.RegisterRoomBot(&bot.BotPlayer{ID: botID}, gs.RoomID)
	return gs, human, botID
}

// When a room's game ends, its bots leave game-server's memory; bots of
// other rooms stay.
func TestRoomBotsReleasedWhenTheRoomFinishes(t *testing.T) {
	t.Run("final move", func(t *testing.T) {
		fs := testutil.NewFakeStore()
		game := &winningGame{winner: engine.PlayerID(uuid.NewString())}
		svc := runtime.New(fs, &fakeRegistry{game}, nil, nil, nil)
		gs, human, botID := roomWithBot(t, fs, svc, game)
		_, _, otherBot := roomWithBot(t, fs, svc, game)

		if _, err := svc.ApplyMove(context.Background(), gs.ID, human, map[string]any{}); err != nil {
			t.Fatal(err)
		}
		if svc.BotLoaded(botID) {
			t.Error("the finished room's bot is still registered")
		}
		if !svc.BotLoaded(otherBot) {
			t.Error("a bot of another room was released")
		}
	})

	t.Run("surrender", func(t *testing.T) {
		fs := testutil.NewFakeStore()
		game := &stubGame{}
		svc := runtime.New(fs, &fakeRegistry{game}, nil, nil, nil)
		gs, human, botID := roomWithBot(t, fs, svc, game)

		if _, err := svc.Surrender(context.Background(), gs.ID, human); err != nil {
			t.Fatal(err)
		}
		if svc.BotLoaded(botID) {
			t.Error("the surrendered room's bot is still registered")
		}
	})

	t.Run("ready timeout", func(t *testing.T) {
		fs := testutil.NewFakeStore()
		game := &stubGame{}
		reg := &fakeRegistry{game}
		svc := runtime.New(fs, reg, nil, nil, nil)
		timer := &noopTimer{}
		svc.SetTimer(timer)
		h := runtime.NewTimerHandlers(svc, ws.NewHub(), fs, nil, timer, reg)
		gs, _, botID := roomWithBot(t, fs, svc, game)

		if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
			t.Fatal(err)
		}
		if fs.Sessions[gs.ID].FinishedAt == nil {
			t.Fatal("the ready timeout did not end the session")
		}
		if svc.BotLoaded(botID) {
			t.Error("the timed-out room's bot is still registered")
		}
	})
}
