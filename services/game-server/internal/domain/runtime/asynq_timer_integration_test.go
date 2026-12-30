package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	sharedtestutil "github.com/recess/shared/testutil"
)

// startAsynqTimer wires a real AsynqTimer and TimerHandlers to a Redis
// container and runs an asynq server that dispatches turn and ready timeouts.
func startAsynqTimer(t *testing.T, st store.Store) (*runtime.Service, *runtime.AsynqTimer) {
	t.Helper()
	rdb := sharedtestutil.NewTestRedisContainer(t)
	opt := asynq.RedisClientOpt{Addr: rdb.Options().Addr, DB: rdb.Options().DB}

	client := asynq.NewClient(opt)
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspector(opt)
	t.Cleanup(func() { _ = inspector.Close() })

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := &fakeRegistry{&stubGame{}}
	svc := runtime.New(st, reg, nil, nil, log)
	timer := runtime.NewAsynqTimer(client, inspector)
	svc.SetTimer(timer)
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), st, nil, timer, reg)

	srv := asynq.NewServer(opt, asynq.Config{
		Queues:                   map[string]int{"game": 1},
		Concurrency:              2,
		DelayedTaskCheckInterval: 100 * time.Millisecond,
		Logger:                   quietAsynqLogger{},
	})
	mux := asynq.NewServeMux()
	mux.HandleFunc(runtime.TypeTurnTimeout, h.HandleTurnTimeout)
	mux.HandleFunc(runtime.TypeReadyTimeout, h.HandleReadyTimeout)
	if err := srv.Start(mux); err != nil {
		t.Fatalf("asynq server start: %v", err)
	}
	t.Cleanup(srv.Shutdown)
	return svc, timer
}

type quietAsynqLogger struct{}

func (quietAsynqLogger) Debug(...any) {}
func (quietAsynqLogger) Info(...any)  {}
func (quietAsynqLogger) Warn(...any)  {}
func (quietAsynqLogger) Error(...any) {}
func (quietAsynqLogger) Fatal(...any) {}

// TestAsynqTimer_RearmsAfterNonTerminalTimeouts runs real Asynq against Redis
// and lets two lose_turn timeouts fire back to back. Each timeout runs inside
// the asynq task for the expiring turn, so the timer for the next turn must
// be enqueued under an ID that does not collide with the still-active task.
func TestAsynqTimer_RearmsAfterNonTerminalTimeouts(t *testing.T) {
	if testing.Short() {
		t.Skip("needs a Redis container")
	}
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseTurn}
	gs, pids := seedTimerSession(t, fs, "stub", 2)
	one := 1
	s := fs.Sessions[gs.ID]
	s.TurnTimeoutSecs = &one
	fs.Sessions[gs.ID] = s

	_, timer := startAsynqTimer(t, st)
	timer.Schedule(s)

	deadline := time.Now().Add(15 * time.Second)
	var got store.GameSession
	for time.Now().Before(deadline) {
		got, _ = fs.GetGameSession(context.Background(), gs.ID)
		if got.MoveCount >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.MoveCount < 2 {
		t.Fatalf("expected 2 consecutive timeouts, got move_count=%d", got.MoveCount)
	}
	if got.FinishedAt != nil {
		t.Fatal("lose_turn timeouts must not finish the session")
	}
	var state engine.GameState
	if err := json.Unmarshal(got.State, &state); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if state.CurrentPlayerID != pids[0] && state.CurrentPlayerID != pids[1] {
		t.Fatalf("unexpected current player %q", state.CurrentPlayerID)
	}
}
