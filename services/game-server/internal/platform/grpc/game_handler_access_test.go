package grpchandler

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/testutil"
	gamev1 "github.com/recess/shared/proto/game/v1"
)

// failingSettingsStore fails the room settings read behind IsParticipant.
type failingSettingsStore struct{ *testutil.FakeStore }

func (failingSettingsStore) GetRoomSettings(context.Context, uuid.UUID) (map[string]string, error) {
	return nil, errors.New("db down")
}

// A store failure fails closed with Internal; Unavailable is kept for
// user-service.
func TestIsParticipant_StoreErrorIsInternal(t *testing.T) {
	st := failingSettingsStore{testutil.NewFakeStore()}
	h := &GameHandler{st: st, lobbySvc: lobby.New(st, nil, lobby.WithFriends(func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		return lobby.ActivityFriends{}, nil
	}))}
	_, err := h.IsParticipant(context.Background(), &gamev1.IsParticipantRequest{
		RoomId:   uuid.NewString(),
		PlayerId: uuid.NewString(),
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("err = %v, want Internal", err)
	}
}
