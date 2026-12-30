package lobby_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// settingsGame records the settings InitWithSettings receives and exposes a
// "length" lobby setting so UpdateRoomSetting accepts it.
type settingsGame struct {
	stubGame
	initCalls int
}

func (g *settingsGame) LobbySettings() []engine.LobbySetting {
	return []engine.LobbySetting{{
		Key:     "length",
		Type:    engine.SettingTypeSelect,
		Default: "long",
		Options: []engine.SettingOption{{Value: "long"}, {Value: "short"}},
	}}
}

func (g *settingsGame) Init(players []engine.Player) (engine.GameState, error) {
	g.initCalls++
	return g.stubGame.Init(players)
}

func (g *settingsGame) InitWithSettings(players []engine.Player, settings map[string]string) (engine.GameState, error) {
	return engine.GameState{
		CurrentPlayerID: players[0].ID,
		Data:            map[string]any{"length": settings["length"]},
	}, nil
}

func TestStartGame_PassesRoomSettingsToSettingsInitializer(t *testing.T) {
	s := newFakeStore()
	game := &settingsGame{stubGame: stubGame{id: "sized", minPlayers: 2, maxPlayers: 2}}
	svc := lobby.New(s, newFakeRegistry(game))
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")

	view, err := svc.CreateRoom(context.Background(), "sized", owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if _, err := svc.JoinRoom(context.Background(), view.Room.Code, guest.ID); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	if err := svc.UpdateRoomSetting(context.Background(), view.Room.ID, owner.ID, "length", "short"); err != nil {
		t.Fatalf("UpdateRoomSetting: %v", err)
	}

	session, err := svc.StartGame(context.Background(), view.Room.ID, owner.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if got := state.Data["length"]; got != "short" {
		t.Errorf("InitWithSettings got length %v, want short", got)
	}
	if game.initCalls != 0 {
		t.Errorf("Init called %d times, want 0 when InitWithSettings exists", game.initCalls)
	}
}
