package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
)

// touchFailStore fails TouchLastMoveAt and records the call.
type touchFailStore struct {
	store.Store
	touched bool
}

func (s *touchFailStore) TouchLastMoveAt(context.Context, uuid.UUID) error {
	s.touched = true
	return errors.New("db down")
}

// OnAllReady tolerates a failed last_move_at touch and an unreadable state:
// the game has started either way, and no bot is fired from a state it
// cannot read.
func TestOnAllReady_ToleratesStoreAndStateErrors(t *testing.T) {
	st := &touchFailStore{}
	svc := runtime.New(st, nil, nil, nil, nil)

	svc.OnAllReady(context.Background(), store.GameSession{
		ID:     uuid.New(),
		RoomID: uuid.New(),
		State:  []byte("{not json"),
	}, nil)

	if !st.touched {
		t.Fatal("last_move_at not touched")
	}
}
