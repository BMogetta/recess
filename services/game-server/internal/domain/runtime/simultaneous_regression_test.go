package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

// Regression tests: a game without engine.SimultaneousGame must behave
// exactly as before simultaneous phases existed.

func TestTurnBasedRegression_TurnCheckTimersAndWireFormat(t *testing.T) {
	s := newFakeStore()
	svc := runtime.New(s, &fakeRegistry{&stubGame{}}, nil, nil, nil)
	timer := &phaseTimer{}
	svc.SetTimer(timer)
	gs, p1 := seedSession(t, s, &stubGame{})
	ctx := context.Background()

	if _, err := svc.ApplyMove(ctx, gs.ID, uuid.New(), map[string]any{"cell": 0}); !errors.Is(err, runtime.ErrNotYourTurn) {
		t.Fatalf("out of turn: err = %v, want ErrNotYourTurn", err)
	}
	if _, err := svc.ApplyMove(ctx, gs.ID, uuid.MustParse(string(p1)), map[string]any{"surrender": true}); !errors.Is(err, runtime.ErrInvalidMove) {
		t.Fatalf("reserved key: err = %v, want ErrInvalidMove", err)
	}

	res, err := svc.ApplyMove(ctx, gs.ID, uuid.MustParse(string(p1)), map[string]any{"cell": 0})
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	if res.Phase != nil || res.CommittedBy != nil {
		t.Errorf("turn-based move got phase fields: phase %+v committed %v", res.Phase, res.CommittedBy)
	}
	if res.Session.MoveCount != 1 || len(s.Moves[gs.ID]) != 1 {
		t.Errorf("move_count %d, moves %d; want 1 and 1", res.Session.MoveCount, len(s.Moves[gs.ID]))
	}
	if len(s.Commits) != 0 {
		t.Errorf("a turn-based move wrote simultaneous commits: %v", s.Commits)
	}
	scheduled, cancelled, delayed := timer.snapshot()
	if !slices.Equal(cancelled, []int{0}) || !slices.Equal(scheduled, []int{1}) || len(delayed) != 0 {
		t.Errorf("timers: cancelled %v scheduled %v delayed %v; want cancel 0, schedule 1", cancelled, scheduled, delayed)
	}
	// The move_applied payload has no phase key.
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), `"phase"`) {
		t.Errorf("turn-based MoveResult JSON gained a phase key: %s", raw)
	}
}

func TestTurnBasedRegression_TimeoutUsesTurnTimeoutHandler(t *testing.T) {
	st := newFakeStore()
	h, _ := newTimerHandlers(st, "")
	gs, pids := seedTimerSession(t, &st.FakeStore, "stub", 2)

	if err := h.HandleTurnTimeout(context.Background(), turnTask(gs.ID, 0)); err != nil {
		t.Fatalf("HandleTurnTimeout: %v", err)
	}
	moves := st.Moves[gs.ID]
	if len(moves) != 1 || moves[0].PlayerID.String() != string(pids[0]) {
		t.Fatalf("moves = %+v, want one timeout move by the player on the move", moves)
	}
	if !strings.Contains(string(moves[0].Payload), "timeout_action") {
		t.Errorf("timeout payload = %s, want the game's TimeoutMove", moves[0].Payload)
	}
	if len(st.Commits) != 0 {
		t.Error("a turn timeout wrote simultaneous commits")
	}
}

func TestTurnBasedRegression_FireBotsWakesPlayerOnMove(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	svc.RegisterBot(makeBotPlayer(t, botID))
	var state engine.GameState
	_ = json.Unmarshal(session.State, &state)

	// Over or only committed: nothing fires.
	svc.FireBots(ctx, nil, runtime.MoveResult{Session: session, State: state, IsOver: true})
	committer := uuid.New()
	svc.FireBots(ctx, nil, runtime.MoveResult{Session: session, State: state, CommittedBy: &committer})
	time.Sleep(50 * time.Millisecond)
	if runtime.BotTurnInFlight(svc, session.ID) {
		t.Fatal("FireBots fired on a finished or held result")
	}

	svc.FireBots(ctx, nil, runtime.MoveResult{Session: session, State: state})
	deadline := time.Now().Add(5 * time.Second)
	for {
		gs, _ := fs.GetGameSession(ctx, session.ID)
		if gs.MoveCount > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the bot on the move did not play")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// The stub game keeps the bot on the move; end the session to stop it.
	_ = fs.FinishSession(ctx, session.ID)
	waitPhaseBotsIdle(t, svc, session.ID)
}

func TestTurnBasedRegression_SurrenderThenRematch(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	p1, _ := fs.CreatePlayer(ctx, "reg1")
	p2, _ := fs.CreatePlayer(ctx, "reg2")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{Code: "REGR0001", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	raw, _ := json.Marshal(engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}})
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", raw, nil, store.SessionModeCasual)
	_ = fs.UpdateRoomStatus(ctx, room.ID, store.RoomStatusInProgress)

	res, err := svc.Surrender(ctx, session.ID, p1.ID)
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !res.IsOver || res.Result.WinnerID == nil || string(*res.Result.WinnerID) != p2.ID.String() || res.Phase != nil {
		t.Fatalf("surrender result = %+v", res)
	}
	svc.BroadcastMove(ctx, ws.NewHub(), res, ws.EventGameOver, nil)

	if _, _, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p1.ID); err != nil || unanimous {
		t.Fatalf("first rematch vote: unanimous %v err %v", unanimous, err)
	}
	if _, _, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p2.ID); err != nil || !unanimous {
		t.Fatalf("second rematch vote: unanimous %v err %v", unanimous, err)
	}
}
