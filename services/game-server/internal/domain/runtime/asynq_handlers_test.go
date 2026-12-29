package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	sharedevents "github.com/recess/shared/events"
	sharedtestutil "github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
)

// --- Helpers -----------------------------------------------------------------

func makeTask(taskType string, sessionID uuid.UUID) *asynq.Task {
	payload, _ := json.Marshal(map[string]string{"session_id": sessionID.String()})
	return asynq.NewTask(taskType, payload)
}

func makeInvalidTask(taskType string) *asynq.Task {
	return asynq.NewTask(taskType, []byte(`{"session_id":"not-a-uuid"}`))
}

func makeMalformedTask(taskType string) *asynq.Task {
	return asynq.NewTask(taskType, []byte(`{bad json`))
}

// timerFakeStore wraps FakeStore to override GetGameConfig with a configurable penalty.
type timerFakeStore struct {
	*testutil.FakeStore
	penalty store.TimeoutPenalty
}

func (s *timerFakeStore) GetGameConfig(_ context.Context, _ string) (store.GameConfig, error) {
	return store.GameConfig{
		DefaultTimeoutSecs: 60,
		MinTimeoutSecs:     10,
		MaxTimeoutSecs:     300,
		TimeoutPenalty:     s.penalty,
	}, nil
}

type noopTimer struct {
	scheduled []uuid.UUID
	cancelled []uuid.UUID
}

func (t *noopTimer) Schedule(session store.GameSession) {
	t.scheduled = append(t.scheduled, session.ID)
}
func (t *noopTimer) ScheduleIn(session store.GameSession, _ time.Duration) {
	t.scheduled = append(t.scheduled, session.ID)
}
func (t *noopTimer) Cancel(session store.GameSession) {
	t.cancelled = append(t.cancelled, session.ID)
}
func (t *noopTimer) ScheduleReady(sessionID uuid.UUID, _ time.Duration) {
	t.scheduled = append(t.scheduled, sessionID)
}
func (t *noopTimer) CancelReady(sessionID uuid.UUID) {
	t.cancelled = append(t.cancelled, sessionID)
}

func seedTimerSession(t *testing.T, fs *testutil.FakeStore, gameID string, players int) (store.GameSession, []engine.PlayerID) {
	t.Helper()
	pids := make([]engine.PlayerID, players)
	playerStrs := make([]any, players)
	for i := range pids {
		pids[i] = engine.PlayerID(uuid.New().String())
		playerStrs[i] = string(pids[i])
	}

	state := engine.GameState{
		CurrentPlayerID: pids[0],
		Data:            map[string]any{"turn": 0, "players": playerStrs},
	}
	stateJSON, _ := json.Marshal(state)

	gs, _ := fs.CreateGameSession(context.Background(), uuid.New(), gameID, stateJSON, nil, store.SessionModeCasual)

	for i, pid := range pids {
		pUUID, _ := uuid.Parse(string(pid))
		fs.RoomPlayers[gs.RoomID] = append(fs.RoomPlayers[gs.RoomID], store.RoomPlayer{
			PlayerID: pUUID,
			Seat:     i,
		})
	}

	return gs, pids
}

