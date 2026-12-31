package runtime_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	"github.com/recess/game-server/internal/testutil/sologame"
	sharedEvents "github.com/recess/shared/events"
)

// soloFixture is a solo session of game started through the lobby, so the
// session is created exactly as in production.
type soloFixture struct {
	fs      *testutil.FakeStore
	svc     *runtime.Service
	lobby   *lobby.Service
	reg     *fakeRegistry
	timer   *noopTimer
	session store.GameSession
	player  uuid.UUID
}

func newSoloFixture(t *testing.T, game engine.Game) soloFixture {
	t.Helper()
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	reg := &fakeRegistry{game}
	svc := runtime.New(fs, reg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	timer := &noopTimer{}
	svc.SetTimer(timer)
	lob := lobby.New(fs, reg)

	p, err := fs.CreatePlayer(ctx, "solo")
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	view, err := lob.CreateSoloRoom(ctx, game.ID(), p.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	session, err := lob.StartGame(ctx, view.Room.ID, p.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	if !session.Solo {
		t.Fatal("the session is not solo")
	}
	return soloFixture{fs: fs, svc: svc, lobby: lob, reg: reg, timer: timer, session: session, player: p.ID}
}

// checkSoloEvent checks the finished event of a solo session: solo,
// cooperative and the team result, with the player's outcome.
func checkSoloEvent(t *testing.T, fs *testutil.FakeStore, want store.TeamResult, outcome string) sharedEvents.GameSessionFinished {
	t.Helper()
	evt := finishedEvent(t, fs)
	if !evt.Solo || !evt.Cooperative {
		t.Errorf("event solo=%v cooperative=%v, want both", evt.Solo, evt.Cooperative)
	}
	if evt.Team == nil || evt.Team.Outcome != want.Outcome || evt.Team.Score != want.Score || evt.Team.MaxScore != want.MaxScore {
		t.Errorf("event team = %+v, want %+v", evt.Team, want)
	}
	if evt.WinnerID != "" || evt.IsDraw || evt.Mode != string(store.SessionModeCasual) {
		t.Errorf("event winner %q draw %v mode %s, want no winner, no draw, casual", evt.WinnerID, evt.IsDraw, evt.Mode)
	}
	if len(evt.Players) != 1 || evt.Players[0].Outcome != outcome {
		t.Errorf("event players = %+v, want one with outcome %s", evt.Players, outcome)
	}
	if evt.Players[0].Rank != 0 {
		t.Errorf("solo player has rank %d, want none", evt.Players[0].Rank)
	}
	return evt
}

func TestSolo_NormalEndRecordsTeamResult(t *testing.T) {
	game := sologame.Game{Rounds: 2}
	f := newSoloFixture(t, game)
	ctx := context.Background()

	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 3}); err != nil {
		t.Fatalf("first move: %v", err)
	}
	res, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 2})
	if err != nil {
		t.Fatalf("last move: %v", err)
	}
	if !res.IsOver || res.Result == nil {
		t.Fatal("expected the run to be over")
	}
	want := engine.TeamResult{Outcome: engine.TeamCompleted, Score: 5, MaxScore: 6}
	if res.Result.Status != engine.ResultCooperative || res.Result.Team == nil || *res.Result.Team != want {
		t.Fatalf("result = %+v team = %+v, want %+v", res.Result, res.Result.Team, want)
	}
	if res.Result.EndedBy != string(store.EndedByNormal) {
		t.Errorf("ended_by = %s, want %s", res.Result.EndedBy, store.EndedByNormal)
	}

	gr := f.fs.GameResults[f.session.ID]
	if gr.WinnerID != nil || gr.IsDraw || gr.Team == nil || *gr.Team != (store.TeamResult{Outcome: "completed", Score: 5, MaxScore: 6}) {
		t.Fatalf("persisted result = %+v team = %+v", gr, gr.Team)
	}
	for _, p := range f.fs.GameResultPlayers[f.session.ID] {
		if p.Outcome != store.OutcomeCooperative {
			t.Errorf("player outcome = %s, want cooperative", p.Outcome)
		}
	}
	checkSoloEvent(t, f.fs, store.TeamResult{Outcome: "completed", Score: 5, MaxScore: 6}, sharedEvents.OutcomeCooperative)

	// No turn timer runs in a solo session: Schedule is called (as for any
	// move) but the session has no timeout, so nothing is ever armed.
	if f.fs.Sessions[f.session.ID].TurnTimeoutSecs != nil {
		t.Error("solo session has a turn timeout")
	}
}

