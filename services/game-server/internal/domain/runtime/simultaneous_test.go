package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	"github.com/recess/game-server/internal/testutil/simgame"
	sharedws "github.com/recess/shared/ws"
)

// --- Helpers -----------------------------------------------------------------

// phaseTimer records timer calls by move count. Safe for concurrent use:
// bot turns run in goroutines.
type phaseTimer struct {
	mu        sync.Mutex
	scheduled []int
	delayed   map[int]time.Duration
	cancelled []int
}

func (t *phaseTimer) Schedule(s store.GameSession) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.scheduled = append(t.scheduled, s.MoveCount)
}
func (t *phaseTimer) ScheduleIn(s store.GameSession, d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.delayed == nil {
		t.delayed = map[int]time.Duration{}
	}
	t.delayed[s.MoveCount] = d
}
func (t *phaseTimer) Cancel(s store.GameSession) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cancelled = append(t.cancelled, s.MoveCount)
}
func (t *phaseTimer) ScheduleReady(uuid.UUID, time.Duration) {}
func (t *phaseTimer) CancelReady(uuid.UUID)                  {}

func (t *phaseTimer) snapshot() (scheduled, cancelled []int, delayed map[int]time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := map[int]time.Duration{}
	for k, v := range t.delayed {
		d[k] = v
	}
	return slices.Clone(t.scheduled), slices.Clone(t.cancelled), d
}

type simEnv struct {
	fs      *testutil.FakeStore
	svc     *runtime.Service
	timer   *phaseTimer
	game    simgame.Game
	session store.GameSession
	players []uuid.UUID
}

