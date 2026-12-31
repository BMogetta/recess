package grpchandler

import (
	"context"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	"github.com/recess/game-server/internal/testutil/sologame"
	gamev1 "github.com/recess/shared/proto/game/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A ranked start of a solo room is refused as FailedPrecondition, like a
// cooperative one, and starts nothing.
func TestStartSession_SoloRankedRefused(t *testing.T) {
	st := testutil.NewFakeStore()
	reg := &stubRegistry{games: map[string]engine.Game{sologame.ID: sologame.Game{}}}
	lob := lobby.New(st, reg)
	h := &GameHandler{st: st, lobbySvc: lob}
	ctx := context.Background()
	owner, _ := st.CreatePlayer(ctx, "alice")
	view, err := lob.CreateSoloRoom(ctx, sologame.ID, owner.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}

	_, err = h.StartSession(ctx, &gamev1.StartSessionRequest{RoomId: view.Room.ID.String(), Mode: "ranked"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %s (%v), want FailedPrecondition", status.Code(err), err)
	}
	if len(st.Sessions) != 0 {
		t.Errorf("%d sessions created, want none", len(st.Sessions))
	}
	if room, _ := st.GetRoom(ctx, view.Room.ID); room.Status != store.RoomStatusWaiting {
		t.Errorf("room status = %s, want waiting", room.Status)
	}
}
