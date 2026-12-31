package grpchandler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	gamev1 "github.com/recess/shared/proto/game/v1"
)

func newTestHandler() (*GameHandler, *testutil.FakeStore) {
	return newTestHandlerWithFriends(func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		return lobby.ActivityFriends{}, nil
	})
}

func newTestHandlerWithFriends(lookup lobby.FriendLookup) (*GameHandler, *testutil.FakeStore) {
	st := testutil.NewFakeStore()
	return &GameHandler{st: st, lobbySvc: lobby.New(st, nil, lobby.WithFriends(lookup))}, st
}

// --- StartSession ------------------------------------------------------------

func TestStartSession_MissingRoomID(t *testing.T) {
	h, _ := newTestHandler()
	_, err := h.StartSession(context.Background(), &gamev1.StartSessionRequest{})
	if err == nil {
		t.Fatal("expected error for missing room_id")
	}
}

func TestStartSession_InvalidRoomID(t *testing.T) {
	h, _ := newTestHandler()
	_, err := h.StartSession(context.Background(), &gamev1.StartSessionRequest{RoomId: "bad"})
	if err == nil {
		t.Fatal("expected error for invalid room_id")
	}
}

func TestStartSession_RoomNotFound(t *testing.T) {
	h, _ := newTestHandler()
	_, err := h.StartSession(context.Background(), &gamev1.StartSessionRequest{RoomId: uuid.NewString()})
	if err == nil {
		t.Fatal("expected error for non-existent room")
	}
}

// --- GetRoomPlayers ----------------------------------------------------------

func TestGetRoomPlayers(t *testing.T) {
	h, st := newTestHandler()

	roomID := uuid.New()
	p1 := uuid.New()
	p2 := uuid.New()
	st.RoomPlayers[roomID] = []store.RoomPlayer{
		{PlayerID: p1, Seat: 0},
		{PlayerID: p2, Seat: 1},
	}

	resp, err := h.GetRoomPlayers(context.Background(), &gamev1.GetRoomPlayersRequest{
		RoomId: roomID.String(),
	})
	if err != nil {
		t.Fatalf("GetRoomPlayers: %v", err)
	}
	if len(resp.PlayerIds) != 2 {
		t.Fatalf("expected 2 player IDs, got %d", len(resp.PlayerIds))
	}
	if resp.PlayerIds[0] != p1.String() {
		t.Errorf("expected first player %s, got %s", p1, resp.PlayerIds[0])
	}
}

func TestGetRoomPlayers_InvalidRoomID(t *testing.T) {
	h, _ := newTestHandler()
	_, err := h.GetRoomPlayers(context.Background(), &gamev1.GetRoomPlayersRequest{RoomId: "bad"})
	if err == nil {
		t.Fatal("expected error for invalid room_id")
	}
}

func TestGetRoomPlayers_MissingRoomID(t *testing.T) {
	h, _ := newTestHandler()

	_, err := h.GetRoomPlayers(context.Background(), &gamev1.GetRoomPlayersRequest{})
	if err == nil {
		t.Fatal("expected error for empty room_id")
	}
}

// --- IsParticipant -----------------------------------------------------------

func TestIsParticipant_True(t *testing.T) {
	h, st := newTestHandler()

	roomID := uuid.New()
	playerA := uuid.New()
	playerB := uuid.New()

	st.RoomPlayers[roomID] = []store.RoomPlayer{
		{PlayerID: playerA, Seat: 0},
		{PlayerID: playerB, Seat: 1},
	}

	resp, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: playerA.String(),
	})
	if err != nil {
		t.Fatalf("IsParticipant: %v", err)
	}
	if !resp.IsParticipant {
		t.Error("expected player to be a participant")
	}
}

func TestIsParticipant_False(t *testing.T) {
	h, st := newTestHandler()

	roomID := uuid.New()
	st.RoomPlayers[roomID] = []store.RoomPlayer{
		{PlayerID: uuid.New(), Seat: 0},
	}

	resp, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("IsParticipant: %v", err)
	}
	if resp.IsParticipant {
		t.Error("expected player to NOT be a participant")
	}
}

func TestIsParticipant_SpectatorsAllowed(t *testing.T) {
	h, st := newTestHandler()

	roomID := uuid.New()
	st.RoomPlayers[roomID] = []store.RoomPlayer{}
	st.RoomSettings[roomID] = map[string]string{
		"allow_spectators": "yes",
	}

	resp, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("IsParticipant: %v", err)
	}
	if resp.SpectatorsAllowed != true {
		t.Error("expected spectators_allowed to be true")
	}
}

// A ranked room never admits spectators while it runs, even when its
// allow_spectators setting says yes: by room setting or by session mode.
func TestIsParticipant_RankedNeverAllowsSpectators(t *testing.T) {
	h, st := newTestHandler()

	bySetting := uuid.New()
	st.RoomSettings[bySetting] = map[string]string{"allow_spectators": "yes", "session_mode": "ranked"}

	bySession := uuid.New()
	st.RoomSettings[bySession] = map[string]string{"allow_spectators": "yes"}
	sid := uuid.New()
	st.Sessions[sid] = store.GameSession{ID: sid, RoomID: bySession, Mode: store.SessionModeRanked}

	for name, roomID := range map[string]uuid.UUID{"setting": bySetting, "session": bySession} {
		resp, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
			RoomId:   roomID.String(),
			PlayerId: uuid.NewString(),
		})
		if err != nil {
			t.Fatalf("%s: IsParticipant: %v", name, err)
		}
		if resp.SpectatorsAllowed {
			t.Errorf("%s: spectators_allowed = true for a ranked room", name)
		}
	}
}

