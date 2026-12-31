package api_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
)

// sessionReadRoutes are the three session read routes that follow the
// spectator rules.
var sessionReadRoutes = []string{"", "/events", "/history"}

func (f historyFixture) readStatus(t *testing.T, suffix string, caller uuid.UUID) int {
	t.Helper()
	return getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+suffix, caller).Code
}

func (f historyFixture) setFriends(af lobby.ActivityFriends, err error) *int {
	calls := new(int)
	*f.friends = func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		*calls++
		return af, err
	}
	return calls
}

func (f historyFixture) setSessionMode(mode store.SessionMode) {
	gs := f.store.Sessions[f.sessionID]
	gs.Mode = mode
	f.store.Sessions[f.sessionID] = gs
}

func TestSessionRead_SpectatorRules(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(f historyFixture)
		friends func(f historyFixture) lobby.ActivityFriends
		want    int
	}{
		{
			name: "allowed spectator",
			want: http.StatusOK,
		},
		{
			name: "block with a seated player",
			friends: func(f historyFixture) lobby.ActivityFriends {
				return lobby.ActivityFriends{BlockedIDs: []uuid.UUID{f.bob}}
			},
			want: http.StatusForbidden,
		},
		{
			name:  "private room, no friend seated",
			setup: func(f historyFixture) { f.store.RoomSettings[f.roomID]["room_visibility"] = "private" },
			want:  http.StatusForbidden,
		},
		{
			name:  "private room, friend seated",
			setup: func(f historyFixture) { f.store.RoomSettings[f.roomID]["room_visibility"] = "private" },
			friends: func(f historyFixture) lobby.ActivityFriends {
				return lobby.ActivityFriends{FriendIDs: []uuid.UUID{f.alice}}
			},
			want: http.StatusOK,
		},
		{
			name:  "room does not allow spectators",
			setup: func(f historyFixture) { f.store.RoomSettings[f.roomID]["allow_spectators"] = "no" },
			want:  http.StatusForbidden,
		},
		{
			name:  "ranked session",
			setup: func(f historyFixture) { f.setSessionMode(store.SessionModeRanked) },
			want:  http.StatusForbidden,
		},
		{
			name: "ranked room setting",
			setup: func(f historyFixture) {
				f.store.RoomSettings[f.roomID]["session_mode"] = string(store.SessionModeRanked)
			},
			want: http.StatusForbidden,
		},
	}
	for _, tc := range cases {
		for _, route := range sessionReadRoutes {
			t.Run(tc.name+" "+route, func(t *testing.T) {
				f := newHistoryFixture(t)
				if tc.setup != nil {
					tc.setup(f)
				}
				if tc.friends != nil {
					f.setFriends(tc.friends(f), nil)
				}
				if got := f.readStatus(t, route, uuid.New()); got != tc.want {
					t.Errorf("status = %d, want %d", got, tc.want)
				}
			})
		}
	}
}

// A seated player reads their own session even where no spectator could, and
// without the user-service lookup, so an outage there never locks them out.
func TestSessionRead_ParticipantKeepsAccess(t *testing.T) {
	for _, route := range sessionReadRoutes {
		t.Run(route, func(t *testing.T) {
			f := newHistoryFixture(t)
			f.store.RoomSettings[f.roomID]["allow_spectators"] = "no"
			f.store.RoomSettings[f.roomID]["room_visibility"] = "private"
			f.setSessionMode(store.SessionModeRanked)
			calls := f.setFriends(lobby.ActivityFriends{}, errors.New("user-service down"))
			for _, p := range []uuid.UUID{f.alice, f.bob} {
				if got := f.readStatus(t, route, p); got != http.StatusOK {
					t.Errorf("participant %s: status = %d, want 200", p, got)
				}
			}
			if *calls != 0 {
				t.Errorf("friend lookup called %d times for participants, want 0", *calls)
			}
		})
	}
}

func TestSessionRead_FriendLookupErrorFailsClosed(t *testing.T) {
	for _, route := range sessionReadRoutes {
		t.Run(route, func(t *testing.T) {
			f := newHistoryFixture(t)
			f.setFriends(lobby.ActivityFriends{}, errors.New("user-service down"))
			if got := f.readStatus(t, route, uuid.New()); got != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want 503", got)
			}
		})
	}
}

// failingSettingsStore fails the room settings read of the access check.
type failingSettingsStore struct{ *fakeStore }

func (s failingSettingsStore) GetRoomSettings(context.Context, uuid.UUID) (map[string]string, error) {
	return nil, errors.New("db down")
}

func TestSessionRead_StoreErrorFailsClosed(t *testing.T) {
	for _, route := range sessionReadRoutes {
		t.Run(route, func(t *testing.T) {
			f := newHistoryFixtureWith(t, func(s *fakeStore) store.Store { return failingSettingsStore{s} })
			if got := f.readStatus(t, route, uuid.New()); got != http.StatusInternalServerError {
				t.Errorf("status = %d, want 500", got)
			}
		})
	}
}

// countingMovesStore counts move reads, to prove a refused caller never
// reaches them.
type countingMovesStore struct {
	*fakeStore
	calls *int
}

func (s countingMovesStore) ListSessionMoves(ctx context.Context, id uuid.UUID, limit, offset int) ([]store.Move, error) {
	*s.calls++
	return s.fakeStore.ListSessionMoves(ctx, id, limit, offset)
}

func TestSessionRead_HistoryChecksAccessBeforeReading(t *testing.T) {
	calls := new(int)
	f := newHistoryFixtureWith(t, func(s *fakeStore) store.Store { return countingMovesStore{s, calls} })
	f.store.RoomSettings[f.roomID]["allow_spectators"] = "no"
	if got := f.readStatus(t, "/history", uuid.New()); got != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", got)
	}
	if *calls != 0 {
		t.Errorf("moves read %d times for a refused caller, want 0", *calls)
	}
}

// Finished sessions keep the replay rule: any signed-in caller may read them,
// whatever the spectator rules said while the game ran.
func TestSessionRead_FinishedSessionIsPublic(t *testing.T) {
	for _, route := range sessionReadRoutes {
		t.Run(route, func(t *testing.T) {
			f := newHistoryFixture(t)
			f.store.RoomSettings[f.roomID]["allow_spectators"] = "no"
			f.setSessionMode(store.SessionModeRanked)
			calls := f.setFriends(lobby.ActivityFriends{BlockedIDs: []uuid.UUID{f.alice}}, nil)
			if err := f.store.FinishSession(context.Background(), f.sessionID); err != nil {
				t.Fatalf("finish session: %v", err)
			}
			if got := f.readStatus(t, route, uuid.New()); got != http.StatusOK {
				t.Errorf("status = %d, want 200", got)
			}
			if *calls != 0 {
				t.Errorf("friend lookup called %d times for a finished session, want 0", *calls)
			}
		})
	}
}