// newSimEnv seats humans then bots (in that seat order) at a simgame session
// with a 30s turn timeout.
func newSimEnv(t *testing.T, game simgame.Game, humans, bots int) *simEnv {
	t.Helper()
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	svc := runtime.New(fs, &fakeRegistry{game: game}, nil, nil, nil)
	timer := &phaseTimer{}
	svc.SetTimer(timer)

	var ids []uuid.UUID
	for range humans {
		p, _ := fs.CreatePlayer(ctx, "h_"+uuid.NewString()[:8])
		ids = append(ids, p.ID)
	}
	for range bots {
		p, _ := fs.CreateBotPlayer(ctx, "bot:easy:"+uuid.NewString()[:8], "easy")
		ids = append(ids, p.ID)
		cfg, _ := bot.ConfigFromProfile("easy")
		svc.RegisterBot(&bot.BotPlayer{ID: p.ID, GameID: simgame.ID, Adapter: simgame.Adapter{}, Config: cfg})
	}
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: simgame.ID, OwnerID: ids[0], MaxPlayers: len(ids),
	})
	players := make([]engine.Player, len(ids))
	for i, id := range ids {
		_ = fs.AddPlayerToRoom(ctx, room.ID, id, i)
		players[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	state, err := game.Init(players)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	raw, _ := json.Marshal(state)
	secs := 30
	gs, _ := fs.CreateGameSession(ctx, room.ID, simgame.ID, raw, &secs, store.SessionModeCasual)
	// The ready check is over: everyone is ready.
	for _, id := range ids {
		_, _ = fs.VoteReady(ctx, gs.ID, id)
	}
	gs, _ = fs.GetGameSession(ctx, gs.ID)
	return &simEnv{fs: fs, svc: svc, timer: timer, game: game, session: gs, players: ids}
}

func (e *simEnv) commit(t *testing.T, i, pick int) runtime.MoveResult {
	t.Helper()
	res, err := e.svc.ApplyMove(context.Background(), e.session.ID, e.players[i], map[string]any{"pick": float64(pick)})
	if err != nil {
		t.Fatalf("player %d commit: %v", i, err)
	}
	return res
}

func (e *simEnv) state(t *testing.T) (store.GameSession, engine.GameState) {
	t.Helper()
	gs, err := e.fs.GetGameSession(context.Background(), e.session.ID)
	if err != nil {
		t.Fatalf("GetGameSession: %v", err)
	}
	var st engine.GameState
	if err := json.Unmarshal(gs.State, &st); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	return gs, st
}

func (e *simEnv) moves(t *testing.T) []store.Move {
	t.Helper()
	moves, _ := e.fs.ListSessionMoves(context.Background(), e.session.ID, 200, 0)
	return moves
}

func (e *simEnv) pid(i int) engine.PlayerID { return engine.PlayerID(e.players[i].String()) }

func (e *simEnv) timerHandlers() *runtime.TimerHandlers {
	return runtime.NewTimerHandlers(e.svc, ws.NewHub(), e.fs, nil, e.timer, &fakeRegistry{game: e.game})
}

func turnTask(sessionID uuid.UUID, moveCount int) *asynq.Task {
	payload, _ := json.Marshal(map[string]any{"session_id": sessionID.String(), "move_count": moveCount})
	return asynq.NewTask(runtime.TypeTurnTimeout, payload)
}

func movePlayers(moves []store.Move) []uuid.UUID {
	out := make([]uuid.UUID, len(moves))
	for i, m := range moves {
		out[i] = m.PlayerID
	}
	return out
}

// --- Commit and reveal ---------------------------------------------------------

// Commits are held without touching the state or the move log; the last
// one reveals every move in SimultaneousPlayers order, one move each.
func TestSimultaneous_AllCommitThenRevealInOrder(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 3, 0)

	r := e.commit(t, 2, 3)
	if r.CommittedBy == nil || *r.CommittedBy != e.players[2] {
		t.Fatalf("CommittedBy = %v, want player 2", r.CommittedBy)
	}
	if r.Phase == nil || !slices.Equal(r.Phase.Committed, []engine.PlayerID{e.pid(2)}) ||
		!slices.Equal(r.Phase.Pending, []engine.PlayerID{e.pid(0), e.pid(1)}) {
		t.Fatalf("phase after first commit = %+v", r.Phase)
	}
	r = e.commit(t, 0, 1)
	if r.CommittedBy == nil || r.IsOver {
		t.Fatalf("second commit should be held, got %+v", r)
	}

	gs, st := e.state(t)
	if gs.MoveCount != 0 || len(e.moves(t)) != 0 {
		t.Fatalf("held commits changed the session: move_count %d, moves %d", gs.MoveCount, len(e.moves(t)))
	}
	if len(simgame.Applied(st)) != 0 {
		t.Fatal("held commits reached the game state")
	}

	r = e.commit(t, 1, 2)
	if r.CommittedBy != nil {
		t.Fatal("the last commit must reveal, not hold")
	}
	if got, want := simgame.Applied(r.State), []engine.PlayerID{e.pid(0), e.pid(1), e.pid(2)}; !slices.Equal(got, want) {
		t.Errorf("apply order = %v, want seat order %v", got, want)
	}
	for i, want := range []float64{1, 2, 3} {
		if got := simgame.Score(r.State, e.pid(i)); got != want {
			t.Errorf("player %d score = %v, want %v", i, got, want)
		}
	}
	moves := e.moves(t)
	if !slices.Equal(movePlayers(moves), e.players) {
		t.Errorf("move log players = %v, want %v", movePlayers(moves), e.players)
	}
	for i, m := range moves {
		if m.MoveNumber != i+1 {
			t.Errorf("move %d has number %d", i, m.MoveNumber)
		}
	}
	if r.Session.MoveCount != 3 {
		t.Errorf("move_count after reveal = %d, want 3", r.Session.MoveCount)
	}
	if r.Phase == nil || r.Phase.PhaseID != 3 || len(r.Phase.Pending) != 3 || len(r.Phase.Committed) != 0 {
		t.Errorf("next phase = %+v, want phase 3 with everyone pending", r.Phase)
	}
	if left, _ := e.fs.ListSimultaneousCommits(context.Background(), e.session.ID, 0); len(left) != 0 {
		t.Errorf("revealed commits left behind: %d", len(left))
	}

	// The move log replays to the revealed state.
	replayed, err := e.svc.GetStateAt(context.Background(), e.session.ID, 3)
	if err != nil {
		t.Fatalf("GetStateAt: %v", err)
	}
	a, _ := json.Marshal(replayed.Data)
	b, _ := json.Marshal(r.State.Data)
	if string(a) != string(b) {
		t.Errorf("replay differs from reveal:\n%s\n%s", a, b)
	}
}

