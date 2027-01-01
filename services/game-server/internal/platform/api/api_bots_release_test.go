package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
)

// A bot added to a room is held in memory until the room closes: when the
// last human leaves, the room closes and its bots are released.
func TestLeaveRoom_ClosingRoomReleasesItsBots(t *testing.T) {
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	rt := runtime.New(s, reg, nil, nil, nil)
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, nil, nil, nil)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	addResp := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{"profile": "easy"})
	if addResp.Code != http.StatusCreated {
		t.Fatalf("add bot: %d %s", addResp.Code, addResp.Body.String())
	}
	var botPlayer store.Player
	_ = json.NewDecoder(addResp.Body).Decode(&botPlayer)
	if !rt.BotLoaded(botPlayer.ID) {
		t.Fatal("the added bot is not held in memory")
	}

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/leave", owner.ID, "player", map[string]string{})
	if w.Code != http.StatusNoContent {
		t.Fatalf("leave: %d %s", w.Code, w.Body.String())
	}
	if rt.BotLoaded(botPlayer.ID) {
		t.Fatal("the closed room's bot is still held in memory")
	}
}
