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
	"github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	sharedEvents "github.com/recess/shared/events"
)

// seedRootAccess starts a Root Access session for n players, the first on
// the move and everyone ready (the game has started), and returns it with
// the players in seat order.
func seedRootAccess(t *testing.T, fs *testutil.FakeStore, n int) (store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	owner, _ := fs.CreatePlayer(ctx, "ra_owner_"+uuid.NewString()[:6])
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "rootaccess", OwnerID: owner.ID, MaxPlayers: n,
	})
	ids := []uuid.UUID{owner.ID}
	for i := 1; i < n; i++ {
		p, _ := fs.CreatePlayer(ctx, "ra_p_"+uuid.NewString()[:6])
		ids = append(ids, p.ID)
	}
	players := make([]engine.Player, n)
	for i, id := range ids {
		_ = fs.AddPlayerToRoom(ctx, room.ID, id, i)
		players[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	state, err := (&rootaccess.RootAccess{}).Init(players)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	raw, _ := json.Marshal(state)
	gs, err := fs.CreateGameSession(ctx, room.ID, "rootaccess", raw, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	for _, id := range ids {
		gs.ReadyPlayers = append(gs.ReadyPlayers, id.String())
	}
	fs.Sessions[gs.ID] = gs
	return gs, ids
}

func newWithdrawRuntime(t *testing.T) (*runtime.Service, *testutil.FakeStore, *spyTimer) {
	t.Helper()
	fs := testutil.NewFakeStore()
	timer := &spyTimer{}
	svc := runtime.New(fs, &fakeRegistry{game: &rootaccess.RootAccess{}}, nil, nil, nil)
	svc.SetTimer(timer)
	return svc, fs, timer
}

func statePlayers(t *testing.T, s engine.GameState) []string {
	t.Helper()
	raw, _ := json.Marshal(s.Data["players"])
	var out []string
	_ = json.Unmarshal(raw, &out)
	return out
}

func onlyFinishedEvent(t *testing.T, fs *testutil.FakeStore) sharedEvents.GameSessionFinished {
	t.Helper()
	if len(fs.Outbox) != 1 {
		t.Fatalf("expected 1 outbox event, got %d", len(fs.Outbox))
	}
	var evt sharedEvents.GameSessionFinished
	if err := json.Unmarshal(fs.Outbox[0].Payload, &evt); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	return evt
}

func eventPlayer(evt sharedEvents.GameSessionFinished, id uuid.UUID) sharedEvents.SessionPlayer {
	for _, p := range evt.Players {
		if p.PlayerID == id.String() {
			return p
		}
	}
	return sharedEvents.SessionPlayer{}
}

// In a three-player game the surrendering player leaves and the others play
// on: the session stays active, the surrender is recorded as a move, the
// turn timer is re-armed and the player no longer sees the session.
func TestSurrender_ThreePlayersEliminatesAndContinues(t *testing.T) {
	svc, fs, timer := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)

	res, err := svc.Surrender(ctx, gs.ID, ids[1])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if res.IsOver {
		t.Fatal("session ended; the other two players should play on")
	}
	if got := statePlayers(t, res.State); !slices.Equal(got, []string{ids[0].String(), ids[2].String()}) {
		t.Errorf("players in the game = %v, want the other two", got)
	}
	if res.State.CurrentPlayerID != engine.PlayerID(ids[0].String()) {
		t.Errorf("turn moved to %s; a bystander leaving keeps the turn", res.State.CurrentPlayerID)
	}
	if res.Session.MoveCount != 1 || len(fs.Moves[gs.ID]) != 1 {
		t.Errorf("expected the surrender recorded as move 1, move_count=%d moves=%d", res.Session.MoveCount, len(fs.Moves[gs.ID]))
	}
	if len(timer.Scheduled) != 1 {
		t.Errorf("expected the turn timer re-armed once, got %d", len(timer.Scheduled))
	}
	if len(fs.Outbox) != 0 {
		t.Errorf("expected no game.session.finished yet, got %d", len(fs.Outbox))
	}

	active, _ := fs.ListActiveSessions(ctx, ids[1])
	if len(active) != 0 {
		t.Errorf("the surrendering player still sees %d active session(s)", len(active))
	}
	if active, _ := fs.ListActiveSessions(ctx, ids[0]); len(active) != 1 {
		t.Errorf("a remaining player sees %d active sessions, want 1", len(active))
	}

	if _, err := svc.Surrender(ctx, gs.ID, ids[1]); !errors.Is(err, runtime.ErrNotParticipant) {
		t.Errorf("second surrender by the same player: got %v, want ErrNotParticipant", err)
	}
}

// Surrenders down to one player end the game: the last player wins, the
// surrendering players are forfeits placed in reverse order of surrender,
// and the event lists who surrendered.
func TestSurrender_LastPlayerStandingWinsWithPlacements(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)

	if _, err := svc.Surrender(ctx, gs.ID, ids[1]); err != nil {
		t.Fatalf("first Surrender: %v", err)
	}
	res, err := svc.Surrender(ctx, gs.ID, ids[0])
	if err != nil {
		t.Fatalf("second Surrender: %v", err)
	}
	if !res.IsOver || res.Result == nil || res.Result.WinnerID == nil || *res.Result.WinnerID != engine.PlayerID(ids[2].String()) {
		t.Fatalf("expected the last player to win, got over=%v result=%+v", res.IsOver, res.Result)
	}
	if res.Result.EndedBy != string(store.EndedByForfeit) {
		t.Errorf("ended_by = %s, want forfeit", res.Result.EndedBy)
	}

	outcomes := map[uuid.UUID]store.Outcome{}
	for _, p := range fs.GameResultPlayers[gs.ID] {
		outcomes[p.PlayerID] = p.Outcome
	}
	if outcomes[ids[2]] != store.OutcomeWin || outcomes[ids[0]] != store.OutcomeForgeit || outcomes[ids[1]] != store.OutcomeForgeit {
		t.Errorf("stored outcomes = %v, want winner win and both leavers forfeit", outcomes)
	}

	evt := onlyFinishedEvent(t, fs)
	if !slices.Equal(evt.SurrenderedPlayerIDs, []string{ids[1].String(), ids[0].String()}) {
		t.Errorf("surrendered_player_ids = %v, want [first leaver, second leaver]", evt.SurrenderedPlayerIDs)
	}
	for _, tc := range []struct {
		id      uuid.UUID
		outcome string
		rank    int
	}{
		{ids[2], sharedEvents.OutcomeWin, 1},
		{ids[0], sharedEvents.OutcomeForfeit, 2},
		{ids[1], sharedEvents.OutcomeForfeit, 3},
	} {
		if got := eventPlayer(evt, tc.id); got.Outcome != tc.outcome || got.Rank != tc.rank {
			t.Errorf("player %s: outcome %q rank %d, want %q rank %d", tc.id, got.Outcome, got.Rank, tc.outcome, tc.rank)
		}
	}
}

