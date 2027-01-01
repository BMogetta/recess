package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	gamev1 "github.com/recess/shared/proto/game/v1"
	"google.golang.org/grpc"
)

var errGameDown = errors.New("game-server unavailable")

// downGameClient fails every game-server call.
type downGameClient struct{ gamev1.GameServiceClient }

func (downGameClient) GetRoomPlayers(context.Context, *gamev1.GetRoomPlayersRequest, ...grpc.CallOption) (*gamev1.GetRoomPlayersResponse, error) {
	return nil, errGameDown
}

func TestGetRoomPlayerIDs_ReturnsTheGRPCError(t *testing.T) {
	ids, err := getRoomPlayerIDs(context.Background(), downGameClient{}, uuid.New())
	if !errors.Is(err, errGameDown) || ids != nil {
		t.Fatalf("getRoomPlayerIDs = %v, %v; want nil, the gRPC error", ids, err)
	}
}

func TestGetRoomPlayerIDs_SkipsInvalidIDs(t *testing.T) {
	p := uuid.New()
	ids, err := getRoomPlayerIDs(context.Background(), &fakeGameClient{players: []string{"bad", p.String()}}, uuid.New())
	if err != nil || len(ids) != 1 || ids[0] != p {
		t.Fatalf("getRoomPlayerIDs = %v, %v; want [%s]", ids, err, p)
	}
}