// A solo run played as simultaneous phases: one pending player, so each
// commit closes the phase and reveals at once.
func TestSolo_SimultaneousPhaseRevealsOnTheOneCommit(t *testing.T) {
	game := sologame.Game{Rounds: 2, Phase: true}
	f := newSoloFixture(t, game)
	ctx := context.Background()

	first, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 3})
	if err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if first.IsOver || sologame.Score(first.State, engine.PlayerID(f.player.String())) != 3 {
		t.Fatalf("first commit did not reveal: over=%v state=%+v", first.IsOver, first.State)
	}
	res, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 3})
	if err != nil {
		t.Fatalf("last commit: %v", err)
	}
	if !res.IsOver || res.Result.Team == nil || res.Result.Team.Outcome != engine.TeamVictory {
		t.Fatalf("result = %+v, want a victory", res.Result)
	}
	checkSoloEvent(t, f.fs, store.TeamResult{Outcome: "victory", Score: 6, MaxScore: 6}, sharedEvents.OutcomeCooperative)
}

// A solo game that ends without a team result is recorded as abandoned.
func TestSolo_EndWithoutTeamResultIsAbandoned(t *testing.T) {
	game := sologame.Game{Rounds: 1, ForgetTeam: true}
	f := newSoloFixture(t, game)

	res, err := f.svc.ApplyMove(context.Background(), f.session.ID, f.player, map[string]any{"points": 2})
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	want := engine.TeamResult{Outcome: engine.TeamDefeat, Score: 2, MaxScore: 3}
	if res.Result.Status != engine.ResultCooperative || res.Result.WinnerID != nil || res.Result.Team == nil || *res.Result.Team != want {
		t.Fatalf("result = %+v team = %+v, want the abandoned %+v", res.Result, res.Result.Team, want)
	}
	if gr := f.fs.GameResults[f.session.ID]; gr.WinnerID != nil || gr.Team == nil || gr.Team.Outcome != "defeat" {
		t.Fatalf("persisted result = %+v team = %+v", gr, gr.Team)
	}
	checkSoloEvent(t, f.fs, store.TeamResult{Outcome: "defeat", Score: 2, MaxScore: 3}, sharedEvents.OutcomeCooperative)
}

// A solo surrender ends the run as a defeat, never through Withdrawer
// (sologame implements it).
func TestSolo_SurrenderIsDefeatNotWithdrawal(t *testing.T) {
	game := sologame.Game{Rounds: 3}
	f := newSoloFixture(t, game)
	ctx := context.Background()

	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 2}); err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	res, err := f.svc.Surrender(ctx, f.session.ID, f.player)
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	want := engine.TeamResult{Outcome: engine.TeamDefeat, Score: 2, MaxScore: 9}
	if !res.IsOver || res.Result.Status != engine.ResultCooperative || res.Result.Team == nil || *res.Result.Team != want {
		t.Fatalf("result = %+v team = %+v, want %+v", res.Result, res.Result.Team, want)
	}
	if res.Result.EndedBy != string(store.EndedByForfeit) {
		t.Errorf("ended_by = %s, want forfeit", res.Result.EndedBy)
	}
	if w, _ := f.fs.ListWithdrawals(ctx, f.session.ID); len(w) != 0 {
		t.Errorf("surrender recorded withdrawals %v, want none", w)
	}
	gr := f.fs.GameResults[f.session.ID]
	if gr.EndedBy != store.EndedByForfeit || gr.WinnerID != nil || gr.Team == nil || gr.Team.Outcome != "defeat" {
		t.Fatalf("persisted result = %+v team = %+v", gr, gr.Team)
	}
	if ps := f.fs.GameResultPlayers[f.session.ID]; len(ps) != 1 || ps[0].Outcome != store.OutcomeForgeit {
		t.Fatalf("result players = %+v, want the player with forfeit", ps)
	}
	evt := checkSoloEvent(t, f.fs, store.TeamResult{Outcome: "defeat", Score: 2, MaxScore: 9}, sharedEvents.OutcomeForfeit)
	if evt.EndedBy != string(store.EndedByForfeit) || len(evt.SurrenderedPlayerIDs) != 1 || evt.SurrenderedPlayerIDs[0] != f.player.String() {
		t.Errorf("event ended_by %s surrendered %v", evt.EndedBy, evt.SurrenderedPlayerIDs)
	}
}

