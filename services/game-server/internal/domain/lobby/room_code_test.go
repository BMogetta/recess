package lobby_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

func roomViewWith(visibility string, owner, seated uuid.UUID) lobby.RoomView {
	return lobby.RoomView{
		Room:     store.Room{ID: uuid.New(), Code: "ABC123", OwnerID: owner},
		Players:  []lobby.RoomViewPlayer{{Player: store.Player{ID: seated}}},
		Settings: map[string]string{"room_visibility": visibility},
	}
}

func TestRoomView_ForViewer(t *testing.T) {
	owner, seated, outsider := uuid.New(), uuid.New(), uuid.New()

	private := roomViewWith("private", owner, seated)
	for name, tc := range map[string]struct {
		viewer uuid.UUID
		want   string
	}{
		"owner":    {owner, "ABC123"},
		"seated":   {seated, "ABC123"},
		"outsider": {outsider, ""},
		"nobody":   {uuid.Nil, ""},
	} {
		t.Run("private/"+name, func(t *testing.T) {
			if got := private.ForViewer(tc.viewer).Room.Code; got != tc.want {
				t.Fatalf("code %q, want %q", got, tc.want)
			}
		})
	}
	if private.Room.Code != "ABC123" {
		t.Fatal("ForViewer changed the original view")
	}

	public := roomViewWith("public", owner, seated)
	if got := public.ForViewer(outsider).Room.Code; got != "ABC123" {
		t.Fatalf("public room code %q for an outsider, want ABC123", got)
	}
}

func TestRoomView_WithoutPrivateCode(t *testing.T) {
	owner := uuid.New()
	if got := roomViewWith("private", owner, owner).WithoutPrivateCode().Room.Code; got != "" {
		t.Fatalf("private room kept code %q", got)
	}
	if got := roomViewWith("public", owner, owner).WithoutPrivateCode().Room.Code; got != "ABC123" {
		t.Fatalf("public room code %q, want ABC123", got)
	}
}