// The player on the move leaves: the turn passes to the next seat.
func TestSurrender_CurrentPlayerLeavesTurnPasses(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	gs, ids := seedRootAccess(t, fs, 4)

	res, err := svc.Surrender(context.Background(), gs.ID, ids[0])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if res.IsOver {
		t.Fatal("session ended with three players left")
	}
	if res.State.CurrentPlayerID != engine.PlayerID(ids[1].String()) {
		t.Errorf("turn is with %s, want the next seat %s", res.State.CurrentPlayerID, ids[1])
	}
}

// A paused session accepts a surrender but keeps its timer off until resume.
func TestSurrender_WithdrawWhilePausedKeepsTimerOff(t *testing.T) {
	svc, fs, timer := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)
	_ = fs.SuspendSession(ctx, gs.ID, "test")

	if _, err := svc.Surrender(ctx, gs.ID, ids[2]); err != nil {
		t.Fatalf("Surrender while paused: %v", err)
	}
	if len(timer.Scheduled) != 0 {
		t.Errorf("turn timer armed on a paused session (%d)", len(timer.Scheduled))
	}
}

// A client move may not pose as a recorded surrender.
func TestApplyMove_RejectsReservedSurrenderKey(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	gs, ids := seedRootAccess(t, fs, 3)

	_, err := svc.ApplyMove(context.Background(), gs.ID, ids[0], map[string]any{"card": "firewall", "surrender": true})
	if !errors.Is(err, runtime.ErrInvalidMove) || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("got %v, want ErrInvalidMove for the reserved key", err)
	}
}

// A two-player game without withdrawal still ends at once, and its event
// now names the surrendering player, a forfeit placed second.
func TestSurrender_TwoPlayersEventNamesSurrenderer(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	p1, _ := fs.CreatePlayer(ctx, "two_p1")
	p2, _ := fs.CreatePlayer(ctx, "two_p2")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "TWOP0001", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	raw, _ := json.Marshal(engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}})
	gs, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", raw, nil, store.SessionModeCasual)

	if _, err := svc.Surrender(ctx, gs.ID, p1.ID); err != nil {
		t.Fatalf("Surrender: %v", err)
	}

	evt := onlyFinishedEvent(t, fs)
	if !slices.Equal(evt.SurrenderedPlayerIDs, []string{p1.ID.String()}) {
		t.Errorf("surrendered_player_ids = %v, want [%s]", evt.SurrenderedPlayerIDs, p1.ID)
	}
	if got := eventPlayer(evt, p1.ID); got.Outcome != sharedEvents.OutcomeForfeit || got.Rank != 2 {
		t.Errorf("surrenderer: %+v, want forfeit rank 2", got)
	}
	if got := eventPlayer(evt, p2.ID); got.Outcome != sharedEvents.OutcomeWin || got.Rank != 1 {
		t.Errorf("opponent: %+v, want win rank 1", got)
	}
	for _, p := range fs.GameResultPlayers[gs.ID] {
		if p.PlayerID == p1.ID && p.Outcome != store.OutcomeForgeit {
			t.Errorf("stored surrenderer outcome = %s, want forfeit", p.Outcome)
		}
	}
}

