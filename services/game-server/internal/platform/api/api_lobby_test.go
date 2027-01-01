package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/avatar"
	sharedevents "github.com/recess/shared/events"
	sharedmw "github.com/recess/shared/middleware"
	sharedtestutil "github.com/recess/shared/testutil"
)

// putJSONAs sends a PUT request with a JSON body and injected auth context.
func putJSONAs(t *testing.T, router http.Handler, path string, playerID uuid.UUID, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", role))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// --- GET /api/v1/games -------------------------------------------------------

func TestListGames(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/games")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var games []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&games)
	if len(games) == 0 {
		t.Fatal("expected at least one game")
	}
	for _, g := range games {
		if g["id"] == nil || g["name"] == nil {
			t.Error("expected game to have id and name fields")
		}
		if g["min_players"] == nil || g["max_players"] == nil {
			t.Error("expected game to have min_players and max_players fields")
		}
	}
}

func TestListGames_FlagDisabled_HidesGame(t *testing.T) {
	// handleListGames reads from the global games.All() registry. Other
	// test files (api_bots_test.go) register tictactoe + rootaccess via
	// blank imports, so both end up in the response by default. Turning
	// tictactoe's flag OFF should remove it without affecting rootaccess.
	flags := stubFlags{m: map[string]bool{"game-tictactoe-enabled": false}}
	router, _ := newTestRouterWithFlags(t, flags)

	w := getJSON(t, router, "/api/v1/games")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var games []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&games)

	ids := make(map[string]bool)
	for _, g := range games {
		ids[g["id"].(string)] = true
	}
	if ids["tictactoe"] {
		t.Error("tictactoe should have been filtered out")
	}
	if !ids["rootaccess"] {
		t.Error("rootaccess should still be present (flag defaults to ON)")
	}
}

func TestListGames_AllFlagsDisabled_ReturnsEmpty(t *testing.T) {
	flags := stubFlags{m: map[string]bool{
		"game-tictactoe-enabled":  false,
		"game-rootaccess-enabled": false,
		// Registered by the finished-session redaction tests.
		"game-forgedprovenance-enabled": false,
	}}
	router, _ := newTestRouterWithFlags(t, flags)

	w := getJSON(t, router, "/api/v1/games")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var games []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&games)
	if len(games) != 0 {
		t.Errorf("expected empty list when all games disabled, got %d: %v", len(games), games)
	}
}

func TestCreateRoom_FlagDisabled_Refused(t *testing.T) {
	flags := stubFlags{m: map[string]bool{"game-tictactoe-enabled": false}}
	router, s := newTestRouterWithFlags(t, flags)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	if w.Code != http.StatusNotFound {
		t.Fatalf("disabled game: expected 404, got %d", w.Code)
	}

	router, s = newTestRouterWithFlags(t, stubFlags{m: map[string]bool{"game-tictactoe-enabled": true}})
	owner, _ = s.CreatePlayer(context.Background(), "bob")
	w = postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	if w.Code != http.StatusCreated {
		t.Fatalf("enabled game: expected 201, got %d", w.Code)
	}
}