func TestSimultaneous_RevealEndsGame(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 1}, 2, 0)
	e.commit(t, 0, 3)
	r := e.commit(t, 1, 1)
	if !r.IsOver || r.Result == nil || r.Result.WinnerID == nil || *r.Result.WinnerID != e.pid(0) {
		t.Fatalf("expected player 0 to win, got %+v", r.Result)
	}
	if r.Phase != nil {
		t.Error("a finished session has no phase")
	}
	if len(e.fs.Outbox) != 1 {
		t.Errorf("expected one game.session.finished, got %d", len(e.fs.Outbox))
	}
	if res, err := e.fs.GetGameResult(context.Background(), e.session.ID); err != nil || res.EndedBy != store.EndedByNormal {
		t.Errorf("result = %+v, %v; want ended_by normal", res, err)
	}
}

// A commit is final: a second one from the same player in the same phase is
// refused and the first one stands.
func TestSimultaneous_DuplicateCommitRejected(t *testing.T) {
	e := newSimEnv(t, simgame.Game{}, 2, 0)
	e.commit(t, 0, 3)
	_, err := e.svc.ApplyMove(context.Background(), e.session.ID, e.players[0], map[string]any{"pick": float64(1)})
	if !errors.Is(err, runtime.ErrAlreadyCommitted) {
		t.Fatalf("second commit: err = %v, want ErrAlreadyCommitted", err)
	}
	r := e.commit(t, 1, 2)
	if got := simgame.Score(r.State, e.pid(0)); got != 3 {
		t.Errorf("player 0 score = %v, want the first commit's 3", got)
	}
}

func TestSimultaneous_RejectsBadCommits(t *testing.T) {
	e := newSimEnv(t, simgame.Game{}, 2, 0)
	ctx := context.Background()

	if _, err := e.svc.ApplyMove(ctx, e.session.ID, uuid.New(), map[string]any{"pick": float64(1)}); !errors.Is(err, runtime.ErrNotYourTurn) {
		t.Errorf("outsider: err = %v, want ErrNotYourTurn", err)
	}
	if _, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"pick": float64(9)}); !errors.Is(err, runtime.ErrInvalidMove) {
		t.Errorf("bad pick: err = %v, want ErrInvalidMove", err)
	}
	if _, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"pick": float64(1), "surrender": true}); !errors.Is(err, runtime.ErrInvalidMove) {
		t.Errorf("reserved key: err = %v, want ErrInvalidMove", err)
	}
	if commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, 0); len(commits) != 0 {
		t.Errorf("refused commits were stored: %d", len(commits))
	}
	_ = e.fs.SuspendSession(ctx, e.session.ID, "pause_vote")
	if _, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"pick": float64(1)}); !errors.Is(err, runtime.ErrSuspended) {
		t.Errorf("paused: err = %v, want ErrSuspended", err)
	}
}

// A commit that names a phase is taken only while that phase is open. One
// made for a phase that was revealed meanwhile is refused with a conflict
// and never lands in the next phase.
func TestSimultaneous_CommitBoundToItsPhase(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 2, 0)
	ctx := context.Background()
	pick := func(n int) map[string]any { return map[string]any{"pick": float64(n)} }

	if _, err := e.svc.ApplyPhaseMove(ctx, e.session.ID, e.players[0], pick(2), 1); !errors.Is(err, runtime.ErrMoveConflict) {
		t.Errorf("a phase not open yet: err = %v, want ErrMoveConflict", err)
	}
	r, err := e.svc.ApplyPhaseMove(ctx, e.session.ID, e.players[0], pick(2), 0)
	if err != nil || r.CommittedBy == nil {
		t.Fatalf("commit for the open phase: %+v, %v", r, err)
	}
	e.commit(t, 1, 3) // no phase: reveals phase 0 as before

	gs, _ := e.state(t)
	if gs.MoveCount != 2 {
		t.Fatalf("move_count after the reveal = %d, want 2", gs.MoveCount)
	}
	if _, err := e.svc.ApplyPhaseMove(ctx, e.session.ID, e.players[1], pick(1), 0); !errors.Is(err, runtime.ErrMoveConflict) {
		t.Fatalf("late commit for phase 0: err = %v, want ErrMoveConflict", err)
	}
	if commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, 2); len(commits) != 0 {
		t.Fatalf("the late commit landed in phase 2: %d commits", len(commits))
	}
	if gs2, _ := e.state(t); gs2.MoveCount != 2 || len(e.moves(t)) != 2 {
		t.Errorf("the refused commit changed the session: move_count %d, moves %d", gs2.MoveCount, len(e.moves(t)))
	}
	if _, err := e.svc.ApplyPhaseMove(ctx, e.session.ID, e.players[1], pick(1), 2); err != nil {
		t.Errorf("commit for phase 2: %v", err)
	}
}