// After a withdrawal the players still in the game decide pause on their
// own, and the leaver has no vote.
func TestSurrender_LeaverHasNoPauseVote(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)

	if _, err := svc.Surrender(ctx, gs.ID, ids[2]); err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if _, err := svc.VotePause(ctx, gs.ID, ids[2]); !errors.Is(err, runtime.ErrNotParticipant) {
		t.Errorf("leaver pause vote: got %v, want ErrNotParticipant", err)
	}
	first, err := svc.VotePause(ctx, gs.ID, ids[0])
	if err != nil {
		t.Fatalf("VotePause: %v", err)
	}
	if first.Required != 2 {
		t.Errorf("Required = %d, want the 2 players still in the game", first.Required)
	}
	res, err := svc.VotePause(ctx, gs.ID, ids[1])
	if err != nil {
		t.Fatalf("VotePause: %v", err)
	}
	if !res.AllVoted {
		t.Error("the two remaining players voted but the session did not pause")
	}
}

// A withdrawal during the ready check arms no turn timer and tells the
// caller the game has not started, so no bot is fired.
func TestSurrender_DuringReadyCheckLeavesTimersAlone(t *testing.T) {
	svc, fs, timer := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)
	gs.ReadyPlayers = []string{ids[0].String(), ids[1].String()}
	fs.Sessions[gs.ID] = gs

	res, err := svc.Surrender(ctx, gs.ID, ids[2])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if res.IsOver || !res.BeforeStart {
		t.Errorf("over=%v beforeStart=%v, want the session to go on, not started", res.IsOver, res.BeforeStart)
	}
	if len(timer.Scheduled)+len(timer.ScheduledIn)+len(timer.Cancelled) != 0 {
		t.Errorf("turn timer touched before the game started: %+v", timer)
	}
}

// A bystander leaving does not reset the clock of the player on the move.
func TestSurrender_BystanderKeepsTurnClock(t *testing.T) {
	svc, fs, timer := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)
	timeout := 60
	gs.TurnTimeoutSecs = &timeout
	gs.LastMoveAt = time.Now().Add(-40 * time.Second)
	fs.Sessions[gs.ID] = gs

	res, err := svc.Surrender(ctx, gs.ID, ids[2])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if res.BeforeStart {
		t.Error("BeforeStart set on a started game")
	}
	if len(timer.Scheduled) != 0 || len(timer.ScheduledIn) != 1 {
		t.Fatalf("want one ScheduleIn with the time left, got Schedule=%d ScheduleIn=%d", len(timer.Scheduled), len(timer.ScheduledIn))
	}
	if d := timer.ScheduledIn[0].Delay; d <= 0 || d > 21*time.Second {
		t.Errorf("turn re-armed for %s, want about the 20s that were left", d)
	}
	if got := fs.Sessions[gs.ID].LastMoveAt; time.Since(got) < 39*time.Second {
		t.Error("last_move_at was reset by a bystander's withdrawal")
	}
}

// A withdrawal that ends the match by the game's own rule (the remaining
// player wins the round and reaches the token goal) is a normal win: only
// the leaver is a forfeit, the player knocked out of the round lost.
func TestSurrender_WithdrawalEndingByGameRuleIsNormalWin(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccess(t, fs, 3)

	var st engine.GameState
	_ = json.Unmarshal(gs.State, &st)
	goal := 5
	st.Data["tokens_to_win"] = goal
	st.Data["tokens"] = map[string]any{ids[0].String(): goal - 1, ids[1].String(): 0, ids[2].String(): 0}
	st.Data["eliminated"] = []string{ids[2].String()}
	gs.State, _ = json.Marshal(st)
	fs.Sessions[gs.ID] = gs

	res, err := svc.Surrender(ctx, gs.ID, ids[1])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !res.IsOver || res.Result.EndedBy != string(store.EndedByNormal) {
		t.Fatalf("over=%v ended_by=%v, want a normal win", res.IsOver, res.Result)
	}
	evt := onlyFinishedEvent(t, fs)
	if evt.EndedBy != string(store.EndedByNormal) {
		t.Errorf("event ended_by = %s, want win", evt.EndedBy)
	}
	for _, tc := range []struct {
		id      uuid.UUID
		outcome string
		rank    int
	}{
		{ids[0], sharedEvents.OutcomeWin, 1},
		{ids[2], sharedEvents.OutcomeLoss, 2},
		{ids[1], sharedEvents.OutcomeForfeit, 3},
	} {
		if got := eventPlayer(evt, tc.id); got.Outcome != tc.outcome || got.Rank != tc.rank {
			t.Errorf("player %s: outcome %q rank %d, want %q rank %d", tc.id, got.Outcome, got.Rank, tc.outcome, tc.rank)
		}
	}
}