// Every game in the list says whether it plays solo; no registered game does
// yet, so a solo room is refused with 400.
func TestCreateRoom_SoloForGameWithoutSoloRefused(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := getJSON(t, router, "/api/v1/games")
	var games []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&games)
	for _, g := range games {
		if solo, ok := g["solo"].(bool); !ok || solo {
			t.Errorf("game %v: solo = %v, want false", g["id"], g["solo"])
		}
	}

	w = postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]any{"game_id": "tictactoe", "solo": true})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("solo tictactoe: expected 400, got %d: %s", w.Code, w.Body.String())
	}
	busy, _ := s.IsPlayerInActiveRoom(context.Background(), owner.ID)
	if busy {
		t.Error("a refused solo room left the owner in a room")
	}

	w = postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]any{"game_id": "tictactoe", "solo": false})
	if w.Code != http.StatusCreated {
		t.Fatalf("table tictactoe: expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

// --- GET /api/v1/rooms/{roomID} ----------------------------------------------

func TestGetRoom_Success(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := getJSON(t, router, "/api/v1/rooms/"+view.Room.ID.String(), owner.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var got lobby.RoomView
	_ = json.NewDecoder(w.Body).Decode(&got)
	if got.Room.ID != view.Room.ID {
		t.Errorf("expected room ID %s, got %s", view.Room.ID, got.Room.ID)
	}
}

func TestGetRoom_PlayersCarryAvatars(t *testing.T) {
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{})
	lookups := 0
	svc := lobby.New(s, reg, lobby.WithAvatars(func(_ context.Context, ids []string) (map[string]avatar.Spec, error) {
		lookups++
		out := make(map[string]avatar.Spec, len(ids))
		for _, id := range ids {
			out[id] = avatar.Default(id)
		}
		return out, nil
	}))
	router := api.NewRouter(svc, runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, nil, nil, nil)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "chess"})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	lookups = 0
	w := getJSON(t, router, "/api/v1/rooms/"+view.Room.ID.String(), owner.ID)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var got struct {
		Players []struct {
			ID     string       `json:"id"`
			Avatar *avatar.Spec `json:"avatar"`
		} `json:"players"`
	}
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if lookups != 1 || len(got.Players) != 1 || got.Players[0].Avatar == nil {
		t.Fatalf("want one lookup and the player's avatar, got %d lookups and %+v", lookups, got.Players)
	}
	if !avatar.Equal(*got.Players[0].Avatar, avatar.Default(owner.ID.String())) {
		t.Fatal("wrong avatar in the room response")
	}
}

func TestGetRoom_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/rooms/not-a-uuid")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetRoom_NotFound(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/rooms/"+uuid.New().String())
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// --- POST /api/v1/rooms/join — error cases -----------------------------------

