package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/strength"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
	sharedmw "github.com/recess/shared/middleware"

	_ "github.com/recess/game-server/games/rootaccess"
)

// deleteJSONWithBody sends a DELETE request with a JSON body and returns the response.
// Used for unmute, which requires player_id in the body.
//
//nolint:unused // kept alongside deleteJSONWithBodyAs for future unauthenticated DELETE tests
func deleteJSONWithBody(t *testing.T, router http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodDelete, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// deleteJSONWithBodyAs sends a DELETE with a JSON body and injected auth context.
func deleteJSONWithBodyAs(t *testing.T, router http.Handler, path string, playerID uuid.UUID, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodDelete, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", role))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// setupRoomWithBot creates a room, adds a bot to it, and returns the room view
// and bot player. The caller is the owner (alice).
//
//nolint:unused // kept for future bot-room test scenarios
func setupRoomWithBot(t *testing.T, router http.Handler, s *fakeStore) (string, store.Player) {
	t.Helper()
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("create room: expected 201, got %d", createResp.Code)
	}

	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	addResp := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{
		"profile": "easy",
	})
	if addResp.Code != http.StatusCreated {
		t.Fatalf("add bot: expected 201, got %d: %s", addResp.Code, addResp.Body.String())
	}

	var botPlayer store.Player
	_ = json.NewDecoder(addResp.Body).Decode(&botPlayer)

	return view.Room.ID, botPlayer
}

// --- handleListBotProfiles ---------------------------------------------------

func TestListBotProfiles(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/bots/profiles")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var profiles []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&profiles)

	if len(profiles) == 0 {
		t.Fatal("expected at least one profile")
	}

	// Verify first profile has required fields.
	first := profiles[0]
	for _, field := range []string{"name", "iterations", "exploration_c"} {
		if _, ok := first[field]; !ok {
			t.Errorf("expected field %q in profile", field)
		}
	}
}

// Each profile carries the rating the committed benchmark measured for it,
// per game, from the generated strength file.
func TestListBotProfiles_ListsMeasuredStrength(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/bots/profiles")
	var profiles []struct {
		Name     string                      `json:"name"`
		Strength map[string]strength.Measure `json:"strength"`
	}
	if err := json.NewDecoder(w.Body).Decode(&profiles); err != nil {
		t.Fatal(err)
	}
	want, err := strength.ByProfile()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		if !maps.Equal(p.Strength, want[p.Name]) {
			t.Errorf("%s: strength %v, want %v", p.Name, p.Strength, want[p.Name])
		}
	}
}

func TestListBotProfiles_OrderedEasyFirst(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/bots/profiles")
	var profiles []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&profiles)

	if len(profiles) == 0 {
		t.Fatal("expected profiles")
	}
	if profiles[0]["name"] != "easy" {
		t.Errorf("expected first profile to be easy, got %v", profiles[0]["name"])
	}
}

func TestListBotProfiles_ListsEachThinkCap(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/bots/profiles")
	var profiles []map[string]any
	_ = json.NewDecoder(w.Body).Decode(&profiles)

	want := map[string]float64{"easy": 1000, "medium": 2000, "hard": 3000, "aggressive": 2000}
	if len(profiles) != len(want) {
		t.Fatalf("expected %d profiles, got %d", len(want), len(profiles))
	}
	for _, p := range profiles {
		name, _ := p["name"].(string)
		if got := p["max_think_ms"]; got != want[name] {
			t.Errorf("%s: max_think_ms = %v, want %v", name, got, want[name])
		}
	}
}

// --- handleAddBot ------------------------------------------------------------

func TestAddBot_Success(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "tictactoe",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{
		"profile": "easy",
	})

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var botPlayer store.Player
	_ = json.NewDecoder(w.Body).Decode(&botPlayer)

	if !botPlayer.IsBot {
		t.Error("expected is_bot to be true")
	}
	if botPlayer.Username == "" {
		t.Error("expected non-empty username")
	}
	// The profile is stored so the game UI can show "BOT · EASY".
	if botPlayer.BotProfile == nil || *botPlayer.BotProfile != "easy" {
		t.Errorf("expected bot_profile easy, got %v", botPlayer.BotProfile)
	}
	if stored, _ := s.GetPlayer(ctx, botPlayer.ID); stored.BotProfile == nil || *stored.BotProfile != "easy" {
		t.Errorf("expected stored bot_profile easy, got %v", stored.BotProfile)
	}
}

