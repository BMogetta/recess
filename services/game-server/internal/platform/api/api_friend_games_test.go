package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
)

func newFriendGamesRouter(t *testing.T, lookup lobby.FriendLookup) (http.Handler, *fakeStore) {
	t.Helper()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	svc := lobby.New(s, reg, lobby.WithFriends(lookup))
	rt := runtime.New(s, reg, nil, nil, nil)
	return api.NewRouter(svc, rt, s, nil, nil, nil, nil, nil, nil, nil), s
}

func seatLiveGame(s *fakeStore, settings map[string]string, players ...uuid.UUID) uuid.UUID {
	roomID := uuid.New()
	s.Rooms[roomID] = store.Room{ID: roomID, GameID: "tictactoe", Status: store.RoomStatusInProgress}
	for i, p := range players {
		s.RoomPlayers[roomID] = append(s.RoomPlayers[roomID], store.RoomPlayer{RoomID: roomID, PlayerID: p, Seat: i})
	}
	s.RoomSettings[roomID] = settings
	sid := uuid.New()
	s.Sessions[sid] = store.GameSession{ID: sid, RoomID: roomID, GameID: "tictactoe", Mode: store.SessionModeCasual, StartedAt: time.Now()}
	return roomID
}

func TestListFriendGames_OwnerOnly(t *testing.T) {
	router, _ := newFriendGamesRouter(t, func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		return lobby.ActivityFriends{}, nil
	})
	owner, other := uuid.New(), uuid.New()
	if w := getJSON(t, router, "/api/v1/players/"+owner.String()+"/friend-games", other); w.Code != http.StatusForbidden {
		t.Fatalf("other caller: got %d, want 403", w.Code)
	}
	if w := getJSON(t, router, "/api/v1/players/not-a-uuid/friend-games", other); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: got %d, want 400", w.Code)
	}
	w := getJSON(t, router, "/api/v1/players/"+owner.String()+"/friend-games", owner)
	if w.Code != http.StatusOK || w.Body.String() != "[]\n" {
		t.Fatalf("owner: got %d %q, want 200 []", w.Code, w.Body.String())
	}
}

func TestListFriendGames_RoomIDOnlyWhenWatchable(t *testing.T) {
	me, open, closed := uuid.New(), uuid.New(), uuid.New()
	router, s := newFriendGamesRouter(t, func(_ context.Context, id uuid.UUID) (lobby.ActivityFriends, error) {
		if id != me {
			t.Errorf("lookup for %s, want the caller", id)
		}
		return lobby.ActivityFriends{FriendIDs: []uuid.UUID{open, closed}}, nil
	})
	openRoom := seatLiveGame(s, map[string]string{"allow_spectators": "yes"}, open)
	seatLiveGame(s, map[string]string{"allow_spectators": "no"}, closed)

	w := getJSON(t, router, "/api/v1/players/"+me.String()+"/friend-games", me)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %v, want 2 games", got)
	}
	for _, g := range got {
		switch g["player_id"] {
		case open.String():
			if g["watchable"] != true || g["room_id"] != openRoom.String() || g["game_id"] != "tictactoe" {
				t.Errorf("open game: %v", g)
			}
		case closed.String():
			if _, has := g["room_id"]; has || g["watchable"] != false {
				t.Errorf("closed game leaks a room id or is watchable: %v", g)
			}
		default:
			t.Errorf("unexpected entry %v", g)
		}
	}
}

func TestListFriendGames_FriendsUnavailable(t *testing.T) {
	router, _ := newFriendGamesRouter(t, func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		return lobby.ActivityFriends{}, errors.New("down")
	})
	me := uuid.New()
	if w := getJSON(t, router, "/api/v1/players/"+me.String()+"/friend-games", me); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", w.Code)
	}
}