func TestSolo_ReadyTimeoutRecordsAbandonedResult(t *testing.T) {
	game := sologame.Game{Rounds: 2}
	f := newSoloFixture(t, game)
	h := runtime.NewTimerHandlers(f.svc, ws.NewHub(), f.fs, nil, f.timer, f.reg)

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", f.session.ID)); err != nil {
		t.Fatalf("HandleReadyTimeout: %v", err)
	}
	gr := f.fs.GameResults[f.session.ID]
	if gr.EndedBy != store.EndedByReadyTimeout || gr.WinnerID != nil || gr.IsDraw {
		t.Fatalf("result = %+v, want a ready timeout without winner or draw", gr)
	}
	if gr.Team == nil || *gr.Team != (store.TeamResult{Outcome: "defeat", Score: 0, MaxScore: 6}) {
		t.Fatalf("team = %+v, want the abandoned defeat", gr.Team)
	}
	evt := checkSoloEvent(t, f.fs, store.TeamResult{Outcome: "defeat", Score: 0, MaxScore: 6}, sharedEvents.OutcomeCooperative)
	if !evt.Aborted() {
		t.Error("a solo ready timeout is not aborted")
	}
}

// A solo session has no turn timer, but until it starts it has a ready
// timer, which a restart must re-arm in case Redis lost it.
func TestSolo_ReschedulePendingRearmsReadyTimer(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{})
	h := runtime.NewTimerHandlers(f.svc, ws.NewHub(), f.fs, nil, f.timer, f.reg)

	h.ReschedulePending(context.Background())

	if len(f.timer.scheduled) != 1 || f.timer.scheduled[0] != f.session.ID {
		t.Fatalf("scheduled = %v, want the ready timer of %s", f.timer.scheduled, f.session.ID)
	}

	// Once started, nothing is armed: there is no turn timer.
	f.timer.scheduled = nil
	s := f.fs.Sessions[f.session.ID]
	s.ReadyPlayers = []string{f.player.String()}
	f.fs.Sessions[f.session.ID] = s
	h.ReschedulePending(context.Background())
	if len(f.timer.scheduled) != 0 {
		t.Errorf("scheduled %v for a started solo session, want nothing", f.timer.scheduled)
	}
}

func TestSolo_PauseRefused(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{})
	ctx := context.Background()

	if _, err := f.svc.VotePause(ctx, f.session.ID, f.player); !errors.Is(err, runtime.ErrSoloPause) {
		t.Fatalf("VotePause = %v, want ErrSoloPause", err)
	}
	if f.fs.Sessions[f.session.ID].SuspendedAt != nil {
		t.Error("the solo session was suspended")
	}
	if _, err := f.svc.VotePause(ctx, f.session.ID, uuid.New()); !errors.Is(err, runtime.ErrNotParticipant) {
		t.Errorf("VotePause by an outsider = %v, want ErrNotParticipant", err)
	}
}

// One vote is every vote in a solo room: the room goes back to waiting and
// the next solo session can start.
func TestSolo_RematchWithOneVote(t *testing.T) {
	game := sologame.Game{Rounds: 1}
	f := newSoloFixture(t, game)
	ctx := context.Background()

	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 1}); err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	_, required, roomID, allVoted, _, err := f.svc.VoteRematch(ctx, f.session.ID, f.player)
	if err != nil {
		t.Fatalf("VoteRematch: %v", err)
	}
	if !allVoted || required != 1 {
		t.Fatalf("allVoted=%v required=%d, want true 1", allVoted, required)
	}
	next, err := f.lobby.StartRematch(ctx, roomID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("rematch StartGame: %v", err)
	}
	if !next.Solo || next.ID == f.session.ID {
		t.Errorf("rematch session = %+v, want a new solo session", next)
	}
}