// staleSessionStore answers GetGameSession with a fixed snapshot, as when a
// request read the session just before another request revealed the phase.
// Every other call, the lock included, sees the live store.
type staleSessionStore struct {
	*testutil.FakeStore
	snapshot store.GameSession
}

func (s *staleSessionStore) GetGameSession(context.Context, uuid.UUID) (store.GameSession, error) {
	return s.snapshot, nil
}

// The phase is revealed between the commit's read of the session and its
// lock: the read still shows the named phase open, so the lock is what
// refuses the commit.
func TestSimultaneous_PhaseCommitRefusedAtTheLock(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 2, 0)
	ctx := context.Background()
	before, _ := e.state(t)
	e.commit(t, 0, 2)
	e.commit(t, 1, 3) // reveals phase 0

	stale := runtime.New(&staleSessionStore{FakeStore: e.fs, snapshot: before}, &fakeRegistry{game: e.game}, nil, nil, nil)
	stale.SetTimer(e.timer)
	if _, err := stale.ApplyPhaseMove(ctx, e.session.ID, e.players[1], map[string]any{"pick": float64(1)}, 0); !errors.Is(err, runtime.ErrMoveConflict) {
		t.Fatalf("commit locked after the reveal: err = %v, want ErrMoveConflict", err)
	}
	for _, phase := range []int{0, 2} {
		if commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, phase); len(commits) != 0 {
			t.Errorf("phase %d holds %d commits after the refused one", phase, len(commits))
		}
	}
}

// A move that names a phase is refused on a turn-based step, even from the
// player on the move: the phase it was made for is over.
func TestSimultaneous_PhaseNamedOnTurnBasedStep(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Roll: true}, 2, 0)
	ctx := context.Background()
	if _, err := e.svc.ApplyPhaseMove(ctx, e.session.ID, e.players[0], map[string]any{"roll": true}, 0); !errors.Is(err, runtime.ErrMoveConflict) {
		t.Fatalf("phase move on a turn: err = %v, want ErrMoveConflict", err)
	}
	if gs, _ := e.state(t); gs.MoveCount != 0 {
		t.Fatalf("the refused move was applied: move_count %d", gs.MoveCount)
	}
	if _, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"roll": true}); err != nil {
		t.Fatalf("roll without a phase: %v", err)
	}
}

// A game with phases still enforces the turn outside them.
func TestSimultaneous_TurnBasedStepStillChecksTurn(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Roll: true}, 2, 0)
	ctx := context.Background()
	if _, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[1], map[string]any{"roll": true}); !errors.Is(err, runtime.ErrNotYourTurn) {
		t.Fatalf("roll out of turn: err = %v, want ErrNotYourTurn", err)
	}
	r, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"roll": true})
	if err != nil {
		t.Fatalf("roll: %v", err)
	}
	if r.Phase == nil || r.Phase.PhaseID != 1 || len(r.Phase.Pending) != 2 {
		t.Fatalf("roll should open phase 1 with both pending, got %+v", r.Phase)
	}
	scheduled, cancelled, _ := e.timer.snapshot()
	if !slices.Equal(scheduled, []int{1}) || !slices.Equal(cancelled, []int{0}) {
		t.Errorf("timers after roll: scheduled %v cancelled %v; want the phase deadline at 1", scheduled, cancelled)
	}

	// Commits leave the phase deadline alone; the reveal ends it and arms
	// the next turn.
	e.commit(t, 1, 2)
	if s, c, _ := e.timer.snapshot(); len(s) != 1 || len(c) != 1 {
		t.Errorf("a held commit touched the timer: scheduled %v cancelled %v", s, c)
	}
	r = e.commit(t, 0, 2)
	scheduled, cancelled, _ = e.timer.snapshot()
	if !slices.Equal(scheduled, []int{1, 3}) || !slices.Equal(cancelled, []int{0, 1}) {
		t.Errorf("timers after reveal: scheduled %v cancelled %v", scheduled, cancelled)
	}
	if r.State.CurrentPlayerID != e.pid(1) || r.Phase != nil {
		t.Errorf("after the reveal player 1 rolls: current %q phase %+v", r.State.CurrentPlayerID, r.Phase)
	}
}

