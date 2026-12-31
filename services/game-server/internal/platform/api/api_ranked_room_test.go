package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// rankedRoomInStore seats two players in a waiting ranked room, the state
// CreateRankedRoom leaves before match-service starts it.
func rankedRoomInStore(t *testing.T, s *fakeStore, code string) (owner store.Player, room store.Room) {
	t.Helper()
	ctx := context.Background()
	owner, _ = s.CreatePlayer(ctx, code+"-owner")
	guest, _ := s.CreatePlayer(ctx, code+"-guest")
	room, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: code, GameID: "chess", OwnerID: owner.ID, MaxPlayers: 2,
		DefaultSettings: map[string]string{store.RankedRoomSetting: string(store.SessionModeRanked)},
	})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	_ = s.AddPlayerToRoom(ctx, room.ID, owner.ID, 0)
	_ = s.AddPlayerToRoom(ctx, room.ID, guest.ID, 1)
	return owner, room
}

// The owner's Start of a ranked room is refused with 409 and starts nothing:
// only match-service starts it, ranked.
func TestStartGame_RankedRoomIsConflict(t *testing.T) {
	router, s := newTestRouter(t)
	owner, room := rankedRoomInStore(t, s, "RANKED")

	w := postJSONAs(t, router, "/api/v1/rooms/"+room.ID.String()+"/start", owner.ID, "player", map[string]string{})
	requireStatus(t, w, http.StatusConflict, "start a ranked room")
	if got := errorBody(t, w); got != lobby.ErrRankedRoom.Error() {
		t.Errorf("error = %q, want %q", got, lobby.ErrRankedRoom.Error())
	}
	if len(s.Sessions) != 0 {
		t.Errorf("%d sessions created, want none", len(s.Sessions))
	}
}

// The open rooms list and its total leave ranked rooms out.
func TestListRooms_ExcludesRankedRooms(t *testing.T) {
	router, s := newTestRouter(t)
	rankedRoomInStore(t, s, "RANKLIST")

	w := getJSON(t, router, "/api/v1/rooms")
	requireStatus(t, w, http.StatusOK, "list rooms")
	var resp struct {
		Items []lobby.RoomView `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Items) != 0 || resp.Total != 0 {
		t.Errorf("listed %d rooms, total %d, want none", len(resp.Items), resp.Total)
	}
}
