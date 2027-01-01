package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/ws"
	sharedws "github.com/recess/shared/ws"
)

// createRoomWithVisibility creates a room owned by owner and sets its
// room_visibility setting.
func createRoomWithVisibility(t *testing.T, router http.Handler, owner uuid.UUID, visibility string) lobby.RoomView {
	t.Helper()
	w := postJSONAs(t, router, "/api/v1/rooms", owner, "player", map[string]string{"game_id": "chess"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create room: got %d: %s", w.Code, w.Body.String())
	}
	var view lobby.RoomView
	if err := json.NewDecoder(w.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if view.Room.Code == "" {
		t.Fatal("the owner's create response has no code")
	}
	w = putJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID.String()+"/settings/room_visibility", owner, "player", map[string]string{"value": visibility})
	if w.Code != http.StatusNoContent {
		t.Fatalf("set visibility: got %d: %s", w.Code, w.Body.String())
	}
	return view
}

func getRoomCode(t *testing.T, router http.Handler, roomID, viewer uuid.UUID) string {
	t.Helper()
	w := getJSON(t, router, "/api/v1/rooms/"+roomID.String(), viewer)
	if w.Code != http.StatusOK {
		t.Fatalf("get room: got %d: %s", w.Code, w.Body.String())
	}
	var view lobby.RoomView
	if err := json.NewDecoder(w.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	return view.Room.Code
}

func TestGetRoom_PrivateCodeOnlyForMembers(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")
	outsider, _ := s.CreatePlayer(context.Background(), "carol")

	view := createRoomWithVisibility(t, router, owner.ID, "private")

	if got := getRoomCode(t, router, view.Room.ID, outsider.ID); got != "" {
		t.Fatalf("non-member got the private room code %q", got)
	}
	if got := getRoomCode(t, router, view.Room.ID, owner.ID); got != view.Room.Code {
		t.Fatalf("owner got code %q, want %q", got, view.Room.Code)
	}

	w := postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{"code": view.Room.Code})
	if w.Code != http.StatusOK {
		t.Fatalf("join: got %d: %s", w.Code, w.Body.String())
	}
	var joined lobby.RoomView
	_ = json.NewDecoder(w.Body).Decode(&joined)
	if joined.Room.Code != view.Room.Code {
		t.Fatalf("join response code %q, want %q", joined.Room.Code, view.Room.Code)
	}
	if got := getRoomCode(t, router, view.Room.ID, guest.ID); got != view.Room.Code {
		t.Fatalf("seated guest got code %q, want %q", got, view.Room.Code)
	}
	if got := getRoomCode(t, router, view.Room.ID, outsider.ID); got != "" {
		t.Fatalf("non-member got the private room code %q after a join", got)
	}
}

func TestGetRoom_PublicCodeForEveryone(t *testing.T) {
	router, s := newTestRouter(t)
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	outsider, _ := s.CreatePlayer(context.Background(), "carol")

	view := createRoomWithVisibility(t, router, owner.ID, "public")
	if got := getRoomCode(t, router, view.Room.ID, outsider.ID); got != view.Room.Code {
		t.Fatalf("public room code %q, want %q", got, view.Room.Code)
	}
}

func TestJoinRoom_BroadcastHasNoPrivateCode(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	hub := ws.NewHubWithRedis(rdb)

	fs := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	router := api.NewRouter(lobby.New(fs, reg), runtime.New(fs, reg, nil, rdb, nil), fs, hub, nil, nil, nil, nil, nil)
	owner, _ := fs.CreatePlayer(context.Background(), "alice")
	guest, _ := fs.CreatePlayer(context.Background(), "bob")

	view := createRoomWithVisibility(t, router, owner.ID, "private")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sub := rdb.Subscribe(ctx, sharedws.RoomChannelKey(view.Room.ID))
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	if w := postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{"code": view.Room.Code}); w.Code != http.StatusOK {
		t.Fatalf("join: got %d: %s", w.Code, w.Body.String())
	}

	for {
		msg, err := sub.ReceiveMessage(ctx)
		if err != nil {
			t.Fatalf("did not receive player_joined: %v", err)
		}
		var env sharedws.FilteredEnvelope
		_ = json.Unmarshal([]byte(msg.Payload), &env)
		raw := env.Data
		if len(raw) == 0 {
			raw = []byte(msg.Payload)
		}
		var event struct {
			Type    string         `json:"type"`
			Payload lobby.RoomView `json:"payload"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatalf("event: %v", err)
		}
		if event.Type != string(ws.EventPlayerJoined) {
			continue
		}
		if event.Payload.Room.ID != view.Room.ID {
			t.Fatalf("player_joined for room %s, want %s", event.Payload.Room.ID, view.Room.ID)
		}
		if event.Payload.Room.Code != "" {
			t.Fatalf("player_joined broadcast carried the private room code %q", event.Payload.Room.Code)
		}
		return
	}
}
