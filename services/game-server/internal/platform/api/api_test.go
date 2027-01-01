package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	sharedmw "github.com/recess/shared/middleware"
)

// --- Fake store --------------------------------------------------------------

type fakeStore struct{ testutil.FakeStore }

func newFakeStore() *fakeStore {
	return &fakeStore{FakeStore: *testutil.NewFakeStore()}
}

// --- Fake registry + stub game -----------------------------------------------

var errNotFound = errors.New("not found")

type fakeRegistry struct{ games map[string]engine.Game }

func newFakeRegistry(games ...engine.Game) *fakeRegistry {
	r := &fakeRegistry{games: make(map[string]engine.Game)}
	for _, g := range games {
		r.games[g.ID()] = g
	}
	return r
}

func (r *fakeRegistry) Get(id string) (engine.Game, error) {
	g, ok := r.games[id]
	if !ok {
		return nil, errNotFound
	}
	return g, nil
}

type stubGame struct{}

func (g *stubGame) ID() string      { return "chess" }
func (g *stubGame) Name() string    { return "Chess" }
func (g *stubGame) MinPlayers() int { return 2 }
func (g *stubGame) MaxPlayers() int { return 2 }
func (g *stubGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (g *stubGame) ValidateMove(_ engine.GameState, _ engine.Move) error { return nil }
func (g *stubGame) ApplyMove(s engine.GameState, _ engine.Move) (engine.GameState, error) {
	return s, nil
}
func (g *stubGame) IsOver(_ engine.GameState) (bool, engine.Result) { return false, engine.Result{} }

type stubTicTacToeGame struct{}

func (g *stubTicTacToeGame) ID() string      { return "tictactoe" }
func (g *stubTicTacToeGame) Name() string    { return "TicTacToe" }
func (g *stubTicTacToeGame) MinPlayers() int { return 2 }
func (g *stubTicTacToeGame) MaxPlayers() int { return 2 }
func (g *stubTicTacToeGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (g *stubTicTacToeGame) ValidateMove(_ engine.GameState, _ engine.Move) error { return nil }
func (g *stubTicTacToeGame) ApplyMove(s engine.GameState, _ engine.Move) (engine.GameState, error) {
	return s, nil
}
func (g *stubTicTacToeGame) IsOver(_ engine.GameState) (bool, engine.Result) {
	return false, engine.Result{}
}

// --- Test helpers ------------------------------------------------------------

func newTestRouter(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	svc := lobby.New(s, reg)
	rt := runtime.New(s, reg, nil, nil, nil)
	return api.NewRouter(svc, rt, s, nil, nil, nil, nil, nil, nil), s
}

// stubFlags is a minimal Checker for tests that want to drive flag state.
type stubFlags struct{ m map[string]bool }

func (s stubFlags) IsEnabled(name string, def bool) bool {
	if v, ok := s.m[name]; ok {
		return v
	}
	return def
}

func newTestRouterWithFlags(t *testing.T, flags stubFlags) (http.Handler, *fakeStore) {
	t.Helper()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	svc := lobby.New(s, reg)
	rt := runtime.New(s, reg, nil, nil, nil)
	return api.NewRouter(svc, rt, s, nil, nil, nil, nil, nil, flags), s
}

func postJSON(t *testing.T, router http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func postJSONAs(t *testing.T, router http.Handler, path string, playerID uuid.UUID, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")

	// Inject the specific role provided
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", role))

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func getJSON(t *testing.T, router http.Handler, path string, playerIDs ...uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)

	var id uuid.UUID
	if len(playerIDs) > 0 {
		id = playerIDs[0]
	} else {
		id = uuid.New()
	}

	ctx := sharedmw.ContextWithPlayer(req.Context(), id, "test-auto-user", "player")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// deleteJSONBodyAs sends an authenticated DELETE with a JSON body.
func deleteJSONBodyAs(t *testing.T, router http.Handler, path string, playerID uuid.UUID, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodDelete, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", role))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// forceCloseAs force-closes a session with a valid reason.
func forceCloseAs(t *testing.T, router http.Handler, sessionID string, playerID uuid.UUID, role string) *httptest.ResponseRecorder {
	t.Helper()
	return deleteJSONBodyAs(t, router, "/api/v1/sessions/"+sessionID, playerID, role, map[string]any{"reason": "stuck game"})
}

// --- Tests -------------------------------------------------------------------

func TestCreateRoom(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var view lobby.RoomView
	_ = json.NewDecoder(w.Body).Decode(&view)
	if view.Room.GameID != "chess" {
		t.Errorf("expected game_id chess, got %s", view.Room.GameID)
	}
}

func TestCreateRoom_UnknownGame(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "unknown",
	})

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestListRooms(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})

	w := getJSON(t, router, "/api/v1/rooms")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp struct {
		Items []lobby.RoomView `json:"items"`
		Total int              `json:"total"`
	}
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if len(resp.Items) != 1 {
		t.Errorf("expected 1 room, got %d", len(resp.Items))
	}
	if resp.Total != 1 {
		t.Errorf("expected total=1, got %d", resp.Total)
	}
}

func TestJoinRoom(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id":   "chess",
		"player_id": owner.ID.String(),
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	w := postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code":      view.Room.Code,
		"player_id": guest.ID.String(),
	})

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var joined lobby.RoomView
	_ = json.NewDecoder(w.Body).Decode(&joined)
	if len(joined.Players) != 2 {
		t.Errorf("expected 2 players, got %d", len(joined.Players))
	}
}

