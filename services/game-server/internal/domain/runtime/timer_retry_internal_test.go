package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
)

var errTransient = errors.New("connection reset by peer")

// timeoutGame always accepts a move and never ends, unless reject is set.
type timeoutGame struct{ reject bool }

func (timeoutGame) ID() string      { return "tictactoe" }
func (timeoutGame) Name() string    { return "Timeout" }
func (timeoutGame) MinPlayers() int { return 2 }
func (timeoutGame) MaxPlayers() int { return 2 }
func (timeoutGame) Init(p []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: p[0].ID, Data: map[string]any{}}, nil
}
func (g timeoutGame) ValidateMove(engine.GameState, engine.Move) error {
	if g.reject {
		return errors.New("refused")
	}
	return nil
}
func (timeoutGame) ApplyMove(s engine.GameState, _ engine.Move) (engine.GameState, error) {
	return s, nil
}
func (timeoutGame) IsOver(engine.GameState) (bool, engine.Result) { return false, engine.Result{} }
func (timeoutGame) TimeoutMove(string) map[string]any             { return map[string]any{"timeout": true} }

// noTimeoutGame hides TimeoutMove: only engine.Game's methods are promoted.
type noTimeoutGame struct{ engine.Game }

type oneGame struct{ g engine.Game }

func (r oneGame) Get(string) (engine.Game, error) { return r.g, nil }

// failingStore fails its transactions, or its session lookups, while the
// counters last.
type failingStore struct {
	store.Store
	mu          sync.Mutex
	txFails     int
	lookupFails int
}

func (s *failingStore) take(n *int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if *n > 0 {
		*n--
		return true
	}
	return false
}

func (s *failingStore) WithTx(ctx context.Context, fn func(store.Store) error) error {
	if s.take(&s.txFails) {
		return errTransient
	}
	return s.Store.WithTx(ctx, fn)
}

func (s *failingStore) GetGameSession(ctx context.Context, id uuid.UUID) (store.GameSession, error) {
	if s.take(&s.lookupFails) {
		return store.GameSession{}, errTransient
	}
	return s.Store.GetGameSession(ctx, id)
}

type recordingTimer struct {
	mu    sync.Mutex
	armed []time.Duration
}

func (t *recordingTimer) Schedule(store.GameSession) {}
func (t *recordingTimer) ScheduleIn(_ store.GameSession, d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.armed = append(t.armed, d)
}
func (t *recordingTimer) Cancel(store.GameSession)               {}
func (t *recordingTimer) ScheduleReady(uuid.UUID, time.Duration) {}
func (t *recordingTimer) CancelReady(uuid.UUID)                  {}

func newRetryHandlers(st store.Store, g engine.Game) (*TimerHandlers, *recordingTimer) {
	reg := oneGame{g}
	timer := &recordingTimer{}
	svc := New(st, reg, nil, nil, nil)
	return NewTimerHandlers(svc, ws.NewHub(), st, nil, timer, reg), timer
}

func sessionWithCurrent(t *testing.T, fs *testutil.FakeStore, current string) store.GameSession {
	t.Helper()
	s := makeTestSession(t, fs)
	if current != "" {
		state, _ := json.Marshal(engine.GameState{CurrentPlayerID: engine.PlayerID(current), Data: map[string]any{}})
		got := fs.Sessions[s.ID]
		got.State = state
		fs.Sessions[s.ID] = got
		s = got
	}
	return s
}

func TestRetryableMoveError(t *testing.T) {
	final := []error{errStaleTurn, ErrGameOver, ErrSessionNotFound, ErrSuspended,
		fmt.Errorf("%w: x", ErrInvalidMove), ErrNotYourTurn, ErrAlreadyCommitted,
		ErrGameNotFound, fmt.Errorf("tx: %w", store.ErrSessionFinished)}
	for _, err := range final {
		if retryableMoveError(err) {
			t.Errorf("%v must not be retried", err)
		}
	}
	if !retryableMoveError(errTransient) {
		t.Error("a store error must be retried")
	}
}

// Failures a retry cannot fix complete the task instead of retrying it.
func TestOnTimeout_PermanentFailuresAreNoOps(t *testing.T) {
	cases := []struct {
		name    string
		game    engine.Game
		current string
		state   []byte
	}{
		{"corrupt state", timeoutGame{}, "", []byte("{")},
		{"game without timeout moves", noTimeoutGame{timeoutGame{}}, "", nil},
		{"player id that is not a uuid", timeoutGame{}, "not-a-uuid", nil},
		{"refused timeout move", timeoutGame{reject: true}, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := testutil.NewFakeStore()
			h, _ := newRetryHandlers(fs, tc.game)
			s := sessionWithCurrent(t, fs, tc.current)
			if tc.state != nil {
				got := fs.Sessions[s.ID]
				got.State = tc.state
				fs.Sessions[s.ID] = got
			}
			if err := h.onTimeout(context.Background(), s.ID, &s.MoveCount); err != nil {
				t.Fatalf("onTimeout = %v, want nil", err)
			}
		})
	}
	t.Run("unknown game", func(t *testing.T) {
		h, fs := newTimerHandlersForTest(t)
		s := makeTestSession(t, fs)
		if err := h.onTimeout(context.Background(), s.ID, &s.MoveCount); err != nil {
			t.Fatalf("onTimeout = %v, want nil", err)
		}
	})
}

