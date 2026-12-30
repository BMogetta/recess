package runtime_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	sharedEvents "github.com/recess/shared/events"
)

// coopGame is a cooperative game that ends after one move with the team
// result stored in finish. A nil finish makes IsOver forget the team result.
type coopGame struct {
	finish *engine.Result
}

func (g *coopGame) ID() string      { return "coop" }
func (g *coopGame) Name() string    { return "Coop" }
func (g *coopGame) MinPlayers() int { return 2 }
func (g *coopGame) MaxPlayers() int { return 5 }
func (g *coopGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{"score": 7}}, nil
}
func (g *coopGame) ValidateMove(_ engine.GameState, _ engine.Move) error { return nil }
func (g *coopGame) ApplyMove(state engine.GameState, _ engine.Move) (engine.GameState, error) {
	state.Data["done"] = true
	return state, nil
}
func (g *coopGame) IsOver(state engine.GameState) (bool, engine.Result) {
	if state.Data["done"] != true {
		return false, engine.Result{}
	}
	if g.finish == nil {
		return true, engine.Result{Status: engine.ResultWin}
	}
	return true, *g.finish
}
func (g *coopGame) AbandonedResult(_ engine.GameState) engine.TeamResult {
	return engine.TeamResult{Outcome: engine.TeamDefeat, Score: 0, MaxScore: 25}
}

