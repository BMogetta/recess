package lobby_test

import (
	"context"
	"errors"
	"testing"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/shared/avatar"
)

// fakeAvatars records each lookup and answers with the generated default,
// or fails when err is set.
type fakeAvatars struct {
	calls [][]string
	err   error
}

func (f *fakeAvatars) lookup(_ context.Context, ids []string) (map[string]avatar.Spec, error) {
	f.calls = append(f.calls, append([]string(nil), ids...))
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]avatar.Spec, len(ids))
	for _, id := range ids {
		out[id] = avatar.Default(id)
	}
	return out, nil
}

func newAvatarService(f *fakeAvatars) (*lobby.Service, *fakeStore) {
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{id: "chess", minPlayers: 2, maxPlayers: 2})
	return lobby.New(s, reg, lobby.WithAvatars(f.lookup)), s
}

func TestGetRoom_CarriesAvatarsFromOneLookup(t *testing.T) {
	f := &fakeAvatars{}
	svc, s := newAvatarService(f)
	owner := createPlayer(t, s, "alice")
	guest := createPlayer(t, s, "bob")
	created, err := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if _, err := svc.JoinRoom(context.Background(), created.Room.Code, guest.ID); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}

	f.calls = nil
	view, err := svc.GetRoom(context.Background(), created.Room.ID)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if len(f.calls) != 1 || len(f.calls[0]) != 2 {
		t.Fatalf("lookups = %v, want one call with both players", f.calls)
	}
	for _, p := range view.Players {
		if p.Avatar == nil || !avatar.Equal(*p.Avatar, avatar.Default(p.ID.String())) {
			t.Errorf("player %s: missing or wrong avatar", p.Username)
		}
	}
}

func TestGetRoom_ServedWithoutAvatarsWhenUserServiceFails(t *testing.T) {
	f := &fakeAvatars{err: errors.New("unavailable")}
	svc, s := newAvatarService(f)
	owner := createPlayer(t, s, "alice")
	created, err := svc.CreateRoom(context.Background(), "chess", owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateRoom must not fail when avatars are unavailable: %v", err)
	}
	view, err := svc.GetRoom(context.Background(), created.Room.ID)
	if err != nil {
		t.Fatalf("GetRoom must not fail when avatars are unavailable: %v", err)
	}
	if len(view.Players) != 1 || view.Players[0].Avatar != nil {
		t.Fatalf("want the player without an avatar, got %+v", view.Players)
	}
}

func TestListWaitingRooms_DoesNotLookUpAvatars(t *testing.T) {
	f := &fakeAvatars{}
	svc, s := newAvatarService(f)
	owner := createPlayer(t, s, "alice")
	if _, err := svc.CreateRoom(context.Background(), "chess", owner.ID, nil); err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	f.calls = nil
	views, _, err := svc.ListWaitingRooms(context.Background(), 20, 0)
	if err != nil {
		t.Fatalf("ListWaitingRooms: %v", err)
	}
	if len(views) != 1 || len(f.calls) != 0 {
		t.Fatalf("got %d rooms and %d lookups, want 1 room and no lookup", len(views), len(f.calls))
	}
}