func TestStartGame(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id":   "chess",
		"player_id": owner.ID.String(),
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code":      view.Room.Code,
		"player_id": guest.ID.String(),
	})

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]string{
		"player_id": owner.ID.String(),
	})

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	// The response is the session without its state: players load their own
	// view of it through the session endpoint.
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["state"]; ok || body["id"] == nil {
		t.Errorf("start response: want the session without state, got %v", body)
	}
}

func TestListPlayerSessions_Empty(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := getJSON(t, router, "/api/v1/players/"+player.ID.String()+"/sessions", player.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var sessions []store.GameSession
	_ = json.NewDecoder(w.Body).Decode(&sessions)
	if len(sessions) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(sessions))
	}
}

func TestListPlayerSessions_WithActive(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	// Create and start a game so a session exists.
	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id":   "chess",
		"player_id": owner.ID.String(),
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code":      view.Room.Code,
		"player_id": guest.ID.String(),
	})
	postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]string{
		"player_id": owner.ID.String(),
	})

	w := getJSON(t, router, "/api/v1/players/"+owner.ID.String()+"/sessions", owner.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var sessions []store.GameSession
	_ = json.NewDecoder(w.Body).Decode(&sessions)
	if len(sessions) != 1 {
		t.Errorf("expected 1 session, got %d", len(sessions))
	}
}

// startSessionFor creates a chess room owned by owner, seats guest and starts
// the game, so owner and guest each have one active session.
func startSessionFor(t *testing.T, router http.Handler, owner, guest uuid.UUID) {
	t.Helper()
	createResp := postJSONAs(t, router, "/api/v1/rooms", owner, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)
	postJSONAs(t, router, "/api/v1/rooms/join", guest, "player", map[string]string{
		"code": view.Room.Code,
	})
	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner, "player", map[string]string{})
	if w.Code != http.StatusOK {
		t.Fatalf("start game: expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func getJSONWithRole(t *testing.T, router http.Handler, path string, playerID uuid.UUID, role string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", role))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestListPlayerSessions_Access(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")
	other, _ := s.CreatePlayer(context.Background(), "carol")
	staff, _ := s.CreatePlayer(context.Background(), "dave")
	startSessionFor(t, router, owner.ID, guest.ID)
	path := "/api/v1/players/" + owner.ID.String() + "/sessions"

	cases := []struct {
		name   string
		caller uuid.UUID
		role   string
		want   int
	}{
		{"self", owner.ID, sharedmw.RolePlayer, http.StatusOK},
		{"manager", staff.ID, sharedmw.RoleManager, http.StatusOK},
		{"owner role", staff.ID, sharedmw.RoleOwner, http.StatusOK},
		{"other player", other.ID, sharedmw.RolePlayer, http.StatusForbidden},
		{"opponent", guest.ID, sharedmw.RolePlayer, http.StatusForbidden},
		{"empty role", other.ID, "", http.StatusForbidden},
		{"unknown role", other.ID, "admin", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := getJSONWithRole(t, router, path, tc.caller, tc.role)
			if w.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, w.Code, w.Body.String())
			}
			if tc.want != http.StatusOK {
				return
			}
			var sessions []map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &sessions); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(sessions) != 1 {
				t.Fatalf("expected 1 session, got %d", len(sessions))
			}
			for _, field := range []string{"state", "deleted_at"} {
				if _, present := sessions[0][field]; present {
					t.Errorf("response carries %q: %s", field, w.Body.String())
				}
			}
			if _, present := sessions[0]["id"]; !present {
				t.Errorf("response lacks id: %s", w.Body.String())
			}
		})
	}
}