// --- Phase deadline -------------------------------------------------------------

// At the deadline every player who did not commit gets the game's default
// move; a second delivery of the same task changes nothing.
func TestSimultaneous_DeadlineAppliesDefaultsOnce(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 3, 0)
	h := e.timerHandlers()
	ctx := context.Background()
	e.commit(t, 1, 3)

	if err := h.HandleTurnTimeout(ctx, turnTask(e.session.ID, 0)); err != nil {
		t.Fatalf("HandleTurnTimeout: %v", err)
	}
	gs, st := e.state(t)
	if gs.MoveCount != 3 {
		t.Fatalf("move_count after deadline = %d, want 3", gs.MoveCount)
	}
	for i, want := range []float64{1, 3, 1} {
		if got := simgame.Score(st, e.pid(i)); got != want {
			t.Errorf("player %d score = %v, want %v", i, got, want)
		}
	}
	moves := e.moves(t)
	if string(moves[0].Payload) != `{"pick":1}` || string(moves[1].Payload) != `{"pick":3}` {
		t.Errorf("recorded payloads %s, %s", moves[0].Payload, moves[1].Payload)
	}
	_, cancelled, _ := e.timer.snapshot()
	if slices.Contains(cancelled, 0) {
		t.Error("the deadline's own task must not be cancelled from its handler")
	}

	// Duplicate delivery (at least once) and a late task for an older phase.
	for range 2 {
		if err := h.HandleTurnTimeout(ctx, turnTask(e.session.ID, 0)); err != nil {
			t.Fatalf("duplicate HandleTurnTimeout: %v", err)
		}
	}
	if gs, _ := e.state(t); gs.MoveCount != 3 || len(e.moves(t)) != 3 {
		t.Errorf("duplicate deadline changed the session: move_count %d moves %d", gs.MoveCount, len(e.moves(t)))
	}
}

// The deadline of a phase that already revealed is stale.
func TestSimultaneous_DeadlineAfterRevealIsStale(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 2, 0)
	e.commit(t, 0, 1)
	e.commit(t, 1, 1)
	if err := e.timerHandlers().HandleTurnTimeout(context.Background(), turnTask(e.session.ID, 0)); err != nil {
		t.Fatalf("HandleTurnTimeout: %v", err)
	}
	if gs, _ := e.state(t); gs.MoveCount != 2 {
		t.Errorf("stale deadline applied: move_count %d", gs.MoveCount)
	}
}

// A commit without a phase that reads the session after the deadline revealed
// the phase is taken for the next phase, as documented for moves that name no
// phase; the revealed phase keeps the default pick.
func TestSimultaneous_LateCommitWithoutPhase(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 2, 0)
	ctx := context.Background()
	e.commit(t, 0, 2)
	if err := e.timerHandlers().HandleTurnTimeout(ctx, turnTask(e.session.ID, 0)); err != nil {
		t.Fatalf("HandleTurnTimeout: %v", err)
	}

	r := e.commit(t, 1, 3)
	if r.CommittedBy == nil {
		t.Fatalf("late commit was not held: %+v", r)
	}
	moves := e.moves(t)
	if len(moves) != 2 {
		t.Fatalf("phase 0 moves = %d, want 2", len(moves))
	}
	for _, m := range moves {
		if m.PlayerID == e.players[1] && string(m.Payload) != `{"pick":1}` {
			t.Errorf("player 1 phase 0 move = %s, want the default pick", m.Payload)
		}
	}
	commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, 2)
	if len(commits) != 1 || string(commits[0].Payload) != `{"pick":3}` {
		t.Errorf("phase 2 commits = %+v, want player 1's pick 3", commits)
	}
}

