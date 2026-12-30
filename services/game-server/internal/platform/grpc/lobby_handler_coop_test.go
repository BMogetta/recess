package grpchandler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/testutil"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type coopStubGame struct{ stubGame }

func (g *coopStubGame) AbandonedResult(engine.GameState) engine.TeamResult {
	return engine.TeamResult{Outcome: engine.TeamDefeat, MaxScore: 25}
}

// A cooperative RANKED_GAME_ID fails with a clear FailedPrecondition before
// any room is created.
func TestCreateRankedRoom_CooperativeGameRefused(t *testing.T) {
	st := testutil.NewFakeStore()
	reg := &stubRegistry{games: map[string]engine.Game{"coop": &coopStubGame{stubGame{id: "coop"}}}}
	h := NewLobbyHandler(lobby.New(st, reg), st)
	ctx := context.Background()
	pA, _ := st.CreatePlayer(ctx, "alice")
	pB, _ := st.CreatePlayer(ctx, "bob")

	_, err := h.CreateRankedRoom(ctx, &lobbyv1.CreateRankedRoomRequest{
		PlayerAId: pA.ID.String(),
		PlayerBId: pB.ID.String(),
		GameId:    "coop",
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %s (%v), want FailedPrecondition", status.Code(err), err)
	}
	if len(st.Rooms) != 0 {
		t.Errorf("%d rooms created, want none", len(st.Rooms))
	}
}

func TestCreateRankedRoom_UnknownGame(t *testing.T) {
	h, _ := newLobbyTestHandler()
	_, err := h.CreateRankedRoom(context.Background(), &lobbyv1.CreateRankedRoomRequest{
		PlayerAId: uuid.NewString(),
		PlayerBId: uuid.NewString(),
		GameId:    "nope",
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %s, want NotFound", status.Code(err))
	}
}
