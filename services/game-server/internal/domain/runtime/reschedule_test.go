package runtime_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
)

// delayTimer records the delay each turn timer was armed with.
type delayTimer struct {
	noopTimer
	delays map[uuid.UUID]time.Duration
}

func (t *delayTimer) Schedule(s store.GameSession) {
	t.delays[s.ID] = time.Duration(*s.TurnTimeoutSecs) * time.Second
}
func (t *delayTimer) ScheduleIn(s store.GameSession, d time.Duration) { t.delays[s.ID] = d }

// A restart must not extend a live turn: the timer is re-armed with the time
// left since last_move_at, not with the full turn timeout.
func TestReschedulePending_UsesRemainingTime(t *testing.T) {
	fs := testutil.NewFakeStore()
	gs, pids := seedTimerSession(t, fs, "stub", 2)
	timeout := 60
	gs.TurnTimeoutSecs = &timeout
	gs.LastMoveAt = time.Now().Add(-45 * time.Second)
	gs.ReadyPlayers = []string{string(pids[0]), string(pids[1])}
	fs.Sessions[gs.ID] = gs

	timer := &delayTimer{delays: map[uuid.UUID]time.Duration{}}
	reg := &fakeRegistry{&stubGame{}}
	svc := runtime.New(fs, reg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), fs, nil, timer, reg)

	h.ReschedulePending(context.Background())

	got, ok := timer.delays[gs.ID]
	if !ok {
		t.Fatal("turn timer not re-armed")
	}
	if got > 16*time.Second || got < 10*time.Second {
		t.Errorf("re-armed with %s, want about 15s (60s turn, 45s already used)", got)
	}
}

// A session still in its ready check has no turn to time: a restart must not
// arm a turn timer that could time out a player before the game starts.
func TestReschedulePending_SkipsReadyCheck(t *testing.T) {
	fs := testutil.NewFakeStore()
	gs, pids := seedTimerSession(t, fs, "stub", 2)
	timeout := 60
	gs.TurnTimeoutSecs = &timeout
	gs.ReadyPlayers = []string{string(pids[0])}
	fs.Sessions[gs.ID] = gs

	timer := &delayTimer{delays: map[uuid.UUID]time.Duration{}}
	reg := &fakeRegistry{&stubGame{}}
	svc := runtime.New(fs, reg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), fs, nil, timer, reg)

	h.ReschedulePending(context.Background())

	if d, ok := timer.delays[gs.ID]; ok {
		t.Errorf("turn timer armed (%s) for a session still in its ready check", d)
	}
}

// The first turn starts when everyone is ready, so a restart during it must
// not count the ready phase against the player on the move.
func TestOnAllReady_StartsFirstTurnClock(t *testing.T) {
	fs := testutil.NewFakeStore()
	gs, _ := seedTimerSession(t, fs, "stub", 2)
	gs.LastMoveAt = time.Now().Add(-50 * time.Second)
	fs.Sessions[gs.ID] = gs

	svc := runtime.New(fs, &fakeRegistry{&stubGame{}}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.OnAllReady(context.Background(), gs, nil)

	after, err := fs.GetGameSession(context.Background(), gs.ID)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(after.LastMoveAt) > 5*time.Second {
		t.Errorf("last_move_at = %s ago, want the moment the game started", time.Since(after.LastMoveAt))
	}
}