// A deadline that ends the game ends it by timeout.
func TestSimultaneous_DeadlineEndsGameByTimeout(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 1}, 2, 0)
	e.commit(t, 0, 3)
	if err := e.timerHandlers().HandleTurnTimeout(context.Background(), turnTask(e.session.ID, 0)); err != nil {
		t.Fatalf("HandleTurnTimeout: %v", err)
	}
	res, err := e.fs.GetGameResult(context.Background(), e.session.ID)
	if err != nil {
		t.Fatalf("GetGameResult: %v", err)
	}
	if res.EndedBy != store.EndedByTimeout || res.WinnerID == nil || *res.WinnerID != e.players[0] {
		t.Errorf("result = %+v, want player 0 winning by timeout", res)
	}
}

// --- Bots --------------------------------------------------------------------------

// Each bot of a phase commits exactly once; the phase reveals when the last
// player is in, whoever that is.
func TestSimultaneous_BotsCommitOnce(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 1}, 1, 2)
	ctx := context.Background()

	e.commit(t, 0, 3)
	e.svc.WakeBot(ctx, nil, e.session.ID)
	// A second wake while the bots play must not make any of them commit
	// twice.
	e.svc.WakeBot(ctx, nil, e.session.ID)

	deadline := time.Now().Add(15 * time.Second)
	for {
		gs, _ := e.state(t)
		if gs.FinishedAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bots did not complete the phase: move_count %d", gs.MoveCount)
		}
		time.Sleep(50 * time.Millisecond)
	}
	waitPhaseBotsIdle(t, e.svc, e.session.ID)

	moves := e.moves(t)
	if !slices.Equal(movePlayers(moves), e.players) {
		t.Fatalf("moves = %v, want one per player in seat order %v", movePlayers(moves), e.players)
	}
	_, st := e.state(t)
	for i, want := range []float64{3, 2, 2} {
		if got := simgame.Score(st, e.pid(i)); got != want {
			t.Errorf("player %d score = %v, want %v", i, got, want)
		}
	}
}

// Bots alone play through several phases, each reveal waking them again.
func TestSimultaneous_BotsPlayConsecutivePhases(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 2}, 0, 2)
	e.svc.WakeBot(context.Background(), nil, e.session.ID)
	deadline := time.Now().Add(20 * time.Second)
	for {
		gs, _ := e.state(t)
		if gs.FinishedAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bots stalled at move_count %d", gs.MoveCount)
		}
		time.Sleep(50 * time.Millisecond)
	}
	waitPhaseBotsIdle(t, e.svc, e.session.ID)
	if n := len(e.moves(t)); n != 4 {
		t.Errorf("moves = %d, want 4 (2 bots x 2 rounds)", n)
	}
}

