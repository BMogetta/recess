package runtime_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
)

// timerOnlyGame accepts its timeout payload only when the runtime marks the
// move as coming from the turn timer.
type timerOnlyGame struct{ stubGame }

func (g *timerOnlyGame) ValidateMove(_ engine.GameState, move engine.Move) error {
	if _, ok := move.Payload["timeout_action"]; ok && !move.FromTurnTimer {
		return errors.New("timeout from client")
	}
	return nil
}

func TestTurnTimeout_MarksMoveAsFromTimer(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseTurn}
	reg := &fakeRegistry{&timerOnlyGame{}}
	svc := runtime.New(st, reg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	timer := &noopTimer{}
	svc.SetTimer(timer)
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), st, nil, timer, reg)

	gs, pids := seedTimerSession(t, fs, "stub", 2)

	// A client sending the timeout payload is refused.
	first, err := uuid.Parse(string(pids[0]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyMove(context.Background(), gs.ID, first, map[string]any{"timeout_action": "lose_turn"}); err == nil {
		t.Fatal("client timeout payload was accepted")
	}

	// The turn timer applies the same payload.
	if err := h.HandleTurnTimeout(context.Background(), makeTask("timer:turn", gs.ID)); err != nil {
		t.Fatalf("HandleTurnTimeout: %v", err)
	}
	if fs.Sessions[gs.ID].MoveCount != 1 {
		t.Fatalf("move count = %d, want the timer move applied", fs.Sessions[gs.ID].MoveCount)
	}
}