// A timeout move whose commit fails is retried, and the retry ends the turn.
func TestOnTimeout_FailedCommitIsRetried(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &failingStore{Store: fs, txFails: 1}
	h, _ := newRetryHandlers(st, timeoutGame{})
	s := makeTestSession(t, fs)

	if err := h.onTimeout(context.Background(), s.ID, &s.MoveCount); !errors.Is(err, errTransient) {
		t.Fatalf("first attempt = %v, want the commit error", err)
	}
	if err := h.onTimeout(context.Background(), s.ID, &s.MoveCount); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := fs.Sessions[s.ID].MoveCount; got != s.MoveCount+1 {
		t.Fatalf("move_count = %d, want %d", got, s.MoveCount+1)
	}
}

// A turn that ran out while the server was down and fails on restart is
// re-armed, so the timeout is not lost.
func TestExpiredTurnTimeout_RearmsOnTransientError(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &failingStore{Store: fs, lookupFails: 1}
	h, timer := newRetryHandlers(st, timeoutGame{})
	s := makeTestSession(t, fs)

	h.expiredTurnTimeout(context.Background(), s)
	if len(timer.armed) != 1 || timer.armed[0] != expiredTurnRetryDelay {
		t.Fatalf("re-armed %v, want one timer in %v", timer.armed, expiredTurnRetryDelay)
	}
	h.expiredTurnTimeout(context.Background(), s)
	if len(timer.armed) != 1 {
		t.Fatalf("a successful timeout must not re-arm, got %v", timer.armed)
	}
}

// On startup, a turn that ran out while the server was down is timed out
// at once, and re-armed when that fails on a transient error.
func TestReschedulePending_RearmsFailedExpiredTurn(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &failingStore{Store: fs, lookupFails: 1}
	h, timer := newRetryHandlers(st, timeoutGame{})
	s := makeTestSession(t, fs)
	players, _ := fs.ListRoomPlayers(context.Background(), s.RoomID)
	secs := 30
	got := fs.Sessions[s.ID]
	got.TurnTimeoutSecs = &secs
	got.LastMoveAt = time.Now().Add(-time.Hour)
	for _, p := range players {
		got.ReadyPlayers = append(got.ReadyPlayers, p.PlayerID.String())
	}
	fs.Sessions[s.ID] = got

	h.ReschedulePending(context.Background())

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		timer.mu.Lock()
		n := len(timer.armed)
		timer.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the failed expired turn timeout was not re-armed")
}

func TestOnReadyTimeout_TransientErrors(t *testing.T) {
	t.Run("session lookup", func(t *testing.T) {
		fs := testutil.NewFakeStore()
		st := &failingStore{Store: fs, lookupFails: 1}
		h, _ := newRetryHandlers(st, timeoutGame{})
		s := makeTestSession(t, fs)
		if err := h.onReadyTimeout(context.Background(), s.ID); !errors.Is(err, errTransient) {
			t.Fatalf("onReadyTimeout = %v, want the lookup error", err)
		}
	})
	t.Run("finish transaction", func(t *testing.T) {
		fs := testutil.NewFakeStore()
		st := &failingStore{Store: fs, txFails: 1}
		h, _ := newRetryHandlers(st, timeoutGame{})
		s := makeTestSession(t, fs)
		if err := h.onReadyTimeout(context.Background(), s.ID); !errors.Is(err, errTransient) {
			t.Fatalf("onReadyTimeout = %v, want the transaction error", err)
		}
		if err := h.onReadyTimeout(context.Background(), s.ID); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if fs.Sessions[s.ID].FinishedAt == nil {
			t.Fatal("the retry did not end the session")
		}
		// Finished now: the same task again is a no-op.
		if err := h.onReadyTimeout(context.Background(), s.ID); err != nil {
			t.Fatalf("after finish: %v", err)
		}
	})
	t.Run("missing session", func(t *testing.T) {
		fs := testutil.NewFakeStore()
		h, _ := newRetryHandlers(fs, timeoutGame{})
		if err := h.onReadyTimeout(context.Background(), uuid.New()); err != nil {
			t.Fatalf("onReadyTimeout = %v, want nil", err)
		}
	})
}
