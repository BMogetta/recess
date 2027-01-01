package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
)

// newWithdrawRouter serves Root Access (a game players can leave while the
// others play on) next to the two-player stub.
func newWithdrawRouter(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &rootaccess.RootAccess{})
	return api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, nil, nil), s
}

// seedRootAccessRoom seats the players (a bot where bots says so) at a Root
// Access room whose game runs, everyone ready, and returns the session id.
func seedRootAccessRoom(t *testing.T, s *fakeStore, bots []bool) (store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	ids := make([]uuid.UUID, len(bots))
	for i, isBot := range bots {
		var p store.Player
		if isBot {
			p, _ = s.CreateBotPlayer(ctx, "bot:easy:"+uuid.NewString()[:6], "easy")
		} else {
			p, _ = s.CreatePlayer(ctx, "wd_"+uuid.NewString()[:6])
		}
		ids[i] = p.ID
	}
	room, _ := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "rootaccess", OwnerID: ids[0], MaxPlayers: len(ids),
	})
	players := make([]engine.Player, len(ids))
	for i, id := range ids {
		_ = s.AddPlayerToRoom(ctx, room.ID, id, i)
		players[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	_ = s.UpdateRoomStatus(ctx, room.ID, store.RoomStatusInProgress)
	state, err := (&rootaccess.RootAccess{}).Init(players)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	raw, _ := json.Marshal(state)
	gs, _ := s.CreateGameSession(ctx, room.ID, "rootaccess", raw, nil, store.SessionModeCasual)
	for _, id := range ids {
		gs.ReadyPlayers = append(gs.ReadyPlayers, id.String())
	}
	s.Sessions[gs.ID] = gs
	return gs, ids
}

// A player who surrenders a game that other humans play on can create a
// room right away, and the room they left shows them as withdrawn, so the
// client opens it for them as a spectator and not as their game.
func TestSurrenderThenCreateRoom_HumansLeft(t *testing.T) {
	router, s := newWithdrawRouter(t)
	gs, ids := seedRootAccessRoom(t, s, []bool{false, false, true})
	leaver := ids[1]

	w := postJSONAs(t, router, "/api/v1/sessions/"+gs.ID.String()+"/surrender", leaver, "player", map[string]any{})
	requireStatus(t, w, http.StatusOK, "surrender")
	var ack struct {
		IsOver bool `json:"is_over"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &ack)
	if ack.IsOver {
		t.Fatal("the game ended while a human still plays")
	}

	w = getJSON(t, router, "/api/v1/rooms/"+gs.RoomID.String(), leaver)
	requireStatus(t, w, http.StatusOK, "get room")
	var view struct {
		ActiveSessionID string `json:"active_session_id"`
		Players         []struct {
			ID        string `json:"id"`
			Withdrawn bool   `json:"withdrawn"`
		} `json:"players"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if view.ActiveSessionID != gs.ID.String() {
		t.Errorf("active_session_id = %q, want the running game", view.ActiveSessionID)
	}
	for _, p := range view.Players {
		if want := p.ID == leaver.String(); p.Withdrawn != want {
			t.Errorf("player %s withdrawn = %v, want %v", p.ID, p.Withdrawn, want)
		}
	}

	w = postJSONAs(t, router, "/api/v1/rooms", leaver, "player", map[string]string{"game_id": "chess"})
	requireStatus(t, w, http.StatusCreated, "create a room after surrendering")

	// A player still at the table stays held by it.
	w = postJSONAs(t, router, "/api/v1/rooms", ids[0], "player", map[string]string{"game_id": "chess"})
	requireStatus(t, w, http.StatusConflict, "create a room while playing")
}

// The only human surrendering ends the session with the bots, and frees them
// to create another room.
func TestSurrenderThenCreateRoom_OnlyBotsLeft(t *testing.T) {
	router, s := newWithdrawRouter(t)
	gs, ids := seedRootAccessRoom(t, s, []bool{false, true, true, true})

	w := postJSONAs(t, router, "/api/v1/sessions/"+gs.ID.String()+"/surrender", ids[0], "player", map[string]any{})
	requireStatus(t, w, http.StatusOK, "surrender")
	var ack struct {
		IsOver bool `json:"is_over"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &ack)
	if !ack.IsOver {
		t.Fatal("the bots play on alone")
	}
	if got := s.Rooms[gs.RoomID].Status; got != store.RoomStatusFinished {
		t.Errorf("room status = %s, want finished", got)
	}

	w = postJSONAs(t, router, "/api/v1/rooms", ids[0], "player", map[string]string{"game_id": "chess"})
	requireStatus(t, w, http.StatusCreated, "create a room after surrendering")
}

// After the owner in seat 0 withdrew, the rematch claim frees that seat and
// the next game starts with the players left, numbered by position: seat 1
// of the new table is the second player left (a gap in the stored seats
// used to crash the start).
func TestRematchAfterWithdrawal_StartsWithPlayersLeft(t *testing.T) {
	router, s := newWithdrawRouter(t)
	ctx := context.Background()
	gs, ids := seedRootAccessRoom(t, s, []bool{false, false, false})

	w := postJSONAs(t, router, "/api/v1/sessions/"+gs.ID.String()+"/surrender", ids[0], "player", map[string]any{})
	requireStatus(t, w, http.StatusOK, "surrender")
	// The two left finish the game.
	_ = s.FinishSession(ctx, gs.ID)
	_ = s.UpdateRoomStatus(ctx, gs.RoomID, store.RoomStatusFinished)
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{SessionID: gs.ID, GameID: "rootaccess", WinnerID: &ids[1]}); err != nil {
		t.Fatal(err)
	}
	_ = s.SetRoomSetting(ctx, gs.RoomID, "rematch_first_mover_policy", "fixed")
	_ = s.SetRoomSetting(ctx, gs.RoomID, "first_mover_seat", "1")

	// The finished room still shows the leaver as withdrawn, not seated.
	w = getJSON(t, router, "/api/v1/rooms/"+gs.RoomID.String(), ids[0])
	requireStatus(t, w, http.StatusOK, "get finished room")
	var view struct {
		Players []struct {
			ID        string `json:"id"`
			Withdrawn bool   `json:"withdrawn"`
		} `json:"players"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	for _, p := range view.Players {
		if want := p.ID == ids[0].String(); p.Withdrawn != want {
			t.Errorf("finished room: player %s withdrawn = %v, want %v", p.ID, p.Withdrawn, want)
		}
	}

	path := "/api/v1/sessions/" + gs.ID.String() + "/rematch"
	if w := postJSONAs(t, router, path, ids[0], "player", map[string]any{}); w.Code < 400 {
		t.Errorf("leaver's rematch vote: %d %s, want refused", w.Code, w.Body.String())
	}
	requireStatus(t, postJSONAs(t, router, path, ids[1], "player", map[string]any{}), http.StatusOK, "first vote")
	requireStatus(t, postJSONAs(t, router, path, ids[2], "player", map[string]any{}), http.StatusOK, "last vote")

	next, err := s.GetActiveSessionByRoom(ctx, gs.RoomID)
	if err != nil {
		t.Fatalf("no rematch session: %v", err)
	}
	var state engine.GameState
	_ = json.Unmarshal(next.State, &state)
	if state.CurrentPlayerID != engine.PlayerID(ids[2].String()) {
		t.Errorf("first mover = %s, want the player at position 1 (%s)", state.CurrentPlayerID, ids[2])
	}
	if room := s.Rooms[gs.RoomID]; room.OwnerID != ids[1] || room.Status != store.RoomStatusInProgress {
		t.Errorf("room owner=%s status=%s, want %s and in_progress", room.OwnerID, room.Status, ids[1])
	}
	if busy, _ := s.IsPlayerInActiveRoom(ctx, ids[0]); busy {
		t.Error("the rematch pulled the player who left back into the room")
	}
	// The stored seats are renumbered too, so the room view and the fixed
	// first mover setting read the same order as the engine.
	seats := map[int]string{}
	for _, p := range s.RoomPlayers[gs.RoomID] {
		seats[p.Seat] = p.PlayerID.String()
	}
	if seats[0] != ids[1].String() || seats[1] != ids[2].String() || len(seats) != 2 {
		t.Errorf("stored seats = %v, want 0:%s 1:%s", seats, ids[1], ids[2])
	}
}