func TestAddBot_DefaultsToMediumProfile(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "tictactoe",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	// No profile specified — should default to medium.
	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{})

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAddBot_InvalidProfile(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{
		"profile": "godmode",
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAddBot_NonOwnerForbidden(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")
	guest, _ := s.CreatePlayer(ctx, "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", guest.ID, "player", map[string]string{
		"profile": "easy",
	})

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestAddBot_InvalidRoomID(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	w := postJSONAs(t, router, "/api/v1/rooms/not-a-uuid/bots", owner.ID, "player", map[string]string{
		"profile": "easy",
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAddBot_UnknownGame(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	// Create a room with a game that has no bot adapter.
	// "chess" in our stub game has no adapter registered in botadapter.New.
	// We rely on the adapter registry returning an error for unknown games.
	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{
		"profile": "easy",
	})

	// chess has no bot adapter — expect 400.
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for game with no adapter, got %d: %s", w.Code, w.Body.String())
	}
}

// --- handleRemoveBot ---------------------------------------------------------

func TestRemoveBot_Success(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	// Add a bot directly via the store so we bypass the adapter check.
	botPlayer, _ := s.CreateBotPlayer(ctx, "bot:easy:test1234", "")
	_ = s.AddPlayerToRoom(ctx, mustParseUUID(t, view.Room.ID), botPlayer.ID, 1)

	w := deleteJSONWithBodyAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots/"+botPlayer.ID.String(),
		owner.ID, "player", map[string]any{},
	)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
}

// Once the game has started the bot is a player of the session; removing it
// would leave its turns unplayed, so it is refused like a human leaving.
func TestRemoveBot_RefusedDuringGame(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)
	roomID := mustParseUUID(t, view.Room.ID)
	botPlayer, _ := s.CreateBotPlayer(ctx, "bot:easy:test9999", "easy")
	_ = s.AddPlayerToRoom(ctx, roomID, botPlayer.ID, 1)
	_ = s.UpdateRoomStatus(ctx, roomID, store.RoomStatusInProgress)

	w := deleteJSONWithBodyAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots/"+botPlayer.ID.String(),
		owner.ID, "player", map[string]any{},
	)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	players, _ := s.ListRoomPlayers(ctx, roomID)
	if len(players) != 2 {
		t.Errorf("the bot was removed from a game in progress: %d players left", len(players))
	}
}

func TestRemoveBot_NonOwnerForbidden(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")
	guest, _ := s.CreatePlayer(ctx, "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	botPlayer, _ := s.CreateBotPlayer(ctx, "bot:easy:test5678", "")
	_ = s.AddPlayerToRoom(ctx, mustParseUUID(t, view.Room.ID), botPlayer.ID, 1)

	w := deleteJSONWithBodyAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots/"+botPlayer.ID.String(),
		guest.ID, "player", map[string]any{},
	)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestRemoveBot_NotABot(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")
	human, _ := s.CreatePlayer(ctx, "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	_ = s.AddPlayerToRoom(ctx, mustParseUUID(t, view.Room.ID), human.ID, 1)

	w := deleteJSONWithBodyAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots/"+human.ID.String(),
		owner.ID, "player", map[string]any{},
	)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestRemoveBot_NotInRoom(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	// Create bot but don't add to room.
	botPlayer, _ := s.CreateBotPlayer(ctx, "bot:easy:notinroom", "")

	w := deleteJSONWithBodyAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots/"+botPlayer.ID.String(),
		owner.ID, "player", map[string]any{},
	)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestRemoveBot_InvalidBotID(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := deleteJSONWithBodyAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots/not-a-uuid",
		owner.ID, "player", map[string]any{},
	)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

// --- helpers -----------------------------------------------------------------

func mustParseUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	parsed, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("mustParseUUID: %v", err)
	}
	return parsed
}

// tictactoe seats two: owner plus one bot. A second bot must be refused
// instead of overfilling the room.
func TestAddBot_FullRoomRejected(t *testing.T) {
	router, s := newTestRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "tictactoe",
	})
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	path := "/api/v1/rooms/" + view.Room.ID + "/bots"
	if w := postJSONAs(t, router, path, owner.ID, "player", map[string]string{"profile": "easy"}); w.Code != http.StatusCreated {
		t.Fatalf("first bot: expected 201, got %d: %s", w.Code, w.Body.String())
	}
	w := postJSONAs(t, router, path, owner.ID, "player", map[string]string{"profile": "easy"})
	if w.Code != http.StatusConflict {
		t.Fatalf("second bot: expected 409, got %d: %s", w.Code, w.Body.String())
	}

	roomID, _ := uuid.Parse(view.Room.ID)
	players, _ := s.ListRoomPlayers(ctx, roomID)
	if len(players) != 2 {
		t.Errorf("room holds %d players, want 2", len(players))
	}
}

