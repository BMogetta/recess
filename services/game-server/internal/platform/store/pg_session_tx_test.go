package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/recess/game-server/internal/platform/store"
)

// StartGame creates the session and marks the room in progress in one
// transaction, so a failed start leaves no session row behind. That needs
// CreateGameSession to run inside the transaction it is given.
func TestCreateGameSession_RollsBackWithTx(t *testing.T) {
	_, roleDSN := newRoleDB(t)
	ctx := context.Background()
	s, err := store.New(ctx, roleDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	_, _, room := setupRoom(t, s)

	errFail := errors.New("status update failed")
	err = s.WithTx(ctx, func(tx store.Store) error {
		if _, err := tx.CreateGameSession(ctx, room.ID, room.GameID, []byte(`{}`), nil, store.SessionModeRanked); err != nil {
			return err
		}
		return errFail
	})
	if !errors.Is(err, errFail) {
		t.Fatalf("WithTx: %v", err)
	}
	if gs, err := s.GetActiveSessionByRoom(ctx, room.ID); err == nil {
		t.Errorf("session %s survived the rolled-back transaction", gs.ID)
	}
}
