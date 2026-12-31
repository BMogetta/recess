package grpchandler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	gamev1 "github.com/recess/shared/proto/game/v1"
)

func newTestHandler() (*GameHandler, *testutil.FakeStore) {
	st := testutil.NewFakeStore()
	return &GameHandler{st: st}, st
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