func waitPhaseBotsIdle(t *testing.T, svc *runtime.Service, sessionID uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for runtime.BotTurnInFlight(svc, sessionID) {
		if time.Now().After(deadline) {
			t.Fatal("bot turn still in flight")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// --- Surrender ------------------------------------------------------------------------

// A player who leaves mid-phase is recorded as a withdrawal; the others'
// commits carry over and the phase reveals once everyone left is in.
func TestSimultaneous_SurrenderMidPhaseKeepsCommits(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 3, 0)
	ctx := context.Background()
	e.commit(t, 0, 3)

	r, err := e.svc.Surrender(ctx, e.session.ID, e.players[2])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if r.IsOver {
		t.Fatal("two players are left: the game goes on")
	}
	if r.Phase == nil || r.Phase.PhaseID != 1 ||
		!slices.Equal(r.Phase.Committed, []engine.PlayerID{e.pid(0)}) ||
		!slices.Equal(r.Phase.Pending, []engine.PlayerID{e.pid(1)}) {
		t.Fatalf("phase after the withdrawal = %+v", r.Phase)
	}
	if w, _ := e.fs.ListWithdrawals(ctx, e.session.ID); !slices.Equal(w, []uuid.UUID{e.players[2]}) {
		t.Errorf("withdrawals = %v", w)
	}
	// The phase keeps the time it had left.
	if _, _, delayed := e.timer.snapshot(); delayed[1] <= 0 || delayed[1] > 30*time.Second {
		t.Errorf("phase clock after the withdrawal = %v, want what was left of 30s", delayed[1])
	}

	r = e.commit(t, 1, 2)
	if r.CommittedBy != nil {
		t.Fatal("the last remaining player's commit must reveal")
	}
	moves := e.moves(t)
	if got, want := movePlayers(moves), []uuid.UUID{e.players[2], e.players[0], e.players[1]}; !slices.Equal(got, want) {
		t.Errorf("moves = %v, want withdrawal then the two picks %v", got, want)
	}
	if got := simgame.Score(r.State, e.pid(0)); got != 3 {
		t.Errorf("carried commit lost: player 0 score %v", got)
	}
}

// When the leaver was the only player not committed, the phase reveals at
// once.
func TestSimultaneous_SurrenderOfLastPendingReveals(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 3, 0)
	e.commit(t, 0, 1)
	e.commit(t, 1, 2)
	r, err := e.svc.Surrender(context.Background(), e.session.ID, e.players[2])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if r.Session.MoveCount != 3 || simgame.Round(r.State) != 1 {
		t.Fatalf("expected the withdrawal plus a reveal: move_count %d round %d", r.Session.MoveCount, simgame.Round(r.State))
	}
	if r.Phase == nil || r.Phase.PhaseID != 3 || len(r.Phase.Players) != 2 {
		t.Errorf("next phase = %+v", r.Phase)
	}
}

// A surrender that leaves one player ends the game by forfeit and drops the
// pending commits.
func TestSimultaneous_SurrenderEndsTwoPlayerPhase(t *testing.T) {
	e := newSimEnv(t, simgame.Game{}, 2, 0)
	ctx := context.Background()
	e.commit(t, 0, 3)
	r, err := e.svc.Surrender(ctx, e.session.ID, e.players[1])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !r.IsOver || r.Result.WinnerID == nil || *r.Result.WinnerID != e.pid(0) || r.Result.EndedBy != string(store.EndedByForfeit) {
		t.Fatalf("result = %+v, want player 0 winning by forfeit", r.Result)
	}
	if commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, 0); len(commits) != 0 {
		t.Errorf("commits left after the game ended: %d", len(commits))
	}
	if _, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"pick": float64(1)}); !errors.Is(err, runtime.ErrGameOver) {
		t.Errorf("commit after the end: err = %v, want ErrGameOver", err)
	}
}

// --- Hidden until reveal ------------------------------------------------------------

