package lobby_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// seatGame puts players in an in-progress room with a live session of mode
// and the given room settings, and returns the room id.
func seatGame(s *fakeStore, mode store.SessionMode, settings map[string]string, players ...uuid.UUID) uuid.UUID {
	roomID := uuid.New()
	s.Rooms[roomID] = store.Room{ID: roomID, GameID: "chess", Status: store.RoomStatusInProgress}
	for i, p := range players {
		s.RoomPlayers[roomID] = append(s.RoomPlayers[roomID], store.RoomPlayer{RoomID: roomID, PlayerID: p, Seat: i})
	}
	s.RoomSettings[roomID] = settings
	sessionID := uuid.New()
	s.Sessions[sessionID] = store.GameSession{ID: sessionID, RoomID: roomID, GameID: "chess", Mode: mode, StartedAt: time.Now()}
	return roomID
}

func friendService(af lobby.ActivityFriends, err error) (*lobby.Service, *fakeStore, *uuid.UUID) {
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{id: "chess", minPlayers: 2, maxPlayers: 2})
	asked := new(uuid.UUID)
	lookup := func(_ context.Context, id uuid.UUID) (lobby.ActivityFriends, error) {
		*asked = id
		return af, err
	}
	return lobby.New(s, reg, lobby.WithFriends(lookup)), s, asked
}

func TestListFriendGames_Watchability(t *testing.T) {
	viewer := uuid.New()
	open, private, ranked, rankedSetting, noSpec, withFoe, withViewer, idle, stranger, foe :=
		uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()

	svc, s, asked := friendService(lobby.ActivityFriends{
		FriendIDs:  []uuid.UUID{open, private, ranked, rankedSetting, noSpec, withFoe, withViewer, idle},
		BlockedIDs: []uuid.UUID{foe},
	}, nil)

	yes := map[string]string{"allow_spectators": "yes", "room_visibility": "public"}
	openRoom := seatGame(s, store.SessionModeCasual, yes, open, stranger)
	seatGame(s, store.SessionModeCasual, map[string]string{"allow_spectators": "yes", "room_visibility": "private"}, private)
	seatGame(s, store.SessionModeRanked, yes, ranked)
	seatGame(s, store.SessionModeCasual, map[string]string{"allow_spectators": "yes", "session_mode": "ranked"}, rankedSetting)
	seatGame(s, store.SessionModeCasual, map[string]string{"allow_spectators": "no"}, noSpec)
	seatGame(s, store.SessionModeCasual, yes, withFoe, foe)
	seatGame(s, store.SessionModeCasual, yes, withViewer, viewer)

	games, err := svc.ListFriendGames(context.Background(), viewer)
	if err != nil {
		t.Fatalf("ListFriendGames: %v", err)
	}
	if *asked != viewer {
		t.Fatalf("lookup asked for %s, want the viewer", *asked)
	}
	byPlayer := map[uuid.UUID]lobby.FriendGame{}
	for _, g := range games {
		byPlayer[g.PlayerID] = g
	}
	if len(games) != 7 {
		t.Fatalf("got %d games, want 7 (idle friend has none, stranger is not a friend): %+v", len(games), games)
	}
	if _, ok := byPlayer[idle]; ok {
		t.Fatal("idle friend listed")
	}
	if g := byPlayer[open]; !g.Watchable || g.RoomID == nil || *g.RoomID != openRoom || g.GameID != "chess" {
		t.Fatalf("open game: %+v, want watchable with its room", g)
	}
	for name, id := range map[string]uuid.UUID{
		"private": private, "ranked": ranked, "ranked setting": rankedSetting,
		"spectators off": noSpec, "blocked player seated": withFoe, "viewer seated": withViewer,
	} {
		g, ok := byPlayer[id]
		if !ok {
			t.Fatalf("%s: friend not listed", name)
		}
		if g.Watchable || g.RoomID != nil {
			t.Errorf("%s: %+v, want not watchable and no room id", name, g)
		}
	}
}

func TestListFriendGames_DropsBlockedFriendAndViewer(t *testing.T) {
	viewer, friend := uuid.New(), uuid.New()
	svc, s, _ := friendService(lobby.ActivityFriends{
		FriendIDs:  []uuid.UUID{friend, viewer},
		BlockedIDs: []uuid.UUID{friend},
	}, nil)
	seatGame(s, store.SessionModeCasual, map[string]string{"allow_spectators": "yes"}, friend)
	seatGame(s, store.SessionModeCasual, map[string]string{"allow_spectators": "yes"}, viewer)

	games, err := svc.ListFriendGames(context.Background(), viewer)
	if err != nil {
		t.Fatalf("ListFriendGames: %v", err)
	}
	if len(games) != 0 {
		t.Fatalf("got %+v, want none", games)
	}
}

func TestListFriendGames_FriendsUnavailable(t *testing.T) {
	svc, _, _ := friendService(lobby.ActivityFriends{}, errors.New("user-service down"))
	if _, err := svc.ListFriendGames(context.Background(), uuid.New()); !errors.Is(err, lobby.ErrFriendsUnavailable) {
		t.Fatalf("got %v, want ErrFriendsUnavailable", err)
	}
	svc, _ = newTestService()
	if _, err := svc.ListFriendGames(context.Background(), uuid.New()); !errors.Is(err, lobby.ErrFriendsUnavailable) {
		t.Fatalf("no lookup: got %v, want ErrFriendsUnavailable", err)
	}
}

func TestMaySpectate_FailsClosed(t *testing.T) {
	seated := []uuid.UUID{uuid.New()}

	noLookup, _ := newTestService()
	if ok, err := noLookup.MaySpectate(context.Background(), uuid.New(), seated, false); ok || !errors.Is(err, lobby.ErrFriendsUnavailable) {
		t.Errorf("no lookup: got (%v, %v), want (false, ErrFriendsUnavailable)", ok, err)
	}

	svc, _, _ := friendService(lobby.ActivityFriends{}, errors.New("user-service down"))
	if ok, err := svc.MaySpectate(context.Background(), uuid.New(), seated, false); ok || !errors.Is(err, lobby.ErrFriendsUnavailable) {
		t.Errorf("lookup error: got (%v, %v), want (false, ErrFriendsUnavailable)", ok, err)
	}
}