func TestJoinRoom_NotFound(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms/join", player.ID, "player", map[string]string{
		"code": "ZZZZZ1",
	})

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestJoinRoom_RoomFull(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")
	extra, _ := s.CreatePlayer(context.Background(), "carol")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	w := postJSONAs(t, router, "/api/v1/rooms/join", extra.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestJoinRoom_AlreadyInRoom(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/join", owner.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

// --- POST /api/v1/rooms/{roomID}/leave ---------------------------------------

func TestLeaveRoom_Success(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/leave", guest.ID, "player", map[string]string{})

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLeaveRoom_OwnerTransfersOwnership(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/leave", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}

	// Verify ownership transferred.
	room := s.Rooms[view.Room.ID]
	if room.OwnerID != guest.ID {
		t.Errorf("expected new owner to be bob (%s), got %s", guest.ID, room.OwnerID)
	}
}

func TestLeaveRoom_LastPlayerClosesRoom(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/leave", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}

	// Verify room was deleted.
	if _, ok := s.Rooms[view.Room.ID]; ok {
		t.Error("expected room to be deleted after last player leaves")
	}
}

func TestLeaveRoom_InvalidRoomID(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms/not-a-uuid/leave", player.ID, "player", map[string]string{})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestLeaveRoom_NotFound(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms/"+uuid.New().String()+"/leave", player.ID, "player", map[string]string{})

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// --- POST /api/v1/rooms/{roomID}/start — error cases -------------------------

func TestStartGame_InvalidRoomID(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms/not-a-uuid/start", player.ID, "player", map[string]string{})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestStartGame_NotOwner(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", guest.ID, "player", map[string]string{})

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
}

func TestStartGame_NotEnoughPlayers(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// --- PUT /api/v1/rooms/{roomID}/settings/{key} ------------------------------

func TestUpdateRoomSetting_Success(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := putJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/settings/room_visibility", owner.ID, "player", map[string]string{
		"value": "private",
	})

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}

	// Verify setting was updated.
	settings := s.RoomSettings[view.Room.ID]
	if settings["room_visibility"] != "private" {
		t.Errorf("expected room_visibility=private, got %s", settings["room_visibility"])
	}
}

func TestUpdateRoomSetting_NotOwner(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})

	w := putJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/settings/room_visibility", guest.ID, "player", map[string]string{
		"value": "private",
	})

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateRoomSetting_UnknownKey(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := putJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/settings/nonexistent_setting", owner.ID, "player", map[string]string{
		"value": "something",
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateRoomSetting_InvalidValue(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := putJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/settings/room_visibility", owner.ID, "player", map[string]string{
		"value": "invalid_value",
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateRoomSetting_InvalidRoomID(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := putJSONAs(t, router, "/api/v1/rooms/not-a-uuid/settings/room_visibility", player.ID, "player", map[string]string{
		"value": "private",
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

// --- GET /api/v1/players/{playerID}/matches ----------------------------------

func TestListPlayerMatches_Success(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := getJSON(t, router, "/api/v1/players/"+player.ID.String()+"/matches", player.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if _, ok := resp["total"]; !ok {
		t.Error("expected 'total' field in response")
	}
	if _, ok := resp["matches"]; !ok {
		t.Error("expected 'matches' field in response")
	}
}

func TestListPlayerMatches_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/players/not-a-uuid/matches")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListPlayerMatches_WithPagination(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := getJSON(t, router, "/api/v1/players/"+player.ID.String()+"/matches?limit=5&offset=10", player.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

// --- GET /api/v1/sessions/{sessionID} ----------------------------------------

func TestGetSession_Success(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _, sessionID := setupActiveSession(t, router, s)

	w := getJSON(t, router, "/api/v1/sessions/"+sessionID, uuid.MustParse(owner.id))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp["session"] == nil {
		t.Error("expected 'session' field in response")
	}
	if resp["state"] == nil {
		t.Error("expected 'state' field in response")
	}
}

// A finished game with one loser serves the stored loser, so a reload names
// the same player as the live game_over result.
func TestGetSession_FinishedServesLoser(t *testing.T) {
	router, s := newTestRouter(t)
	owner, guest, sessionID := setupActiveSession(t, router, s)
	sid := uuid.MustParse(sessionID)
	loser := uuid.MustParse(guest.id)

	session := s.Sessions[sid]
	finished := session.StartedAt
	session.FinishedAt = &finished
	s.Sessions[sid] = session
	if _, err := s.CreateGameResult(context.Background(), store.CreateGameResultParams{
		SessionID: sid,
		GameID:    session.GameID,
		LoserID:   &loser,
		EndedBy:   store.EndedByNormal,
	}); err != nil {
		t.Fatalf("CreateGameResult: %v", err)
	}

	w := getJSON(t, router, "/api/v1/sessions/"+sessionID, uuid.MustParse(owner.id))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Result map[string]any `json:"result"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Result["loser_id"] != guest.id {
		t.Fatalf("result = %v, want loser_id %s", resp.Result, guest.id)
	}
	if _, ok := resp.Result["winner_id"]; ok {
		t.Fatalf("result = %v, want no winner_id", resp.Result)
	}
}

func TestGetSession_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/sessions/not-a-uuid")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetSession_NotFound(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/sessions/"+uuid.New().String())
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// --- POST /api/v1/sessions/{sessionID}/ready ---------------------------------

func TestPlayerReady_Success(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _, sessionID := setupActiveSession(t, router, s)

	w := postJSONAs(t, router, "/api/v1/sessions/"+sessionID+"/ready", uuid.MustParse(owner.id), "player", nil)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPlayerReady_InvalidSessionID(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/not-a-uuid/ready", player, "player", nil)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestPlayerReady_SessionNotFound(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/"+uuid.New().String()+"/ready", player, "player", nil)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// --- POST /api/v1/sessions/{sessionID}/surrender -----------------------------

func TestSurrender_Success(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _, sessionID := setupActiveSession(t, router, s)

	w := postJSONAs(t, router, "/api/v1/sessions/"+sessionID+"/surrender", uuid.MustParse(owner.id), "player", map[string]string{})

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp["is_over"] != true {
		t.Error("expected is_over=true after surrender")
	}
}

func TestSurrender_InvalidSessionID(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/not-a-uuid/surrender", player, "player", map[string]string{})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestSurrender_SessionNotFound(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/"+uuid.New().String()+"/surrender", player, "player", map[string]string{})

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// --- POST /api/v1/sessions/{sessionID}/rematch -------------------------------

func TestRematch_InvalidSessionID(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/not-a-uuid/rematch", player, "player", map[string]string{})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestRematch_SessionNotFound(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/"+uuid.New().String()+"/rematch", player, "player", map[string]string{})

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestRematch_ForbiddenOnRanked(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()

	owner, _ := s.CreatePlayer(ctx, "alice")
	guest, _ := s.CreatePlayer(ctx, "bob")
	room, _ := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: "RANKED", GameID: "chess", OwnerID: owner.ID, MaxPlayers: 2,
	})
	_ = s.AddPlayerToRoom(ctx, room.ID, owner.ID, 0)
	_ = s.AddPlayerToRoom(ctx, room.ID, guest.ID, 1)

	session, err := s.CreateGameSession(ctx, room.ID, "chess", []byte(`{}`), nil, store.SessionModeRanked)
	if err != nil {
		t.Fatalf("create ranked session: %v", err)
	}
	if err := s.FinishSession(ctx, session.ID); err != nil {
		t.Fatalf("finish session: %v", err)
	}

	w := postJSONAs(t, router, "/api/v1/sessions/"+session.ID.String()+"/rematch", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
}

// rematchRoom seats two players with a finished casual session and leaves
// the room at roomStatus.
func rematchRoom(t *testing.T, s *fakeStore, code string, roomStatus store.RoomStatus) (owner store.Player, room store.Room, session store.GameSession) {
	t.Helper()
	ctx := context.Background()
	owner, _ = s.CreatePlayer(ctx, code+"-owner")
	guest, _ := s.CreatePlayer(ctx, code+"-guest")
	room, _ = s.CreateRoom(ctx, store.CreateRoomParams{
		Code: code, GameID: "tictactoe", OwnerID: owner.ID, MaxPlayers: 2,
	})
	_ = s.AddPlayerToRoom(ctx, room.ID, owner.ID, 0)
	_ = s.AddPlayerToRoom(ctx, room.ID, guest.ID, 1)
	session, err := s.CreateGameSession(ctx, room.ID, "tictactoe", []byte(`{}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := s.FinishSession(ctx, session.ID); err != nil {
		t.Fatalf("finish session: %v", err)
	}
	if err := s.UpdateRoomStatus(ctx, room.ID, roomStatus); err != nil {
		t.Fatalf("update room status: %v", err)
	}
	return owner, room, session
}

// A vote sent between the finish commit and the room being marked finished
// gets a retryable 409, not a 500.
func TestRematch_WhileFinishingIsRetryable(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _, session := rematchRoom(t, s, "FINISHING", store.RoomStatusInProgress)

	w := postJSONAs(t, router, "/api/v1/sessions/"+session.ID.String()+"/rematch", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Retry-After"); got != "1" {
		t.Errorf("expected Retry-After 1, got %q", got)
	}
}

// A vote on an active session is a 409 too, not a 500.
func TestRematch_ActiveSessionIsConflict(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, room, _ := rematchRoom(t, s, "ACTIVE", store.RoomStatusInProgress)
	active, err := s.CreateGameSession(ctx, room.ID, "tictactoe", []byte(`{}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	w := postJSONAs(t, router, "/api/v1/sessions/"+active.ID.String()+"/rematch", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

// A late vote on the previous session once the rematch is running is a 409
// without Retry-After: retrying will not help.
func TestRematch_AfterRematchStartedIsClosed(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, room, finished := rematchRoom(t, s, "STARTED", store.RoomStatusInProgress)
	if _, err := s.CreateGameSession(ctx, room.ID, "tictactoe", []byte(`{}`), nil, store.SessionModeCasual); err != nil {
		t.Fatalf("create rematch session: %v", err)
	}

	w := postJSONAs(t, router, "/api/v1/sessions/"+finished.ID.String()+"/rematch", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Retry-After"); got != "" {
		t.Errorf("expected no Retry-After, got %q", got)
	}
}

// The last vote starts the rematch whoever casts it: a guest voting after
// the owner starts the next session directly instead of sending everyone
// back to the room.
func TestRematch_GuestLastVoteStartsNextSession(t *testing.T) {
	for _, guestLast := range []bool{true, false} {
		name := "owner last"
		if guestLast {
			name = "guest last"
		}
		t.Run(name, func(t *testing.T) {
			router, s := newTestRouter(t)
			ctx := context.Background()
			owner, room, finished := rematchRoom(t, s, "LASTVOTE", store.RoomStatusFinished)
			if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{SessionID: finished.ID, GameID: "tictactoe", IsDraw: true}); err != nil {
				t.Fatalf("create result: %v", err)
			}
			players, _ := s.ListRoomPlayers(ctx, room.ID)
			var guest uuid.UUID
			for _, p := range players {
				if p.PlayerID != owner.ID {
					guest = p.PlayerID
				}
			}
			first, last := owner.ID, guest
			if !guestLast {
				first, last = guest, owner.ID
			}
			path := "/api/v1/sessions/" + finished.ID.String() + "/rematch"

			w := postJSONAs(t, router, path, first, "player", map[string]string{})
			requireStatus(t, w, http.StatusOK, "first vote")
			if _, err := s.GetActiveSessionByRoom(ctx, room.ID); err == nil {
				t.Fatal("the first vote started a session")
			}

			w = postJSONAs(t, router, path, last, "player", map[string]string{})
			requireStatus(t, w, http.StatusOK, "last vote")
			next, err := s.GetActiveSessionByRoom(ctx, room.ID)
			if err != nil {
				t.Fatalf("the last vote started no session: %v", err)
			}
			if next.ID == finished.ID || next.Mode != store.SessionModeCasual {
				t.Errorf("expected a new casual session, got %s (%s)", next.ID, next.Mode)
			}
			if got, _ := s.GetRoom(ctx, room.ID); got.Status != store.RoomStatusInProgress {
				t.Errorf("expected the room in progress, got %s", got.Status)
			}
		})
	}
}

// --- POST /api/v1/sessions/{sessionID}/move ----------------------------------

func TestMove_InvalidSessionID(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/not-a-uuid/move", player, "player", map[string]any{
		"payload": map[string]any{"cell": 0},
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestMove_SessionNotFound(t *testing.T) {
	router, _ := newTestRouter(t)
	player := uuid.New()

	w := postJSONAs(t, router, "/api/v1/sessions/"+uuid.New().String()+"/move", player, "player", map[string]any{
		"payload": map[string]any{"cell": 0},
	})

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// --- DELETE /api/v1/sessions/{sessionID} (force close) -----------------------

func TestForceCloseSession_AsManager(t *testing.T) {
	router, s := newTestRouter(t)
	_, _, sessionID := setupSuspendedSession(t, router, s)

	manager := uuid.New()
	w := forceCloseAs(t, router, sessionID, manager, "manager")

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
}

func TestForceCloseSession_AsOwner(t *testing.T) {
	router, s := newTestRouter(t)
	_, _, sessionID := setupSuspendedSession(t, router, s)

	owner := uuid.New()
	w := forceCloseAs(t, router, sessionID, owner, "owner")

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
}

func TestForceCloseSession_AsPlayerForbidden(t *testing.T) {
	router, s := newTestRouter(t)
	_, _, sessionID := setupSuspendedSession(t, router, s)

	player := uuid.New()
	w := forceCloseAs(t, router, sessionID, player, "player")

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
}

func TestForceCloseSession_SessionNotFound(t *testing.T) {
	router, _ := newTestRouter(t)

	manager := uuid.New()
	w := forceCloseAs(t, router, uuid.New().String(), manager, "manager")

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// A force-closed session must finish its room too: a room left in_progress
// keeps every participant "in an active room", so they could not create or
// join another one.
func TestForceCloseSession_FinishesRoom(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _, sessionID := setupSuspendedSession(t, router, s)
	roomID := s.Sessions[uuid.MustParse(sessionID)].RoomID

	w := forceCloseAs(t, router, sessionID, uuid.New(), "manager")
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
	if got := s.Rooms[roomID].Status; got != store.RoomStatusFinished {
		t.Fatalf("expected room finished, got %s", got)
	}
	busy, err := s.IsPlayerInActiveRoom(context.Background(), uuid.MustParse(owner.id))
	if err != nil || busy {
		t.Fatalf("expected owner free to join another room, busy=%v err=%v", busy, err)
	}
}

func TestForceCloseSession_AlreadyFinished(t *testing.T) {
	router, s := newTestRouter(t)
	_, _, sessionID := setupSuspendedSession(t, router, s)

	if w := forceCloseAs(t, router, sessionID, uuid.New(), "manager"); w.Code != http.StatusNoContent {
		t.Fatalf("first close: expected 204, got %d", w.Code)
	}
	w := forceCloseAs(t, router, sessionID, uuid.New(), "manager")
	if w.Code != http.StatusConflict {
		t.Fatalf("second close: expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

// The close must say why: a missing or blank reason is refused before
// anything changes.
func TestForceCloseSession_RequiresReason(t *testing.T) {
	router, s := newTestRouter(t)
	_, _, sessionID := setupSuspendedSession(t, router, s)
	path := "/api/v1/sessions/" + sessionID

	for name, body := range map[string]any{
		"no body field": map[string]any{},
		"empty":         map[string]any{"reason": ""},
		"blank":         map[string]any{"reason": "   "},
		"too long":      map[string]any{"reason": strings.Repeat("x", 501)},
	} {
		w := deleteJSONBodyAs(t, router, path, uuid.New(), "manager", body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d: %s", name, w.Code, w.Body.String())
		}
	}
	if got := s.Sessions[uuid.MustParse(sessionID)].FinishedAt; got != nil {
		t.Fatal("a refused force-close must leave the session running")
	}
}

// A force-close is an administrative abort: a result with ended_by admin,
// every player aborted and no winner, and one game.session.finished in the
// outbox that consumers read as aborted (not rated, no achievements) and
// that clears match-service's in-session guard.
func TestForceCloseSession_RecordsAdminAbort(t *testing.T) {
	router, s := newTestRouter(t)
	_, _, sessionID := setupActiveSession(t, router, s)
	sid := uuid.MustParse(sessionID)

	actor := uuid.New()
	if w := forceCloseAs(t, router, sessionID, actor, "manager"); w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}

	// The audit:record task commits with the close, carrying actor and reason.
	if len(s.OutboxTasks) != 1 {
		t.Fatalf("expected 1 audit task, got %d", len(s.OutboxTasks))
	}
	var rec sharedevents.AuditRecord
	if err := json.Unmarshal(s.OutboxTasks[0].Payload, &rec); err != nil {
		t.Fatal(err)
	}
	if s.OutboxTasks[0].TaskType != sharedevents.TaskAuditRecord || s.OutboxTasks[0].Queue != sharedevents.QueueUser ||
		rec.Service != "game-server" || rec.ActorID != actor.String() || rec.Action != "session_force_closed" ||
		rec.TargetType != "session" || rec.TargetID != sessionID || rec.Reason != "stuck game" || rec.Details["reason"] != "stuck game" {
		t.Fatalf("unexpected audit task: %+v", rec)
	}

	result, ok := s.GameResults[sid]
	if !ok {
		t.Fatal("expected a game result for the force-closed session")
	}
	if result.EndedBy != store.EndedByAdmin || result.WinnerID != nil || result.IsDraw {
		t.Fatalf("unexpected result: %+v", result)
	}
	players := s.GameResultPlayers[sid]
	if len(players) != 2 {
		t.Fatalf("expected 2 result players, got %d", len(players))
	}
	for _, p := range players {
		if p.Outcome != store.OutcomeAborted {
			t.Fatalf("player %s outcome %q, want aborted", p.PlayerID, p.Outcome)
		}
	}

	if len(s.Outbox) != 1 {
		t.Fatalf("expected 1 outbox event, got %d", len(s.Outbox))
	}
	var evt sharedevents.GameSessionFinished
	if err := json.Unmarshal(s.Outbox[0].Payload, &evt); err != nil {
		t.Fatal(err)
	}
	if !evt.Aborted() || evt.EndedBy != sharedevents.EndedByAdmin || evt.WinnerID != "" || evt.SessionID != sessionID {
		t.Fatalf("unexpected event: %+v", evt)
	}
	for _, p := range evt.Players {
		if p.Outcome != sharedevents.OutcomeAborted {
			t.Fatalf("event player %s outcome %q, want aborted", p.PlayerID, p.Outcome)
		}
	}
}

// --- GET /healthz ------------------------------------------------------------

func TestHealthz(t *testing.T) {
	router, _ := newTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp["status"] != "ok" {
		t.Errorf("expected status ok, got %s", resp["status"])
	}
}

// Force-closing a session ends it for good, so its live event stream must be
// flushed to Postgres and removed from Redis like any other finish path.
func TestForceCloseSession_PersistsEventStream(t *testing.T) {
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	rdb, _ := sharedtestutil.NewTestRedis(t)
	ev := events.New(rdb, s)
	rt := runtime.New(s, reg, ev, rdb, nil)
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, ev, nil, nil, nil)

	_, _, sessionID := setupSuspendedSession(t, router, s)
	id := uuid.MustParse(sessionID)
	ev.Append(context.Background(), id, events.TypeGameStarted, nil, map[string]any{})

	w := forceCloseAs(t, router, sessionID, uuid.New(), "manager")
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
	if n, _ := rdb.Exists(context.Background(), "events:session:"+sessionID).Result(); n != 0 {
		t.Fatal("expected the session event stream to be persisted and deleted")
	}
}

// TestAdminRoutes_RoleMatrix hits each game-server admin route as every kind
// of caller. Bots sign in with their stored role (player); "bot" and ""
// stand for a token role outside the hierarchy.
func TestAdminRoutes_RoleMatrix(t *testing.T) {
	roles := []struct {
		role  string
		admin bool
	}{
		{"player", false}, {"bot", false}, {"", false}, {"manager", true}, {"owner", true},
	}
	for _, rc := range roles {
		t.Run("stats as "+rc.role, func(t *testing.T) {
			router, _ := newTestRouter(t)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/stats", nil)
			req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), uuid.New(), "u", rc.role))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if rc.admin && w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
			}
			if !rc.admin && w.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d", w.Code)
			}
		})
		t.Run("force close as "+rc.role, func(t *testing.T) {
			router, s := newTestRouter(t)
			_, _, sessionID := setupSuspendedSession(t, router, s)
			w := forceCloseAs(t, router, sessionID, uuid.New(), rc.role)
			if rc.admin && w.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
			}
			if !rc.admin && w.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d", w.Code)
			}
		})
	}
}

// Force-closes are budgeted per admin: past the limit the request answers
// 429 and the session keeps running.
func TestForceCloseSession_RateLimited(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_FORCE_CLOSE_PER_HOUR", "1")
	rdb, _ := sharedtestutil.NewTestRedis(t)
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	rt := runtime.New(s, reg, nil, nil, nil)
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, nil, nil, rdb, nil)
	_, _, first := setupActiveSession(t, router, s)
	_, _, second := setupActiveSession(t, router, s)
	admin := uuid.New()

	if w := forceCloseAs(t, router, first, admin, "manager"); w.Code != http.StatusNoContent {
		t.Fatalf("first close: got %d: %s", w.Code, w.Body.String())
	}
	w := forceCloseAs(t, router, second, admin, "manager")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second close: got %d, want 429: %s", w.Code, w.Body.String())
	}
	if s.Sessions[uuid.MustParse(second)].FinishedAt != nil {
		t.Fatal("a rate-limited force-close must leave the session running")
	}
}

// forceCloseFailStore fails a force-close either before any write (loading
// the room's players) or at the transaction, where the outcome is unknown.
type forceCloseFailStore struct {
	*fakeStore
	listErr error
	txErr   error
}

func (f *forceCloseFailStore) ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]store.RoomPlayer, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.fakeStore.ListRoomPlayers(ctx, roomID)
}

func (f *forceCloseFailStore) WithTx(ctx context.Context, fn func(store.Store) error) error {
	if f.txErr != nil {
		return f.txErr
	}
	return f.fakeStore.WithTx(ctx, fn)
}

// Only a failure before any write gives the admin's token back; a failed
// transaction (the commit may have happened) spends it.
func TestForceCloseSession_RateLimitRefund(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_FORCE_CLOSE_PER_HOUR", "1")
	rdb, _ := sharedtestutil.NewTestRedis(t)
	s := newFakeStore()
	failing := &forceCloseFailStore{fakeStore: s, listErr: errors.New("db down")}
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	rt := runtime.New(failing, reg, nil, nil, nil)
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, nil, nil, rdb, nil)
	_, _, sessionID := setupActiveSession(t, router, s)
	admin := uuid.New()

	for i := range 3 {
		if w := forceCloseAs(t, router, sessionID, admin, "manager"); w.Code != http.StatusInternalServerError {
			t.Fatalf("pre-check failure %d: got %d, want 500 (never 429)", i+1, w.Code)
		}
	}

	failing.listErr = nil
	failing.txErr = errors.New("connection reset during commit")
	if w := forceCloseAs(t, router, sessionID, admin, "manager"); w.Code != http.StatusInternalServerError {
		t.Fatalf("transaction failure: got %d, want 500", w.Code)
	}
	failing.txErr = nil
	if w := forceCloseAs(t, router, sessionID, admin, "manager"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("after an ambiguous failure the token is spent: got %d, want 429", w.Code)
	}
}

// errorBody decodes the {"error": ...} body of a failed request.
func errorBody(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return body["error"]
}

// The owner's Start loses to another start of the same room, either at the
// room status check or at the session insert: 409 "game already started",
// never a 500.
func TestStartGame_AlreadyStartedIsConflict(t *testing.T) {
	cases := []struct {
		name       string
		roomStatus store.RoomStatus
		insertErr  error
	}{
		{"room already in progress", store.RoomStatusInProgress, nil},
		{"lost the session insert", store.RoomStatusWaiting, store.ErrActiveSessionExists},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router, s := newTestRouter(t)
			owner, room, finished := rematchRoom(t, s, "STARTED", tc.roomStatus)
			if _, err := s.CreateGameResult(context.Background(), store.CreateGameResultParams{SessionID: finished.ID, GameID: "tictactoe", IsDraw: true}); err != nil {
				t.Fatalf("create result: %v", err)
			}
			s.CreateGameSessionErr = tc.insertErr

			w := postJSONAs(t, router, "/api/v1/rooms/"+room.ID.String()+"/start", owner.ID, "player", map[string]string{})
			requireStatus(t, w, http.StatusConflict, "start a started game")
			if got := errorBody(t, w); got != "game already started" {
				t.Errorf("error = %q, want %q", got, "game already started")
			}
		})
	}
}

// The rematch auto-start loses the session insert to the owner's Start:
// the last vote gets 409 "game already started" instead of a 200 that sends
// the players back to the room.
func TestRematch_LostStartRaceIsConflict(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, room, finished := rematchRoom(t, s, "LOSTRACE", store.RoomStatusFinished)
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{SessionID: finished.ID, GameID: "tictactoe", IsDraw: true}); err != nil {
		t.Fatalf("create result: %v", err)
	}
	players, _ := s.ListRoomPlayers(ctx, room.ID)
	path := "/api/v1/sessions/" + finished.ID.String() + "/rematch"
	for _, p := range players {
		if p.PlayerID == owner.ID {
			continue
		}
		requireStatus(t, postJSONAs(t, router, path, p.PlayerID, "player", map[string]string{}), http.StatusOK, "guest vote")
	}

	s.CreateGameSessionErr = store.ErrActiveSessionExists
	w := postJSONAs(t, router, path, owner.ID, "player", map[string]string{})
	requireStatus(t, w, http.StatusConflict, "last vote")
	if got := errorBody(t, w); got != "game already started" {
		t.Errorf("error = %q, want %q", got, "game already started")
	}
}
