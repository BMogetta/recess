package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	sharedtestutil "github.com/recess/shared/testutil"
)

var errConnReset = errors.New("connection reset by peer")

// flakyStore fails the next N calls of some reads with a transient error,
// then behaves like the wrapped store.
type flakyStore struct {
	store.Store
	mu             sync.Mutex
	sessionFails   int
	configFails    int
	playersFails   int
	sessionLookups atomic.Int32
}

func (s *flakyStore) take(n *int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if *n > 0 {
		*n--
		return true
	}
	return false
}

func (s *flakyStore) GetGameSession(ctx context.Context, id uuid.UUID) (store.GameSession, error) {
	s.sessionLookups.Add(1)
	if s.take(&s.sessionFails) {
		return store.GameSession{}, errConnReset
	}
	return s.Store.GetGameSession(ctx, id)
}

func (s *flakyStore) GetGameConfig(ctx context.Context, gameID string) (store.GameConfig, error) {
	if s.take(&s.configFails) {
		return store.GameConfig{}, errConnReset
	}
	return s.Store.GetGameConfig(ctx, gameID)
}

func (s *flakyStore) ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]store.RoomPlayer, error) {
	if s.take(&s.playersFails) {
		return nil, errConnReset
	}
	return s.Store.ListRoomPlayers(ctx, roomID)
}

// A transient store error while a turn timer fires returns an error, so
// Asynq retries the task, and the retry ends the turn.
func TestHandleTurnTimeout_TransientErrorIsRetried(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flaky func(*flakyStore)
	}{
		{"session lookup", func(s *flakyStore) { s.sessionFails = 1 }},
		{"game config", func(s *flakyStore) { s.configFails = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := testutil.NewFakeStore()
			st := &flakyStore{Store: &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseTurn}}
			tc.flaky(st)
			h, _ := newTimerHandlers(st, store.PenaltyLoseTurn)
			gs, pids := seedTimerSession(t, fs, "stub", 2)
			task := makeTurnTask(gs.ID, gs.MoveCount)

			if err := h.HandleTurnTimeout(context.Background(), task); !errors.Is(err, errConnReset) {
				t.Fatalf("first attempt: err = %v, want the store error", err)
			}
			if fs.Sessions[gs.ID].MoveCount != gs.MoveCount {
				t.Fatal("a failed attempt must not change the session")
			}
			if err := h.HandleTurnTimeout(context.Background(), task); err != nil {
				t.Fatalf("retry: %v", err)
			}
			var state engine.GameState
			_ = json.Unmarshal(fs.Sessions[gs.ID].State, &state)
			if state.CurrentPlayerID == pids[0] {
				t.Fatal("the retry did not end the timed-out turn")
			}
			// Once the turn is over, the same task is a no-op.
			if err := h.HandleTurnTimeout(context.Background(), task); err != nil {
				t.Fatalf("stale retry: %v", err)
			}
		})
	}
}

func TestHandleReadyTimeout_TransientErrorIsRetried(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &flakyStore{Store: fs, playersFails: 1}
	h, _ := newTimerHandlers(st, "")
	gs, pids := seedTimerSession(t, fs, "stub", 2)
	s := fs.Sessions[gs.ID]
	s.ReadyPlayers = []string{string(pids[0])}
	fs.Sessions[gs.ID] = s

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); !errors.Is(err, errConnReset) {
		t.Fatalf("first attempt: err = %v, want the store error", err)
	}
	if fs.Sessions[gs.ID].FinishedAt != nil {
		t.Fatal("a failed attempt must not finish the session")
	}
	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if fs.Sessions[gs.ID].FinishedAt == nil {
		t.Fatal("the retry did not end the session")
	}
}

// A bot turn that fails on a store error is played again, and the bot moves.
func TestMaybeFireBot_RetriesAfterTransientError(t *testing.T) {
	runtime.SetBotTurnRetryDelay(t, 10*time.Millisecond)
	fs := testutil.NewFakeStore()
	st := &flakyStore{Store: fs, sessionFails: 1}
	svc := runtime.New(st, &fakeRegistry{game: &stubTicTacToe{}}, nil, nil, nil)
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	svc.RegisterBot(makeBotPlayer(t, botID))

	svc.MaybeFireBot(context.Background(), nil, session.ID, botID)

	if got := waitForMoves(fs, session.ID, 1, 5*time.Second); got < 1 {
		t.Fatal("the bot never moved after a transient store error")
	}
}