// A pause on the bot's turn refuses its move (or stops it before it starts).
// Resuming must wake the bot; otherwise nothing moves until the turn timer,
// and a casual room without one stays stuck.
func TestVoteResume_WakesBotOnItsTurn(t *testing.T) {
	s := newFakeStore()
	reg := newFakeRegistry(&tictactoe.TicTacToe{})
	rt := runtime.New(s, reg, nil, nil, nil)
	rt.SetBotPacing(bot.Pacing{}) // the bot plays a human here: no 5 to 10 s wait in a test
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, nil, nil, nil)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	requireStatus(t, createResp, http.StatusCreated, "create room")
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)
	roomID := uuid.MustParse(view.Room.ID)

	addResp := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{"profile": "easy"})
	requireStatus(t, addResp, http.StatusCreated, "add bot")
	var botPlayer store.Player
	_ = json.NewDecoder(addResp.Body).Decode(&botPlayer)

	// The bot is to move, and the session is paused.
	state, err := (&tictactoe.TicTacToe{}).Init([]engine.Player{
		{ID: engine.PlayerID(owner.ID.String())}, {ID: engine.PlayerID(botPlayer.ID.String())},
	})
	if err != nil {
		t.Fatal(err)
	}
	state.CurrentPlayerID = engine.PlayerID(botPlayer.ID.String())
	raw, _ := json.Marshal(state)
	session, err := s.CreateGameSession(ctx, roomID, "tictactoe", raw, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SuspendSession(ctx, session.ID, "pause_vote"); err != nil {
		t.Fatal(err)
	}

	w := postJSONAs(t, router, "/api/v1/sessions/"+session.ID.String()+"/resume", owner.ID, "player", map[string]any{})
	requireStatus(t, w, http.StatusOK, "resume")

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got, _ := s.GetGameSession(ctx, session.ID); got.MoveCount > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the bot did not move after the session was resumed on its turn")
}

// A rematch where the bot moves first must wait for the ready phase like the
// first game does: a move during it lands while the human is still on the
// ready screen, and their client then shows a stale board.
func TestRematch_BotFirstWaitsForReady(t *testing.T) {
	s := newFakeStore()
	reg := newFakeRegistry(&tictactoe.TicTacToe{})
	rt := runtime.New(s, reg, nil, nil, nil)
	rt.SetBotPacing(bot.Pacing{}) // the bot plays a human here: no 5 to 10 s wait in a test
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, nil, nil, nil)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	requireStatus(t, createResp, http.StatusCreated, "create room")
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)
	roomID := uuid.MustParse(view.Room.ID)
	addResp := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{"profile": "easy"})
	requireStatus(t, addResp, http.StatusCreated, "add bot")

	// The bot (seat 1) opens the rematch.
	_ = s.SetRoomSetting(ctx, roomID, "rematch_first_mover_policy", "fixed")
	_ = s.SetRoomSetting(ctx, roomID, "first_mover_seat", "1")

	// A finished first game.
	first, err := s.CreateGameSession(ctx, roomID, "tictactoe", []byte(`{"current_player_id":"","data":{}}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.FinishSession(ctx, first.ID)
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{SessionID: first.ID, GameID: "tictactoe", IsDraw: true}); err != nil {
		t.Fatal(err)
	}

	w := postJSONAs(t, router, "/api/v1/sessions/"+first.ID.String()+"/rematch", owner.ID, "player", map[string]any{})
	requireStatus(t, w, http.StatusOK, "rematch")
	next, err := s.GetActiveSessionByRoom(ctx, roomID)
	if err != nil {
		t.Fatalf("no rematch session: %v", err)
	}

	// The bot's pacing is 1.2 to 1.8 s; a premature move would land by now.
	time.Sleep(2500 * time.Millisecond)
	if got, _ := s.GetGameSession(ctx, next.ID); got.MoveCount != 0 {
		t.Fatalf("the bot moved %d times before the human was ready", got.MoveCount)
	}

	ready := postJSONAs(t, router, "/api/v1/sessions/"+next.ID.String()+"/ready", owner.ID, "player", map[string]any{})
	requireStatus(t, ready, http.StatusOK, "ready")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got, _ := s.GetGameSession(ctx, next.ID); got.MoveCount > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the bot did not open the rematch once the human was ready")
}