// spectatorRoom seats seated in a room that allows spectators, with the
// given room_visibility.
func spectatorRoom(st *testutil.FakeStore, visibility string, seated ...uuid.UUID) uuid.UUID {
	roomID := uuid.New()
	players := make([]store.RoomPlayer, len(seated))
	for i, id := range seated {
		players[i] = store.RoomPlayer{PlayerID: id, Seat: i}
	}
	st.RoomPlayers[roomID] = players
	st.RoomSettings[roomID] = map[string]string{"allow_spectators": "yes", "room_visibility": visibility}
	return roomID
}

func TestIsParticipant_SpectatorAccess(t *testing.T) {
	viewer := uuid.New()
	seatA := uuid.New()
	seatB := uuid.New()

	cases := []struct {
		name       string
		visibility string
		friends    lobby.ActivityFriends
		want       bool
	}{
		{"public, no relation", "public", lobby.ActivityFriends{}, true},
		{"public, block with a seated player", "public", lobby.ActivityFriends{BlockedIDs: []uuid.UUID{seatB}}, false},
		{"public, block with a seated friend", "public", lobby.ActivityFriends{FriendIDs: []uuid.UUID{seatA}, BlockedIDs: []uuid.UUID{seatA}}, false},
		{"private, no relation", "private", lobby.ActivityFriends{}, false},
		{"private, friend seated", "private", lobby.ActivityFriends{FriendIDs: []uuid.UUID{seatA}}, true},
		{"private, friend seated and block with the other", "private", lobby.ActivityFriends{FriendIDs: []uuid.UUID{seatA}, BlockedIDs: []uuid.UUID{seatB}}, false},
		{"private, friend not seated", "private", lobby.ActivityFriends{FriendIDs: []uuid.UUID{uuid.New()}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var asked uuid.UUID
			h, st := newTestHandlerWithFriends(func(_ context.Context, id uuid.UUID) (lobby.ActivityFriends, error) {
				asked = id
				return tc.friends, nil
			})
			roomID := spectatorRoom(st, tc.visibility, seatA, seatB)
			resp, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
				RoomId:   roomID.String(),
				PlayerId: viewer.String(),
			})
			if err != nil {
				t.Fatalf("IsParticipant: %v", err)
			}
			if resp.IsParticipant {
				t.Fatal("viewer reported as participant")
			}
			if resp.SpectatorsAllowed != tc.want {
				t.Errorf("spectators_allowed = %v, want %v", resp.SpectatorsAllowed, tc.want)
			}
			if asked != viewer {
				t.Errorf("friend lookup for %s, want the viewer %s", asked, viewer)
			}
		})
	}
}

// The spectator lookup fails closed, and is never made for a participant, so
// a user-service outage does not keep a player out of their own room.
func TestIsParticipant_FriendLookupFailure(t *testing.T) {
	seat := uuid.New()
	calls := 0
	h, st := newTestHandlerWithFriends(func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		calls++
		return lobby.ActivityFriends{}, errors.New("user-service down")
	})
	roomID := spectatorRoom(st, "public", seat)

	_, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: uuid.NewString(),
	})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("spectator: err = %v, want Unavailable", err)
	}

	calls = 0
	resp, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: seat.String(),
	})
	if err != nil {
		t.Fatalf("participant: IsParticipant: %v", err)
	}
	if !resp.IsParticipant {
		t.Error("participant: expected is_participant")
	}
	if calls != 0 {
		t.Errorf("participant: friend lookup called %d times, want 0", calls)
	}

	// No lookup either when the room admits no spectators at all.
	calls = 0
	st.RoomSettings[roomID]["allow_spectators"] = "no"
	resp, err = h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   roomID.String(),
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("closed room: IsParticipant: %v", err)
	}
	if resp.SpectatorsAllowed || calls != 0 {
		t.Errorf("closed room: spectators_allowed=%v, lookups=%d; want false, 0", resp.SpectatorsAllowed, calls)
	}
}

func TestIsParticipant_MissingFields(t *testing.T) {
	h, _ := newTestHandler()

	_, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{})
	if err == nil {
		t.Fatal("expected error for missing fields")
	}
}

func TestIsParticipant_InvalidRoomID(t *testing.T) {
	h, _ := newTestHandler()

	_, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   "bad",
		PlayerId: uuid.NewString(),
	})
	if err == nil {
		t.Fatal("expected error for invalid room_id")
	}
}

func TestIsParticipant_InvalidPlayerID(t *testing.T) {
	h, _ := newTestHandler()

	_, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   uuid.NewString(),
		PlayerId: "bad",
	})
	if err == nil {
		t.Fatal("expected error for invalid player_id")
	}
}

// match-service gives up on StartSession at its own deadline; the start must
// still run to the end, or it could stop halfway. A done caller context must
// not reach StartGame, which gets its own bound instead.
func TestDetachedStartContext_IgnoresCallerCancellation(t *testing.T) {
	parent, cancelParent := context.WithTimeout(context.Background(), time.Millisecond)
	cancelParent()

	ctx, cancel := detachedStartContext(parent)
	defer cancel()
	if err := ctx.Err(); err != nil {
		t.Fatalf("start context done with the caller: %v", err)
	}
	dl, ok := ctx.Deadline()
	if !ok || time.Until(dl) > startGameTimeout {
		t.Errorf("deadline = %v (set %v), want within %v", dl, ok, startGameTimeout)
	}
}