// A bot turn that keeps failing is given up after BotTurnMaxRetries
// retries instead of looping forever.
func TestMaybeFireBot_GivesUpAfterMaxRetries(t *testing.T) {
	runtime.SetBotTurnRetryDelay(t, time.Millisecond)
	fs := testutil.NewFakeStore()
	st := &flakyStore{Store: fs, sessionFails: 1 << 30}
	svc := runtime.New(st, &fakeRegistry{game: &stubTicTacToe{}}, nil, nil, nil)
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	svc.RegisterBot(makeBotPlayer(t, botID))

	svc.MaybeFireBot(context.Background(), nil, session.ID, botID)

	want := int32(runtime.BotTurnMaxRetries + 1)
	deadline := time.Now().Add(5 * time.Second)
	for st.sessionLookups.Load() < want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	for runtime.BotTurnInFlight(svc, session.ID) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if got := st.sessionLookups.Load(); got != want {
		t.Fatalf("bot turn attempts = %d, want %d", got, want)
	}
}

// A bot turn on a session that is gone, or whose state cannot be read, is
// not retried: a retry cannot fix either.
func TestMaybeFireBot_PermanentFailuresAreNotRetried(t *testing.T) {
	runtime.SetBotTurnRetryDelay(t, time.Millisecond)
	for _, tc := range []struct {
		name    string
		corrupt bool
	}{{"missing session", false}, {"corrupt state", true}} {
		t.Run(tc.name, func(t *testing.T) {
			fs := testutil.NewFakeStore()
			st := &flakyStore{Store: fs}
			svc := runtime.New(st, &fakeRegistry{game: &stubTicTacToe{}}, nil, nil, nil)
			botID := uuid.New()
			svc.RegisterBot(makeBotPlayer(t, botID))
			sessionID := uuid.New()
			if tc.corrupt {
				s := makeActiveSession(t, fs, botID)
				s.State = []byte("{")
				fs.Sessions[s.ID] = s
				sessionID = s.ID
			}

			svc.MaybeFireBot(context.Background(), nil, sessionID, botID)
			deadline := time.Now().Add(5 * time.Second)
			for runtime.BotTurnInFlight(svc, sessionID) && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			time.Sleep(50 * time.Millisecond)
			if got := st.sessionLookups.Load(); got != 1 {
				t.Fatalf("session lookups = %d, want 1 (no retry)", got)
			}
		})
	}
}

// The final move's game_over event and the persisted replay survive a
// client that disconnects right after the move: the request context is
// already cancelled when the end-of-game writes run.
func TestApplyMove_FinalMoveOnCancelledRequestPersistsEvents(t *testing.T) {
	rdb, _ := sharedtestutil.NewTestRedis(t)
	fs := testutil.NewFakeStore()
	var (
		mu        sync.Mutex
		persisted []store.CreateSessionEventParams
	)
	fs.OnBulkCreateSessionEvents = func(_ context.Context, p []store.CreateSessionEventParams) error {
		mu.Lock()
		defer mu.Unlock()
		persisted = append(persisted, p...)
		return nil
	}
	winner := engine.PlayerID(uuid.New().String())
	game := &winningGame{winner: winner}
	svc := runtime.New(fs, &fakeRegistry{game}, events.New(rdb, fs), nil, nil)

	p1 := engine.PlayerID(uuid.New().String())
	state, _ := game.Init([]engine.Player{{ID: p1}, {ID: winner}})
	stateJSON, _ := json.Marshal(state)
	gs, _ := fs.CreateGameSession(context.Background(), uuid.New(), game.ID(), stateJSON, nil, store.SessionModeCasual)
	player, _ := uuid.Parse(string(p1))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := svc.ApplyMove(ctx, gs.ID, player, map[string]any{})
	if err != nil || !result.IsOver {
		t.Fatalf("ApplyMove = over %v, %v; want the final move", result.IsOver, err)
	}

	mu.Lock()
	defer mu.Unlock()
	var sawMove, sawGameOver bool
	for _, p := range persisted {
		sawMove = sawMove || p.EventType == string(events.TypeMoveApplied)
		sawGameOver = sawGameOver || p.EventType == string(events.TypeGameOver)
	}
	if !sawMove || !sawGameOver {
		t.Fatalf("persisted events = %+v; want the final move and game_over", persisted)
	}
	if n, _ := rdb.Exists(context.Background(), "events:session:"+gs.ID.String()).Result(); n != 0 {
		t.Fatal("the live event stream was not persisted and deleted")
	}
}