// seedCoopRoom creates a three-player room with an active session of game.
func seedCoopRoom(t *testing.T, fs *testutil.FakeStore, game engine.Game) (store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	ids := make([]uuid.UUID, 3)
	players := make([]engine.Player, 3)
	owner := uuid.Nil
	for i := range ids {
		p, err := fs.CreatePlayer(ctx, "coop"+string(rune('a'+i)))
		if err != nil {
			t.Fatalf("CreatePlayer: %v", err)
		}
		ids[i] = p.ID
		players[i] = engine.Player{ID: engine.PlayerID(p.ID.String()), Username: p.Username}
		if i == 0 {
			owner = p.ID
		}
	}
	room, err := fs.CreateRoom(ctx, store.CreateRoomParams{Code: "COOP0001", GameID: game.ID(), OwnerID: owner, MaxPlayers: 5})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	for i, id := range ids {
		if err := fs.AddPlayerToRoom(ctx, room.ID, id, i); err != nil {
			t.Fatalf("AddPlayerToRoom: %v", err)
		}
	}
	state, _ := game.Init(players)
	raw, _ := json.Marshal(state)
	session, err := fs.CreateGameSession(ctx, room.ID, game.ID(), raw, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	return session, ids
}

// finishedEvent decodes the single game.session.finished outbox event.
func finishedEvent(t *testing.T, fs *testutil.FakeStore) sharedEvents.GameSessionFinished {
	t.Helper()
	if len(fs.Outbox) != 1 {
		t.Fatalf("outbox has %d events, want 1", len(fs.Outbox))
	}
	var evt sharedEvents.GameSessionFinished
	if err := json.Unmarshal(fs.Outbox[0].Payload, &evt); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return evt
}

func TestApplyMove_CooperativeFinishRecordsTeamResult(t *testing.T) {
	finish := engine.CooperativeResult(engine.TeamCompleted, 18, 25)
	game := &coopGame{finish: &finish}
	fs := testutil.NewFakeStore()
	svc := runtime.New(fs, &fakeRegistry{game}, nil, nil, nil)
	session, ids := seedCoopRoom(t, fs, game)

	res, err := svc.ApplyMove(context.Background(), session.ID, ids[0], map[string]any{})
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	if !res.IsOver || res.Result == nil {
		t.Fatal("expected the session to be over")
	}
	if res.Result.Status != engine.ResultCooperative || res.Result.WinnerID != nil {
		t.Fatalf("result = %+v, want a cooperative result without winner", res.Result)
	}
	if res.Result.Team == nil || *res.Result.Team != (engine.TeamResult{Outcome: engine.TeamCompleted, Score: 18, MaxScore: 25}) {
		t.Fatalf("team = %+v", res.Result.Team)
	}

	gr := fs.GameResults[session.ID]
	if gr.WinnerID != nil || gr.IsDraw {
		t.Errorf("persisted result has winner %v draw %v, want neither", gr.WinnerID, gr.IsDraw)
	}
	if gr.Team == nil || *gr.Team != (store.TeamResult{Outcome: "completed", Score: 18, MaxScore: 25}) {
		t.Errorf("persisted team = %+v", gr.Team)
	}
	if gr.EndedBy != store.EndedByNormal {
		t.Errorf("ended_by = %s, want %s", gr.EndedBy, store.EndedByNormal)
	}
	for _, p := range fs.GameResultPlayers[session.ID] {
		if p.Outcome != store.OutcomeCooperative {
			t.Errorf("player %s outcome = %s, want cooperative", p.PlayerID, p.Outcome)
		}
	}

	evt := finishedEvent(t, fs)
	if !evt.Cooperative || evt.Team == nil || evt.Team.Outcome != "completed" || evt.Team.Score != 18 || evt.Team.MaxScore != 25 {
		t.Errorf("event cooperative=%v team=%+v", evt.Cooperative, evt.Team)
	}
	if evt.WinnerID != "" || evt.IsDraw {
		t.Errorf("event winner %q draw %v, want neither", evt.WinnerID, evt.IsDraw)
	}
	if len(evt.Players) != 3 {
		t.Fatalf("event has %d players, want 3", len(evt.Players))
	}
	for _, p := range evt.Players {
		if p.Outcome != sharedEvents.OutcomeCooperative {
			t.Errorf("event player %s outcome = %s, want cooperative", p.PlayerID, p.Outcome)
		}
	}
}

func TestApplyMove_CooperativeWithoutTeamResultIsAbandoned(t *testing.T) {
	game := &coopGame{}
	fs := testutil.NewFakeStore()
	svc := runtime.New(fs, &fakeRegistry{game}, nil, nil, nil)
	session, ids := seedCoopRoom(t, fs, game)

	res, err := svc.ApplyMove(context.Background(), session.ID, ids[0], map[string]any{})
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	if res.Result.Status != engine.ResultCooperative || res.Result.Team == nil || res.Result.Team.Outcome != engine.TeamDefeat {
		t.Fatalf("result = %+v team = %+v, want an abandoned team defeat", res.Result, res.Result.Team)
	}
}

func TestApplyMove_CompetitiveTeamResultIsDropped(t *testing.T) {
	s := newFakeStore()
	winner := engine.PlayerID(uuid.New().String())
	game := &teamLeakGame{winningGame{winner: winner}}
	svc := runtime.New(s, &fakeRegistry{game}, nil, nil, nil)
	gs, p1 := seedSession(t, s, game)
	playerID, _ := uuid.Parse(string(p1))

	res, err := svc.ApplyMove(context.Background(), gs.ID, playerID, map[string]any{})
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	if res.Result.Team != nil || res.Result.Status != engine.ResultWin {
		t.Fatalf("result = %+v, want a plain win", res.Result)
	}
}

// teamLeakGame is a competitive game that wrongly returns a team result.
type teamLeakGame struct{ winningGame }

func (g *teamLeakGame) IsOver(state engine.GameState) (bool, engine.Result) {
	over, res := g.winningGame.IsOver(state)
	res.Team = &engine.TeamResult{Outcome: engine.TeamVictory, Score: 1, MaxScore: 1}
	return over, res
}

func TestSurrender_CooperativeIsTeamDefeat(t *testing.T) {
	game := &coopGame{}
	fs := testutil.NewFakeStore()
	svc := runtime.New(fs, &fakeRegistry{game}, nil, nil, nil)
	session, ids := seedCoopRoom(t, fs, game)

	res, err := svc.Surrender(context.Background(), session.ID, ids[1])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if res.Result.Status != engine.ResultCooperative || res.Result.WinnerID != nil {
		t.Fatalf("result = %+v, want cooperative without winner", res.Result)
	}
	if res.Result.Team == nil || res.Result.Team.Outcome != engine.TeamDefeat || res.Result.Team.MaxScore != 25 {
		t.Fatalf("team = %+v, want the abandoned defeat", res.Result.Team)
	}

	gr := fs.GameResults[session.ID]
	if gr.WinnerID != nil || gr.Team == nil || gr.Team.Outcome != "defeat" || gr.EndedBy != store.EndedByForfeit {
		t.Fatalf("persisted result = %+v team = %+v", gr, gr.Team)
	}
	outcomes := map[uuid.UUID]store.Outcome{}
	for _, p := range fs.GameResultPlayers[session.ID] {
		outcomes[p.PlayerID] = p.Outcome
	}
	want := map[uuid.UUID]store.Outcome{ids[0]: store.OutcomeCooperative, ids[1]: store.OutcomeForgeit, ids[2]: store.OutcomeCooperative}
	for id, o := range want {
		if outcomes[id] != o {
			t.Errorf("player %s outcome = %s, want %s", id, outcomes[id], o)
		}
	}

	evt := finishedEvent(t, fs)
	if !evt.Cooperative || evt.EndedBy != string(store.EndedByForfeit) {
		t.Errorf("event cooperative=%v ended_by=%s", evt.Cooperative, evt.EndedBy)
	}
	for _, p := range evt.Players {
		wantOutcome := sharedEvents.OutcomeCooperative
		if p.PlayerID == ids[1].String() {
			wantOutcome = sharedEvents.OutcomeForfeit
		}
		if p.Outcome != wantOutcome {
			t.Errorf("event player %s outcome = %s, want %s", p.PlayerID, p.Outcome, wantOutcome)
		}
	}
}

func TestHandleReadyTimeout_CooperativeIsAbandoned(t *testing.T) {
	fs := testutil.NewFakeStore()
	reg := &fakeRegistry{&coopGame{}}
	svc := runtime.New(fs, reg, nil, nil, nil)
	timer := &noopTimer{}
	svc.SetTimer(timer)
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), fs, nil, timer, reg)

	gs, pids := seedTimerSession(t, fs, "coop", 3)
	s := fs.Sessions[gs.ID]
	s.ReadyPlayers = []string{string(pids[0])}
	fs.Sessions[gs.ID] = s

	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", gs.ID)); err != nil {
		t.Fatalf("HandleReadyTimeout: %v", err)
	}
	gr := fs.GameResults[gs.ID]
	if gr.EndedBy != store.EndedByReadyTimeout || gr.WinnerID != nil || gr.IsDraw {
		t.Fatalf("result = %+v, want a ready timeout without winner or draw", gr)
	}
	if gr.Team == nil || gr.Team.Outcome != "defeat" {
		t.Fatalf("team = %+v, want defeat", gr.Team)
	}
	for _, p := range fs.GameResultPlayers[gs.ID] {
		if p.Outcome != store.OutcomeCooperative {
			t.Errorf("player %s outcome = %s, want cooperative", p.PlayerID, p.Outcome)
		}
	}
	evt := finishedEvent(t, fs)
	if !evt.Cooperative || !evt.Aborted() {
		t.Errorf("event cooperative=%v aborted=%v", evt.Cooperative, evt.Aborted())
	}
}
