package lobby_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// accessStore fails the reads named in its fields and counts active session
// lookups.
type accessStore struct {
	*fakeStore
	playersErr, settingsErr, activeErr error
	activeCalls                        int
}

func (s *accessStore) ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]store.RoomPlayer, error) {
	if s.playersErr != nil {
		return nil, s.playersErr
	}
	return s.fakeStore.ListRoomPlayers(ctx, roomID)
}

func (s *accessStore) GetRoomSettings(ctx context.Context, roomID uuid.UUID) (map[string]string, error) {
	if s.settingsErr != nil {
		return nil, s.settingsErr
	}
	return s.fakeStore.GetRoomSettings(ctx, roomID)
}

func (s *accessStore) GetActiveSessionByRoom(ctx context.Context, roomID uuid.UUID) (store.GameSession, error) {
	s.activeCalls++
	if s.activeErr != nil {
		return store.GameSession{}, s.activeErr
	}
	return s.fakeStore.GetActiveSessionByRoom(ctx, roomID)
}

func accessService(af lobby.ActivityFriends, err error) (*lobby.Service, *accessStore, *int) {
	st := &accessStore{fakeStore: newFakeStore()}
	calls := new(int)
	lookup := func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		*calls++
		return af, err
	}
	reg := newFakeRegistry(&stubGame{id: "chess", minPlayers: 2, maxPlayers: 2})
	return lobby.New(st, reg, lobby.WithFriends(lookup)), st, calls
}

var openRoom = map[string]string{"allow_spectators": "yes", "room_visibility": "public"}

func TestRoomAccessFor(t *testing.T) {
	seat, viewer := uuid.New(), uuid.New()

	t.Run("participant skips the friend lookup", func(t *testing.T) {
		svc, st, calls := accessService(lobby.ActivityFriends{}, errors.New("down"))
		roomID := seatGame(st.fakeStore, store.SessionModeCasual, openRoom, seat)
		got, err := svc.RoomAccessFor(context.Background(), roomID, seat)
		if err != nil || !got.Participant || !got.MayRead() || *calls != 0 {
			t.Fatalf("got %+v, err %v, lookups %d; want participant, no lookup", got, err, *calls)
		}
	})

	t.Run("spectator of a casual room", func(t *testing.T) {
		svc, st, _ := accessService(lobby.ActivityFriends{}, nil)
		roomID := seatGame(st.fakeStore, store.SessionModeCasual, openRoom, seat)
		got, err := svc.RoomAccessFor(context.Background(), roomID, viewer)
		if err != nil || got.Participant || !got.SpectatorsAllowed {
			t.Fatalf("got %+v, err %v; want an allowed spectator", got, err)
		}
	})

	t.Run("active ranked session refuses spectators", func(t *testing.T) {
		svc, st, calls := accessService(lobby.ActivityFriends{}, nil)
		roomID := seatGame(st.fakeStore, store.SessionModeRanked, openRoom, seat)
		got, err := svc.RoomAccessFor(context.Background(), roomID, viewer)
		if err != nil || got.MayRead() || *calls != 0 {
			t.Fatalf("got %+v, err %v, lookups %d; want refused without a lookup", got, err, *calls)
		}
	})

	t.Run("ranked room setting skips the session lookup", func(t *testing.T) {
		svc, st, _ := accessService(lobby.ActivityFriends{}, nil)
		roomID := seatGame(st.fakeStore, store.SessionModeCasual,
			map[string]string{"allow_spectators": "yes", "session_mode": string(store.SessionModeRanked)}, seat)
		got, err := svc.RoomAccessFor(context.Background(), roomID, viewer)
		if err != nil || got.MayRead() || st.activeCalls != 0 {
			t.Fatalf("got %+v, err %v, session lookups %d; want refused, none", got, err, st.activeCalls)
		}
	})

	t.Run("store errors fail closed", func(t *testing.T) {
		for name, set := range map[string]func(*accessStore){
			"players":  func(s *accessStore) { s.playersErr = errors.New("db down") },
			"settings": func(s *accessStore) { s.settingsErr = errors.New("db down") },
			"session":  func(s *accessStore) { s.activeErr = errors.New("db down") },
		} {
			svc, st, _ := accessService(lobby.ActivityFriends{}, nil)
			roomID := seatGame(st.fakeStore, store.SessionModeCasual, openRoom, seat)
			set(st)
			got, err := svc.RoomAccessFor(context.Background(), roomID, viewer)
			if err == nil || errors.Is(err, lobby.ErrFriendsUnavailable) || got.MayRead() {
				t.Errorf("%s: got %+v, err %v; want a store error", name, got, err)
			}
		}
	})

	t.Run("friend lookup error fails closed", func(t *testing.T) {
		svc, st, _ := accessService(lobby.ActivityFriends{}, errors.New("down"))
		roomID := seatGame(st.fakeStore, store.SessionModeCasual, openRoom, seat)
		_, err := svc.RoomAccessFor(context.Background(), roomID, viewer)
		if !errors.Is(err, lobby.ErrFriendsUnavailable) {
			t.Fatalf("err = %v, want ErrFriendsUnavailable", err)
		}
	})
}

// SessionAccessFor decides ranked from the requested session, never from the
// room's active session.
func TestSessionAccessFor_UsesTheRequestedSession(t *testing.T) {
	seat, viewer := uuid.New(), uuid.New()
	svc, st, _ := accessService(lobby.ActivityFriends{}, nil)
	roomID := seatGame(st.fakeStore, store.SessionModeCasual, openRoom, seat)

	ranked := store.GameSession{ID: uuid.New(), RoomID: roomID, Mode: store.SessionModeRanked}
	got, err := svc.SessionAccessFor(context.Background(), ranked, viewer)
	if err != nil || got.MayRead() {
		t.Errorf("ranked session: got %+v, err %v; want refused", got, err)
	}
	casual := store.GameSession{ID: uuid.New(), RoomID: roomID, Mode: store.SessionModeCasual}
	got, err = svc.SessionAccessFor(context.Background(), casual, viewer)
	if err != nil || !got.MayRead() {
		t.Errorf("casual session: got %+v, err %v; want allowed", got, err)
	}
	if st.activeCalls != 0 {
		t.Errorf("active session looked up %d times, want 0", st.activeCalls)
	}
}
