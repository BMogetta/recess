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
	"github.com/recess/game-server/internal/testutil/sologame"
)

// newSoloRouter is newTestRouter with the test-only solo game registered.
func newSoloRouter(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, sologame.Game{})
	return api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, nil, nil, nil), s
}

// A solo room is created over REST, starts with its one seat, its session
// says solo on GET /sessions/{id}, and a pause vote there is refused.
func TestSoloRoom_CreateStartGetPause(t *testing.T) {
	router, s := newSoloRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]any{"game_id": sologame.ID, "solo": true, "turn_timeout_secs": 30})
	if w.Code != http.StatusCreated {
		t.Fatalf("create solo room: expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var view lobby.RoomView
	_ = json.NewDecoder(w.Body).Decode(&view)
	if view.Room.MaxPlayers != 1 || view.Room.TurnTimeoutSecs != nil {
		t.Fatalf("room max_players=%d timeout=%v, want 1 and none", view.Room.MaxPlayers, view.Room.TurnTimeoutSecs)
	}

	w = postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]any{})
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Fatalf("start: got %d: %s", w.Code, w.Body.String())
	}
	var sessionID string
	for id, gs := range s.Sessions {
		if gs.RoomID == view.Room.ID {
			sessionID = id.String()
		}
	}
	if sessionID == "" {
		t.Fatal("no session started")
	}

	w = getJSON(t, router, "/api/v1/sessions/"+sessionID, owner.ID)
	if w.Code != http.StatusOK {
		t.Fatalf("get session: got %d: %s", w.Code, w.Body.String())
	}
	var got struct {
		Session map[string]any `json:"session"`
	}
	_ = json.NewDecoder(w.Body).Decode(&got)
	if got.Session["solo"] != true {
		t.Errorf("session.solo = %v, want true", got.Session["solo"])
	}

	w = postJSONAs(t, router, "/api/v1/sessions/"+sessionID+"/pause", owner.ID, "player", map[string]any{})
	if w.Code != http.StatusConflict {
		t.Errorf("pause in solo: expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

// A solo run played to the end over REST, then one rematch vote starts the
// next solo session through StartRematch.
func TestSoloRoom_RematchWithOneVote(t *testing.T) {
	router, s := newSoloRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")

	w := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]any{"game_id": sologame.ID, "solo": true})
	if w.Code != http.StatusCreated {
		t.Fatalf("create solo room: got %d: %s", w.Code, w.Body.String())
	}
	var view lobby.RoomView
	_ = json.NewDecoder(w.Body).Decode(&view)
	w = postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/start", owner.ID, "player", map[string]any{})
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Fatalf("start: got %d: %s", w.Code, w.Body.String())
	}
	first := soloSessionOf(t, s, view.Room.ID.String(), "")

	for i := 0; i < 2; i++ {
		w = postJSONAs(t, router, "/api/v1/sessions/"+first+"/move", owner.ID, "player", map[string]any{"payload": map[string]any{"points": 3}})
		if w.Code != http.StatusOK {
			t.Fatalf("move %d: got %d: %s", i+1, w.Code, w.Body.String())
		}
	}

	w = postJSONAs(t, router, "/api/v1/sessions/"+first+"/rematch", owner.ID, "player", map[string]any{})
	if w.Code != http.StatusOK {
		t.Fatalf("rematch: got %d: %s", w.Code, w.Body.String())
	}
	soloSessionOf(t, s, view.Room.ID.String(), first)
}

// soloSessionOf returns the id of the solo session of roomID other than
// except, failing when there is none.
func soloSessionOf(t *testing.T, s *fakeStore, roomID, except string) string {
	t.Helper()
	for id, gs := range s.Sessions {
		if gs.RoomID.String() == roomID && id.String() != except {
			if !gs.Solo {
				t.Fatalf("session %s of the solo room is not solo", id)
			}
			return id.String()
		}
	}
	t.Fatalf("no new session in room %s", roomID)
	return ""
}

// A table session leaves solo out of its JSON.
func TestGetSession_TableHasNoSolo(t *testing.T) {
	router, s := newSoloRouter(t)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")
	room, _ := s.CreateRoom(ctx, store.CreateRoomParams{Code: "TABLE1", GameID: "chess", OwnerID: owner.ID, MaxPlayers: 2})
	_ = s.AddPlayerToRoom(ctx, room.ID, owner.ID, 0)
	gs, err := s.CreateGameSession(ctx, room.ID, "chess", []byte(`{"current_player_id":"","data":{}}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}

	w := getJSON(t, router, "/api/v1/sessions/"+gs.ID.String(), owner.ID)
	if w.Code != http.StatusOK {
		t.Fatalf("get session: got %d: %s", w.Code, w.Body.String())
	}
	var got struct {
		Session map[string]any `json:"session"`
	}
	_ = json.NewDecoder(w.Body).Decode(&got)
	if _, ok := got.Session["solo"]; ok {
		t.Errorf("table session JSON has solo = %v, want it omitted", got.Session["solo"])
	}
}