// A held commit reaches the room as who committed, never as the move: not in
// the WebSocket event, the session view of another player or a spectator,
// the move log or the session events.
func TestSimultaneous_UncommittedMovesNeverLeak(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	hub := ws.NewHubWithRedis(rdb)

	e := newSimEnv(t, simgame.Game{}, 2, 0)
	ev := events.New(rdb, e.fs)
	e.svc = runtime.New(e.fs, &fakeRegistry{game: e.game}, ev, rdb, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	roomSub := rdb.Subscribe(ctx, sharedws.RoomChannelKey(e.session.RoomID))
	defer roomSub.Close()
	p2Sub := rdb.Subscribe(ctx, sharedws.PlayerChannelKey(e.players[1]))
	defer p2Sub.Close()
	for _, s := range []*redis.PubSub{roomSub, p2Sub} {
		if _, err := s.Receive(ctx); err != nil {
			t.Fatalf("subscribe: %v", err)
		}
	}

	secret := "secret-" + uuid.NewString()
	res, err := e.svc.ApplyMove(ctx, e.session.ID, e.players[0], map[string]any{"pick": float64(3), "note": secret})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), secret) {
		t.Errorf("MoveResult carries the move: %s", raw)
	}
	e.svc.BroadcastMove(ctx, hub, res, ws.EventMoveApplied, nil)

	msg, err := roomSub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatalf("room receive: %v", err)
	}
	if strings.Contains(msg.Payload, secret) {
		t.Errorf("room broadcast carries the move: %s", msg.Payload)
	}
	var env sharedws.FilteredEnvelope
	_ = json.Unmarshal([]byte(msg.Payload), &env)
	var event struct {
		Type    string              `json:"type"`
		Payload runtime.CommitEvent `json:"payload"`
	}
	_ = json.Unmarshal(env.Data, &event)
	if event.Type != string(ws.EventSimultaneousCommit) || event.Payload.PlayerID != e.players[0] ||
		!slices.Equal(event.Payload.Phase.Pending, []engine.PlayerID{e.pid(1)}) {
		t.Errorf("commit event = %+v (from %s)", event, msg.Payload)
	}
	// Nothing goes to a player channel for a commit: one room event only.
	if m, err := p2Sub.ReceiveTimeout(ctx, 200*time.Millisecond); err == nil {
		t.Errorf("unexpected player message: %v", m)
	}

	gs, st, _, _ := e.svc.GetSessionAndState(ctx, e.session.ID)
	for name, viewer := range map[string]uuid.UUID{"opponent": e.players[1], "spectator": uuid.New()} {
		view, err := e.svc.PhaseFor(ctx, gs, st, viewer)
		if err != nil {
			t.Fatalf("PhaseFor: %v", err)
		}
		filtered := e.svc.FilterState(gs.GameID, st, viewer)
		for what, v := range map[string]any{"phase": view, "state": filtered} {
			b, _ := json.Marshal(v)
			if strings.Contains(string(b), secret) {
				t.Errorf("%s %s carries the move: %s", name, what, b)
			}
		}
		if view.OwnMove != nil {
			t.Errorf("%s got an own move: %v", name, view.OwnMove)
		}
	}
	if moves := e.moves(t); len(moves) != 0 {
		t.Errorf("a held commit reached the move log: %d rows", len(moves))
	}
	evts, err := ev.Read(ctx, e.session.ID)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	var sawCommit bool
	for _, x := range evts {
		if strings.Contains(string(x.Payload), secret) {
			t.Errorf("session event %s carries the move", x.Type)
		}
		sawCommit = sawCommit || x.Type == events.TypeSimultaneousCommit
	}
	if !sawCommit {
		t.Error("no simultaneous_commit session event")
	}

	// After the reveal the move is public like any other.
	e.commit(t, 1, 1)
	if moves := e.moves(t); len(moves) != 2 || !strings.Contains(string(moves[0].Payload), secret) {
		t.Errorf("revealed move missing from the move log: %v", moves)
	}
}

// --- Reconnect ----------------------------------------------------------------------------

// A player who reconnects mid-phase gets the phase status and their own
// committed move back; the state still shows no choice.
func TestSimultaneous_ReconnectMidPhase(t *testing.T) {
	e := newSimEnv(t, simgame.Game{}, 2, 0)
	ctx := context.Background()
	e.commit(t, 0, 2)

	gs, st, _, err := e.svc.GetSessionAndState(ctx, e.session.ID)
	if err != nil {
		t.Fatalf("GetSessionAndState: %v", err)
	}
	view, err := e.svc.PhaseFor(ctx, gs, st, e.players[0])
	if err != nil || view == nil {
		t.Fatalf("PhaseFor: %v, %v", view, err)
	}
	if view.PhaseID != 0 || !slices.Equal(view.Committed, []engine.PlayerID{e.pid(0)}) || !slices.Equal(view.Pending, []engine.PlayerID{e.pid(1)}) {
		t.Errorf("phase = %+v", view.PhaseStatus)
	}
	if view.OwnMove["pick"] != float64(2) {
		t.Errorf("own move = %v, want pick 2", view.OwnMove)
	}
	if choices, _ := st.Data["choices"].(map[string]any); len(choices) != 0 {
		t.Errorf("state shows choices before the reveal: %v", choices)
	}

	// The player who has not committed sees the same status and no move.
	other, _ := e.svc.PhaseFor(ctx, gs, st, e.players[1])
	if other.OwnMove != nil || !slices.Equal(other.Pending, view.Pending) {
		t.Errorf("other player's view = %+v", other)
	}
}

// A session outside any phase has no phase view.
func TestSimultaneous_NoPhaseViewForTurnBasedGames(t *testing.T) {
	s := newFakeStore()
	svc := runtime.New(s, &fakeRegistry{&stubGame{}}, nil, nil, nil)
	gs, _ := seedSession(t, s, &stubGame{})
	var st engine.GameState
	_ = json.Unmarshal(gs.State, &st)
	if view, err := svc.PhaseFor(context.Background(), gs, st, uuid.New()); view != nil || err != nil {
		t.Errorf("PhaseFor = %v, %v; want nil", view, err)
	}
}
