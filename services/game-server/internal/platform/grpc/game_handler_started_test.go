package grpchandler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	gamev1 "github.com/recess/shared/proto/game/v1"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
)

// newRankedRoom creates a ranked room for two players through the
// CreateRankedRoom handler, as match-service does before StartSession.
func newRankedRoom(t *testing.T) (*GameHandler, *testutil.FakeStore, *lobby.Service, uuid.UUID) {
	t.Helper()
	st := testutil.NewFakeStore()
	reg := &stubRegistry{games: map[string]engine.Game{"tictactoe": &stubGame{id: "tictactoe"}}}
	lob := lobby.New(st, reg)
	ctx := context.Background()
	pA, _ := st.CreatePlayer(ctx, "alice")
	pB, _ := st.CreatePlayer(ctx, "bob")
	resp, err := NewLobbyHandler(lob, st).CreateRankedRoom(ctx, &lobbyv1.CreateRankedRoomRequest{
		PlayerAId: pA.ID.String(),
		PlayerBId: pB.ID.String(),
		GameId:    "tictactoe",
	})
	if err != nil {
		t.Fatalf("CreateRankedRoom: %v", err)
	}
	return &GameHandler{st: st, lobbySvc: lob}, st, lob, uuid.MustParse(resp.RoomId)
}

// A StartSession for a room whose game already runs answers AlreadyExists,
// not Internal, and leaves the running session alone.
func TestStartSession_AlreadyStarted(t *testing.T) {
	h, st, lob, roomID := newRankedRoom(t)
	ctx := context.Background()
	room, _ := st.GetRoom(ctx, roomID)
	running, err := lob.StartGame(ctx, roomID, room.OwnerID, store.SessionModeRanked)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}

	_, err = h.StartSession(ctx, &gamev1.StartSessionRequest{RoomId: roomID.String(), Mode: "ranked"})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %s (%v), want AlreadyExists", status.Code(err), err)
	}
	if len(st.Sessions) != 1 {
		t.Fatalf("%d sessions, want only the running one", len(st.Sessions))
	}
	if _, ok := st.Sessions[running.ID]; !ok {
		t.Error("running session was replaced")
	}
}

// A start that passed the waiting check but lost the insert to another start
// answers AlreadyExists too.
func TestStartSession_LostStartRace(t *testing.T) {
	h, st, _, roomID := newRankedRoom(t)
	ctx := context.Background()
	st.CreateGameSessionErr = store.ErrActiveSessionExists

	_, err := h.StartSession(ctx, &gamev1.StartSessionRequest{RoomId: roomID.String(), Mode: "ranked"})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %s (%v), want AlreadyExists", status.Code(err), err)
	}
}

// A ranked room starts only ranked: a casual StartSession for it can never
// succeed, so it is FailedPrecondition and creates nothing.
func TestStartSession_CasualStartOfRankedRoom(t *testing.T) {
	h, st, _, roomID := newRankedRoom(t)

	_, err := h.StartSession(context.Background(), &gamev1.StartSessionRequest{RoomId: roomID.String(), Mode: "casual"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %s (%v), want FailedPrecondition", status.Code(err), err)
	}
	if len(st.Sessions) != 0 {
		t.Errorf("%d sessions created, want none", len(st.Sessions))
	}
}

// A room that is neither waiting nor running (its game finished) is still a
// failure: only a running game is "already started".
func TestStartSession_FinishedRoomIsInternal(t *testing.T) {
	h, st, _, roomID := newRankedRoom(t)
	ctx := context.Background()
	if err := st.UpdateRoomStatus(ctx, roomID, store.RoomStatusFinished); err != nil {
		t.Fatalf("UpdateRoomStatus: %v", err)
	}

	_, err := h.StartSession(ctx, &gamev1.StartSessionRequest{RoomId: roomID.String(), Mode: "ranked"})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %s (%v), want Internal", status.Code(err), err)
	}
}