func newTimerHandlers(st store.Store, _ store.TimeoutPenalty) (*runtime.TimerHandlers, *noopTimer) {
	hub := ws.NewHub()
	timer := &noopTimer{}
	reg := &fakeRegistry{&stubGame{}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := runtime.New(st, reg, nil, nil, log)
	svc.SetTimer(timer)
	h := runtime.NewTimerHandlers(svc, hub, st, nil, timer, reg)
	return h, timer
}

// --- HandleTurnTimeout -------------------------------------------------------

func TestHandleTurnTimeout_InvalidPayload(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, _ := newTimerHandlers(fs, "")

	if err := h.HandleTurnTimeout(context.Background(), makeMalformedTask("timer:turn")); err == nil {
		t.Fatal("expected error for malformed JSON payload")
	}
	if err := h.HandleTurnTimeout(context.Background(), makeInvalidTask("timer:turn")); err == nil {
		t.Fatal("expected error for invalid UUID")
	}
}

func TestHandleTurnTimeout_SessionNotFound(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, _ := newTimerHandlers(fs, "")

	err := h.HandleTurnTimeout(context.Background(), makeTask("timer:turn", uuid.New()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHandleTurnTimeout_AlreadyFinished(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseGame}
	h, _ := newTimerHandlers(st, store.PenaltyLoseGame)

	gs, _ := seedTimerSession(t, fs, "stub", 2)
	now := time.Now()
	s := fs.Sessions[gs.ID]
	s.FinishedAt = &now
	fs.Sessions[gs.ID] = s

	if err := h.HandleTurnTimeout(context.Background(), makeTask("timer:turn", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fs.GameResults) > 0 {
		t.Error("expected no game result for already-finished session")
	}
}

func TestHandleTurnTimeout_LoseGame(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseGame}
	h, _ := newTimerHandlers(st, store.PenaltyLoseGame)

	gs, _ := seedTimerSession(t, fs, "stub", 2)

	if err := h.HandleTurnTimeout(context.Background(), makeTask("timer:turn", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := fs.Sessions[gs.ID]
	if updated.FinishedAt == nil {
		t.Error("expected session to be finished after lose_game timeout")
	}

	if len(fs.GameResults) != 1 {
		t.Fatalf("expected 1 game result, got %d", len(fs.GameResults))
	}
	result := fs.GameResults[gs.ID]
	if result.EndedBy != store.EndedByTimeout {
		t.Errorf("expected ended_by=timeout, got %s", result.EndedBy)
	}
}

func TestHandleTurnTimeout_LoseTurn(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseTurn}
	h, timer := newTimerHandlers(st, store.PenaltyLoseTurn)

	gs, pids := seedTimerSession(t, fs, "stub", 2)

	if err := h.HandleTurnTimeout(context.Background(), makeTask("timer:turn", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := fs.Sessions[gs.ID]
	if updated.FinishedAt != nil {
		t.Error("expected session to NOT be finished after lose_turn timeout")
	}

	var state engine.GameState
	_ = json.Unmarshal(updated.State, &state)
	if state.CurrentPlayerID == pids[0] {
		t.Error("expected current player to change after lose_turn timeout")
	}

	if len(timer.scheduled) == 0 {
		t.Error("expected timer to be rescheduled after lose_turn")
	}
}

// --- HandleReadyTimeout ------------------------------------------------------

func TestHandleReadyTimeout_InvalidPayload(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, _ := newTimerHandlers(fs, "")

	if err := h.HandleReadyTimeout(context.Background(), makeMalformedTask("timer:ready")); err == nil {
		t.Fatal("expected error for malformed JSON payload")
	}
}

func TestHandleReadyTimeout_AllReady(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, _ := newTimerHandlers(fs, "")

	gs, pids := seedTimerSession(t, fs, "stub", 2)
	s := fs.Sessions[gs.ID]
	s.ReadyPlayers = []string{string(pids[0]), string(pids[1])}
	fs.Sessions[gs.ID] = s

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := fs.Sessions[gs.ID]
	if updated.FinishedAt != nil {
		t.Error("expected session to remain active when all players are ready")
	}
}

func TestHandleReadyTimeout_OneNotReady(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, _ := newTimerHandlers(fs, "")

	gs, pids := seedTimerSession(t, fs, "stub", 2)
	s := fs.Sessions[gs.ID]
	s.ReadyPlayers = []string{string(pids[0])}
	fs.Sessions[gs.ID] = s

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := fs.Sessions[gs.ID]
	if updated.FinishedAt == nil {
		t.Error("expected session to be finished when a player wasn't ready")
	}

	if len(fs.GameResults) != 1 {
		t.Fatalf("expected 1 game result, got %d", len(fs.GameResults))
	}
	result := fs.GameResults[gs.ID]
	if result.EndedBy != store.EndedByReadyTimeout {
		t.Errorf("expected ended_by=ready_timeout, got %s", result.EndedBy)
	}
	if result.WinnerID == nil {
		t.Error("expected a winner when only one player was not ready")
	}
}

func TestHandleReadyTimeout_NoneReady_Draw(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, _ := newTimerHandlers(fs, "")

	gs, _ := seedTimerSession(t, fs, "stub", 2)

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := fs.Sessions[gs.ID]
	if updated.FinishedAt == nil {
		t.Error("expected session to be finished")
	}

	if len(fs.GameResults) != 1 {
		t.Fatalf("expected 1 game result, got %d", len(fs.GameResults))
	}
	result := fs.GameResults[gs.ID]
	if !result.IsDraw {
		t.Error("expected draw when no players were ready")
	}
}

func makeTurnTask(sessionID uuid.UUID, moveCount int) *asynq.Task {
	payload, _ := json.Marshal(map[string]any{"session_id": sessionID.String(), "move_count": moveCount})
	return asynq.NewTask(runtime.TypeTurnTimeout, payload)
}

// A turn timer that fires after its turn already ended (the player moved,
// but the old task could not be removed in time) must not penalise the
// player who is now on the clock.
func TestHandleTurnTimeout_IgnoresStaleTurn(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseGame}
	h, _ := newTimerHandlers(st, store.PenaltyLoseGame)

	gs, _ := seedTimerSession(t, fs, "stub", 2)
	s := fs.Sessions[gs.ID]
	s.MoveCount = 3
	fs.Sessions[gs.ID] = s

	if err := h.HandleTurnTimeout(context.Background(), makeTurnTask(gs.ID, 2)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := fs.Sessions[gs.ID]
	if got.FinishedAt != nil || got.MoveCount != 3 {
		t.Fatalf("stale timeout was applied: finished=%v move_count=%d", got.FinishedAt != nil, got.MoveCount)
	}

	// The timer for the current turn still applies.
	if err := h.HandleTurnTimeout(context.Background(), makeTurnTask(gs.ID, 3)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fs.Sessions[gs.ID].FinishedAt == nil {
		t.Fatal("expected the current-turn timeout to finish the session")
	}
}

// finishedEvents returns the game.session.finished payloads published so far.
func finishedEvents(t *testing.T, rdb *redis.Client) []sharedevents.GameSessionFinished {
	t.Helper()
	msgs, err := rdb.XRange(context.Background(), "game.session.finished", "-", "+").Result()
	if err != nil {
		t.Fatalf("xrange: %v", err)
	}
	out := make([]sharedevents.GameSessionFinished, 0, len(msgs))
	for _, m := range msgs {
		var evt sharedevents.GameSessionFinished
		if err := json.Unmarshal([]byte(m.Values["payload"].(string)), &evt); err != nil {
			t.Fatalf("unmarshal event: %v", err)
		}
		out = append(out, evt)
	}
	return out
}

func newPublishingTimerHandlers(t *testing.T, st store.Store, ev func(*redis.Client) *events.Store) (*runtime.TimerHandlers, *redis.Client) {
	t.Helper()
	rdb, _ := sharedtestutil.NewTestRedis(t)
	reg := &fakeRegistry{&stubGame{}}
	var evStore *events.Store
	if ev != nil {
		evStore = ev(rdb)
	}
	svc := runtime.New(st, reg, evStore, rdb, nil)
	timer := &noopTimer{}
	svc.SetTimer(timer)
	return runtime.NewTimerHandlers(svc, ws.NewHub(), st, evStore, timer, reg), rdb
}

// The event published for an engine timeout must agree with the stored
// result: ended_by=timeout, not the engine's "win".
func TestHandleTurnTimeout_LoseGamePublishesTimeout(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := &timerFakeStore{FakeStore: fs, penalty: store.PenaltyLoseGame}
	h, rdb := newPublishingTimerHandlers(t, st, nil)
	gs, _ := seedTimerSession(t, fs, "stub", 2)

	if err := h.HandleTurnTimeout(context.Background(), makeTurnTask(gs.ID, 0)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	evts := finishedEvents(t, rdb)
	if len(evts) != 1 {
		t.Fatalf("expected 1 game.session.finished event, got %d", len(evts))
	}
	if evts[0].EndedBy != string(store.EndedByTimeout) {
		t.Errorf("event ended_by = %q, want %q", evts[0].EndedBy, store.EndedByTimeout)
	}
	if got := fs.GameResults[gs.ID].EndedBy; got != store.EndedByTimeout {
		t.Errorf("stored ended_by = %q, want %q", got, store.EndedByTimeout)
	}
}

// Ending a session on ready timeout is a terminal path like any other: it
// publishes game.session.finished and flushes the session event stream.
func TestHandleReadyTimeout_PublishesAndPersists(t *testing.T) {
	fs := testutil.NewFakeStore()
	h, rdb := newPublishingTimerHandlers(t, fs, func(rdb *redis.Client) *events.Store { return events.New(rdb, fs) })
	gs, pids := seedTimerSession(t, fs, "stub", 2)
	s := fs.Sessions[gs.ID]
	s.ReadyPlayers = []string{string(pids[0])}
	fs.Sessions[gs.ID] = s
	if err := rdb.XAdd(context.Background(), &redis.XAddArgs{
		Stream: "events:session:" + gs.ID.String(),
		Values: map[string]any{"type": "game_started", "payload": "{}"},
	}).Err(); err != nil {
		t.Fatalf("seed stream: %v", err)
	}

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	evts := finishedEvents(t, rdb)
	if len(evts) != 1 {
		t.Fatalf("expected 1 game.session.finished event, got %d", len(evts))
	}
	evt := evts[0]
	if evt.EndedBy != string(store.EndedByReadyTimeout) || evt.WinnerID != string(pids[0]) || evt.ResultID == uuid.Nil.String() {
		t.Errorf("unexpected event: ended_by=%q winner=%q result_id=%q", evt.EndedBy, evt.WinnerID, evt.ResultID)
	}
	if n, _ := rdb.Exists(context.Background(), "events:session:"+gs.ID.String()).Result(); n != 0 {
		t.Error("expected the session event stream to be persisted and deleted")
	}
}