func TestListPlayerSessions_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/players/not-a-uuid/sessions")

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetPlayerStats(t *testing.T) {
	router, s := newTestRouter(t)
	player, _ := s.CreatePlayer(context.Background(), "alice")

	w := getJSON(t, router, "/api/v1/players/"+player.ID.String()+"/stats")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var stats store.PlayerStats
	_ = json.NewDecoder(w.Body).Decode(&stats)
	if stats.PlayerID != player.ID {
		t.Errorf("expected player ID %s, got %s", player.ID, stats.PlayerID)
	}
}

func TestGetPlayerStats_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/players/not-a-uuid/stats")

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateRoom_ActiveSessionBlocked(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")

	// Create room, join, and start a game to produce an active session.
	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})
	postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]string{})

	// Now try to create another room — should be 409.
	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp["error"] != "active session exists" {
		t.Errorf("expected error 'active session exists', got %q", resp["error"])
	}
	if resp["session_id"] == "" {
		t.Error("expected non-empty session_id in response")
	}
}

func TestJoinRoom_ActiveSessionBlocked(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")
	third, _ := s.CreatePlayer(context.Background(), "charlie")

	// Create room, join bob, and start a game so bob has an active session.
	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view lobby.RoomView
	_ = json.NewDecoder(createResp.Body).Decode(&view)

	postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view.Room.Code,
	})
	postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]string{})

	// Third player creates a new room.
	createResp2 := postJSONAs(t, router, "/api/v1/rooms", third.ID, "player", map[string]string{
		"game_id": "chess",
	})
	var view2 lobby.RoomView
	_ = json.NewDecoder(createResp2.Body).Decode(&view2)

	// Bob (who has an active session) tries to join — should be 409.
	w := postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{
		"code": view2.Room.Code,
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp["error"] != "active session exists" {
		t.Errorf("expected error 'active session exists', got %q", resp["error"])
	}
	if resp["session_id"] == "" {
		t.Error("expected non-empty session_id in response")
	}
}

func TestGetSessionHistory_Empty(t *testing.T) {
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
	startResp := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]string{})

	var session store.GameSession
	_ = json.NewDecoder(startResp.Body).Decode(&session)

	w := getJSON(t, router, "/api/v1/sessions/"+session.ID.String()+"/history", owner.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var moves []store.Move
	_ = json.NewDecoder(w.Body).Decode(&moves)
	if len(moves) != 0 {
		t.Errorf("expected 0 moves, got %d", len(moves))
	}
}

func TestGetSessionHistory_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/sessions/not-a-uuid/history")

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

// Maintenance mode lets admins through on admin routes and force-close only.
func TestIsModerationRoute(t *testing.T) {
	sid := uuid.NewString()
	cases := []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/api/v1/admin/stats", true},
		{http.MethodDelete, "/api/v1/sessions/" + sid, true},
		{http.MethodPost, "/api/v1/sessions/" + sid + "/move", false},
		{http.MethodDelete, "/api/v1/sessions/" + sid + "/extra", false},
		{http.MethodPost, "/api/v1/sessions/" + sid, false},
		{http.MethodPost, "/api/v1/rooms", false},
		{http.MethodDelete, "/api/v1/rooms/" + sid + "/bots/x", false},
	}
	for _, tc := range cases {
		if got := api.IsModerationRoute(httptest.NewRequest(tc.method, tc.path, nil)); got != tc.want {
			t.Errorf("%s %s: got %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}
