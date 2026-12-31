package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
)

// --- ParseRedisOpt tests -----------------------------------------------------

func TestParseRedisOpt_Standard(t *testing.T) {
	addr, pass, err := ParseRedisOpt("redis://localhost:6379")
	if err != nil {
		t.Fatalf("ParseRedisOpt: %v", err)
	}
	if addr != "localhost:6379" {
		t.Errorf("expected localhost:6379, got %s", addr)
	}
	if pass != "" {
		t.Errorf("expected empty password, got %s", pass)
	}
}

func TestParseRedisOpt_NoPort(t *testing.T) {
	addr, _, err := ParseRedisOpt("redis://myhost")
	if err != nil {
		t.Fatalf("ParseRedisOpt: %v", err)
	}
	if addr != "myhost:6379" {
		t.Errorf("expected myhost:6379, got %s", addr)
	}
}

func TestParseRedisOpt_CustomPort(t *testing.T) {
	addr, _, err := ParseRedisOpt("redis://redis.internal:6380")
	if err != nil {
		t.Fatalf("ParseRedisOpt: %v", err)
	}
	if addr != "redis.internal:6380" {
		t.Errorf("expected redis.internal:6380, got %s", addr)
	}
}

func TestParseRedisOpt_WithPassword(t *testing.T) {
	addr, pass, err := ParseRedisOpt("redis://:secret@redis:6379")
	if err != nil {
		t.Fatalf("ParseRedisOpt: %v", err)
	}
	if addr != "redis:6379" {
		t.Errorf("expected redis:6379, got %s", addr)
	}
	if pass != "secret" {
		t.Errorf("expected password 'secret', got %s", pass)
	}
}

// --- timerPayload/taskID tests -----------------------------------------------

func TestTurnTaskID(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	got := turnTaskID(id, 7)
	want := "timer:session:11111111-1111-1111-1111-111111111111:7"
	if got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}

func TestReadyTaskID(t *testing.T) {
	id := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	got := readyTaskID(id)
	want := "timer:ready:22222222-2222-2222-2222-222222222222"
	if got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}

// --- ResumePenalty constant --------------------------------------------------

func TestResumePenalty_Value(t *testing.T) {
	if ResumePenalty != 0.4 {
		t.Errorf("expected ResumePenalty 0.4, got %f", ResumePenalty)
	}
}

// --- stubRegistry for TimerHandlers tests ------------------------------------

type stubReg struct{}

func (stubReg) Get(_ string) (engine.Game, error) {
	return nil, fmt.Errorf("game not found")
}

// newTimerHandlersForTest creates a TimerHandlers wired to a FakeStore + stub registry.
func newTimerHandlersForTest(t *testing.T) (*TimerHandlers, *testutil.FakeStore) {
	t.Helper()
	fs := testutil.NewFakeStore()
	h := NewTimerHandlers(nil, nil, fs, nil, nil, stubReg{})
	return h, fs
}

// makeTestSession creates a minimal session in the FakeStore for timeout tests.
func makeTestSession(t *testing.T, fs *testutil.FakeStore) store.GameSession {
	t.Helper()
	ctx := context.Background()
	p1, _ := fs.CreatePlayer(ctx, "timeout_p1")
	p2, _ := fs.CreatePlayer(ctx, "timeout_p2")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	return session
}

// --- onTimeout guard tests ---------------------------------------------------

func TestOnTimeout_SkipsFinishedSession(t *testing.T) {
	h, fs := newTimerHandlersForTest(t)
	ctx := context.Background()
	session := makeTestSession(t, fs)
	_ = fs.FinishSession(ctx, session.ID)

	// Should be a no-op — session is already finished.
	h.onTimeout(ctx, session.ID, &session.MoveCount)

	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.FinishedAt == nil {
		t.Error("session should still be finished")
	}
}

func TestOnTimeout_SkipsSuspendedSession(t *testing.T) {
	h, fs := newTimerHandlersForTest(t)
	ctx := context.Background()
	session := makeTestSession(t, fs)
	_ = fs.SuspendSession(ctx, session.ID, "pause_vote")

	// Should be a no-op — session is suspended.
	h.onTimeout(ctx, session.ID, &session.MoveCount)

	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.SuspendedAt == nil {
		t.Error("session should still be suspended")
	}
	if refetched.FinishedAt != nil {
		t.Error("suspended session should NOT be finished by timeout")
	}
}

func TestOnTimeout_SkipsNonExistentSession(t *testing.T) {
	h, _ := newTimerHandlersForTest(t)
	// Should not panic on unknown session.
	h.onTimeout(context.Background(), uuid.New(), nil)
}

func TestOnReadyTimeout_SkipsSuspendedSession(t *testing.T) {
	h, fs := newTimerHandlersForTest(t)
	ctx := context.Background()
	session := makeTestSession(t, fs)
	_ = fs.SuspendSession(ctx, session.ID, "pause_vote")

	// Should be a no-op — session is suspended.
	h.onReadyTimeout(ctx, session.ID)

	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.SuspendedAt == nil {
		t.Error("session should still be suspended")
	}
	if refetched.FinishedAt != nil {
		t.Error("suspended session should NOT be finished by ready timeout")
	}
}

// --- deleteTask error classification ------------------------------------------

func TestIsDeleteFailure(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		// Inspector.DeleteTask wraps the sentinels as fmt.Errorf("asynq: %w", ...).
		{"wrapped task not found", fmt.Errorf("asynq: %w", asynq.ErrTaskNotFound), false},
		{"wrapped queue not found", fmt.Errorf("asynq: %w", asynq.ErrQueueNotFound), false},
		{"other", errors.New("cannot delete task in active state"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDeleteFailure(tc.err); got != tc.want {
				t.Errorf("isDeleteFailure(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestIsStaleTurnTimeout(t *testing.T) {
	now := time.Now()
	secs := 30
	session := store.GameSession{MoveCount: 4, TurnTimeoutSecs: &secs}
	four, three := 4, 3

	if isStaleTurnTimeout(session, &four, now) {
		t.Error("timer for the current turn must not be stale")
	}
	if !isStaleTurnTimeout(session, &three, now) {
		t.Error("timer for a previous turn must be stale")
	}

	// Tasks without a move count fall back to the turn deadline.
	session.LastMoveAt = now.Add(-10 * time.Second)
	if !isStaleTurnTimeout(session, nil, now) {
		t.Error("legacy timer before the deadline must be stale")
	}
	session.LastMoveAt = now.Add(-31 * time.Second)
	if isStaleTurnTimeout(session, nil, now) {
		t.Error("legacy timer past the deadline must apply")
	}
}
