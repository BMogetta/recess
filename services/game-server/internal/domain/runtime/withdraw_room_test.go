package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	"github.com/recess/game-server/internal/testutil/simgame"
	sharedEvents "github.com/recess/shared/events"
)

// seedRootAccessTable starts a Root Access session like seedRootAccess, with
// a bot in each seat that bots marks, in a room that is in progress.
func seedRootAccessTable(t *testing.T, fs *testutil.FakeStore, bots []bool) (store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	ids := make([]uuid.UUID, len(bots))
	for i, isBot := range bots {
		var p store.Player
		if isBot {
			p, _ = fs.CreateBotPlayer(ctx, "bot:easy:"+uuid.NewString()[:6], "easy")
		} else {
			p, _ = fs.CreatePlayer(ctx, "ra_h_"+uuid.NewString()[:6])
		}
		ids[i] = p.ID
	}
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "rootaccess", OwnerID: ids[0], MaxPlayers: len(ids),
	})
	players := make([]engine.Player, len(ids))
	for i, id := range ids {
		_ = fs.AddPlayerToRoom(ctx, room.ID, id, i)
		players[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	_ = fs.UpdateRoomStatus(ctx, room.ID, store.RoomStatusInProgress)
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

type placement struct {
	id      uuid.UUID
	outcome string
	rank    int
}

func checkPlacements(t *testing.T, evt sharedEvents.GameSessionFinished, want []placement) {
	t.Helper()
	for _, tc := range want {
		if got := eventPlayer(evt, tc.id); got.Outcome != tc.outcome || got.Rank != tc.rank {
			t.Errorf("player %s: outcome %q rank %d, want %q rank %d", tc.id, got.Outcome, got.Rank, tc.outcome, tc.rank)
		}
	}
}

// A player who leaves a game that goes on with other humans is no longer
// held by its room: they may create or join another one at once, while the
// players still at the table stay in it.
func TestSurrender_HumansLeftFreesLeaverFromRoom(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, false, true})

	res, err := svc.Surrender(ctx, gs.ID, ids[1])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if res.IsOver {
		t.Fatal("session ended while a human still plays")
	}
	if busy, _ := fs.IsPlayerInActiveRoom(ctx, ids[1]); busy {
		t.Error("the leaver is still held by the room")
	}
	if busy, _ := fs.IsPlayerInActiveRoom(ctx, ids[0]); !busy {
		t.Error("a player still at the table was freed from the room")
	}
	if got := fs.Rooms[gs.RoomID].Status; got != store.RoomStatusInProgress {
		t.Errorf("room status = %s, want in_progress", got)
	}
}

// When the last human leaves, the bots do not play on alone: the session
// ends at once by forfeit, the bots share a draw above the leaver, the room
// is finished and the turn timer is disarmed, not re-armed.
func TestSurrender_OnlyBotsLeftEndsSession(t *testing.T) {
	svc, fs, timer := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, true, true})

	res, err := svc.Surrender(ctx, gs.ID, ids[0])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !res.IsOver || res.Result == nil {
		t.Fatalf("over=%v result=%+v, want the session ended", res.IsOver, res.Result)
	}
	if res.Result.EndedBy != string(store.EndedByForfeit) || res.Result.Status != engine.ResultDraw || res.Result.WinnerID != nil {
		t.Errorf("result = %+v, want a forfeit with no winner", res.Result)
	}
	if fs.Sessions[gs.ID].FinishedAt == nil {
		t.Error("session not finished")
	}
	if got := fs.Rooms[gs.RoomID].Status; got != store.RoomStatusFinished {
		t.Errorf("room status = %s, want finished", got)
	}
	if len(timer.Scheduled)+len(timer.ScheduledIn) != 0 || len(timer.Cancelled) != 1 {
		t.Errorf("timers: scheduled=%d scheduledIn=%d cancelled=%d, want only the turn cancelled",
			len(timer.Scheduled), len(timer.ScheduledIn), len(timer.Cancelled))
	}

	outcomes := map[uuid.UUID]store.Outcome{}
	for _, p := range fs.GameResultPlayers[gs.ID] {
		outcomes[p.PlayerID] = p.Outcome
	}
	if outcomes[ids[0]] != store.OutcomeForgeit || outcomes[ids[1]] != store.OutcomeDraw || outcomes[ids[2]] != store.OutcomeDraw {
		t.Errorf("stored outcomes = %v, want the leaver forfeit and both bots draw", outcomes)
	}
	evt := onlyFinishedEvent(t, fs)
	if evt.EndedBy != string(store.EndedByForfeit) || !slices.Equal(evt.SurrenderedPlayerIDs, []string{ids[0].String()}) {
		t.Errorf("event ended_by=%s surrendered=%v", evt.EndedBy, evt.SurrenderedPlayerIDs)
	}
	checkPlacements(t, evt, []placement{
		{ids[1], sharedEvents.OutcomeDraw, 1},
		{ids[2], sharedEvents.OutcomeDraw, 1},
		{ids[0], sharedEvents.OutcomeForfeit, 2},
	})
	if busy, _ := fs.IsPlayerInActiveRoom(ctx, ids[0]); busy {
		t.Error("the leaver is still held by the room")
	}
	if _, err := svc.ApplyMove(ctx, gs.ID, ids[1], map[string]any{"card": "firewall"}); !errors.Is(err, runtime.ErrGameOver) {
		t.Errorf("bot move after the end: err = %v, want ErrGameOver", err)
	}
}

// Two humans with bots: the first leaver lets the other human play on, the
// second one ends the session, and both keep their forfeit, placed in
// reverse order of leaving.
func TestSurrender_SecondHumanLeavingEndsBotTable(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, false, true, true})

	if res, err := svc.Surrender(ctx, gs.ID, ids[1]); err != nil || res.IsOver {
		t.Fatalf("first Surrender: over=%v err=%v, want the game to go on", res.IsOver, err)
	}
	res, err := svc.Surrender(ctx, gs.ID, ids[0])
	if err != nil {
		t.Fatalf("second Surrender: %v", err)
	}
	if !res.IsOver || res.Result.EndedBy != string(store.EndedByForfeit) {
		t.Fatalf("over=%v result=%+v, want a forfeit end", res.IsOver, res.Result)
	}
	checkPlacements(t, onlyFinishedEvent(t, fs), []placement{
		{ids[2], sharedEvents.OutcomeDraw, 1},
		{ids[3], sharedEvents.OutcomeDraw, 1},
		{ids[0], sharedEvents.OutcomeForfeit, 2},
		{ids[1], sharedEvents.OutcomeForfeit, 3},
	})
}

// The last human leaving during the ready check ends the session too, the
// way the ready timeout would have: ended_by ready_timeout (never rated),
// the ready bots winning, the leaver a forfeit in the event (a no-show for
// match-service). The ready timeout is disarmed instead of deciding later.
func TestSurrender_OnlyBotsLeftDuringReadyCheck(t *testing.T) {
	svc, fs, timer := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, true, true})
	gs.ReadyPlayers = []string{ids[1].String(), ids[2].String()}
	gs.Mode = store.SessionModeRanked
	fs.Sessions[gs.ID] = gs

	res, err := svc.Surrender(ctx, gs.ID, ids[0])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !res.IsOver || res.Result.EndedBy != string(store.EndedByReadyTimeout) {
		t.Fatalf("over=%v result=%+v, want a ready_timeout end", res.IsOver, res.Result)
	}
	evt := onlyFinishedEvent(t, fs)
	if evt.EndedBy != sharedEvents.EndedByReadyTimeout || evt.Mode != string(store.SessionModeRanked) {
		t.Errorf("event ended_by=%s mode=%s", evt.EndedBy, evt.Mode)
	}
	for _, tc := range []struct {
		id      uuid.UUID
		outcome string
	}{
		{ids[0], sharedEvents.OutcomeForfeit},
		{ids[1], sharedEvents.OutcomeWin},
		{ids[2], sharedEvents.OutcomeWin},
	} {
		if got := eventPlayer(evt, tc.id); got.Outcome != tc.outcome || got.Rank != 0 {
			t.Errorf("player %s: outcome %q rank %d, want %q and no rank", tc.id, got.Outcome, got.Rank, tc.outcome)
		}
	}
	if got := fs.Rooms[gs.RoomID].Status; got != store.RoomStatusFinished {
		t.Errorf("room status = %s, want finished", got)
	}
	if !slices.Equal(timer.ReadyCancelled, []uuid.UUID{gs.ID}) {
		t.Errorf("ready timer cancelled = %v, want this session", timer.ReadyCancelled)
	}
	if len(timer.Cancelled) != 0 {
		t.Errorf("turn timer cancelled before the game started: %v", timer.Cancelled)
	}
}

// The owner leaving a game that goes on keeps the room's owner until the
// game ends. At the rematch the leaver takes no part: they cannot vote, the
// players left decide it, and the claim frees the leaver's seat and hands
// the room to the first human left.
func TestSurrender_OwnerLeavesThenRematchFreesSeat(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, false, false})

	if _, err := svc.Surrender(ctx, gs.ID, ids[0]); err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if busy, _ := fs.IsPlayerInActiveRoom(ctx, ids[0]); busy {
		t.Error("the owner who left is still held by the room")
	}
	// The remaining two finish the game.
	_ = fs.FinishSession(ctx, gs.ID)
	_ = fs.UpdateRoomStatus(ctx, gs.RoomID, store.RoomStatusFinished)

	if _, _, _, _, _, err := svc.VoteRematch(ctx, gs.ID, ids[0]); !errors.Is(err, runtime.ErrNotParticipant) {
		t.Errorf("leaver's rematch vote: err = %v, want ErrNotParticipant", err)
	}
	votes, total, _, claimed, _, err := svc.VoteRematch(ctx, gs.ID, ids[1])
	if err != nil || claimed || len(votes) != 1 || total != 2 {
		t.Fatalf("first vote: votes=%d total=%d claimed=%v err=%v, want 1 of 2", len(votes), total, claimed, err)
	}
	_, total, _, claimed, _, err = svc.VoteRematch(ctx, gs.ID, ids[2])
	if err != nil || !claimed || total != 2 {
		t.Fatalf("second vote: total=%d claimed=%v err=%v, want the claim", total, claimed, err)
	}

	room := fs.Rooms[gs.RoomID]
	if room.Status != store.RoomStatusWaiting || room.OwnerID != ids[1] {
		t.Errorf("room status=%s owner=%s, want waiting and owned by %s", room.Status, room.OwnerID, ids[1])
	}
	var seated []uuid.UUID
	for _, p := range fs.RoomPlayers[gs.RoomID] {
		seated = append(seated, p.PlayerID)
	}
	if !slices.Equal(seated, []uuid.UUID{ids[1], ids[2]}) {
		t.Errorf("seated after the rematch claim = %v, want the two who stayed", seated)
	}
	for i, p := range fs.RoomPlayers[gs.RoomID] {
		if p.Seat != i {
			t.Errorf("seat of %s = %d, want %d (renumbered)", p.PlayerID, p.Seat, i)
		}
	}
	if busy, _ := fs.IsPlayerInActiveRoom(ctx, ids[0]); busy {
		t.Error("the reopened room holds the player who left")
	}

	// The leaver takes a seat again in the reopened room: that seat holds
	// them, so they cannot sit in a second room at the same time.
	if _, err := fs.AddPlayerToRoomNextSeat(ctx, gs.RoomID, ids[0]); err != nil {
		t.Fatalf("rejoin: %v", err)
	}
	if busy, _ := fs.IsPlayerInActiveRoom(ctx, ids[0]); !busy {
		t.Error("a seat taken again after the withdrawal does not hold the player")
	}
}

// failSeatsStore fails to free withdrawn seats.
type failSeatsStore struct{ *testutil.FakeStore }

func (f failSeatsStore) WithTx(_ context.Context, fn func(store.Store) error) error { return fn(f) }
func (failSeatsStore) RemoveWithdrawnSeats(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, errors.New("seats unavailable")
}

// A claim whose seats cannot be freed fails, and leaves the room as it was:
// not reopened, the owner unchanged.
func TestVoteRematch_FreeingSeatsFails(t *testing.T) {
	fs := testutil.NewFakeStore()
	svc := runtime.New(failSeatsStore{fs}, &fakeRegistry{game: &rootaccess.RootAccess{}}, nil, nil, nil)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, false, false})
	if _, err := svc.Surrender(ctx, gs.ID, ids[0]); err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	_ = fs.FinishSession(ctx, gs.ID)
	_ = fs.UpdateRoomStatus(ctx, gs.RoomID, store.RoomStatusFinished)

	_, _ = svc.CastRematchVote(ctx, gs.ID, ids[1])
	if _, err := svc.CastRematchVote(ctx, gs.ID, ids[2]); err == nil {
		t.Fatal("the claim succeeded without freeing the seats")
	}
	if room := fs.Rooms[gs.RoomID]; room.Status != store.RoomStatusFinished || room.OwnerID != ids[0] {
		t.Errorf("room status=%s owner=%s, want unchanged", room.Status, room.OwnerID)
	}
}

// When nobody at the table had readied up, the last human leaving during
// the ready check ends it as the ready timeout would: a draw, no winner.
func TestSurrender_OnlyBotsLeftNobodyReady(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	gs, ids := seedRootAccessTable(t, fs, []bool{false, true, true})
	gs.ReadyPlayers = nil
	fs.Sessions[gs.ID] = gs

	res, err := svc.Surrender(context.Background(), gs.ID, ids[0])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !res.IsOver || res.Result.Status != engine.ResultDraw || res.Result.WinnerID != nil ||
		res.Result.EndedBy != string(store.EndedByReadyTimeout) {
		t.Errorf("result = %+v, want a ready_timeout draw", res.Result)
	}
}

// A rematch with no withdrawal keeps the room as it was.
func TestVoteRematch_NoWithdrawalKeepsSeatsAndOwner(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRootAccessTable(t, fs, []bool{false, false, true})
	_ = fs.FinishSession(ctx, gs.ID)
	_ = fs.UpdateRoomStatus(ctx, gs.RoomID, store.RoomStatusFinished)

	_, _, _, _, _, _ = svc.VoteRematch(ctx, gs.ID, ids[0])
	_, _, _, claimed, _, err := svc.VoteRematch(ctx, gs.ID, ids[1])
	if err != nil || !claimed {
		t.Fatalf("claimed=%v err=%v, want the claim", claimed, err)
	}
	if room := fs.Rooms[gs.RoomID]; room.Status != store.RoomStatusWaiting || room.OwnerID != ids[0] {
		t.Errorf("room status=%s owner=%s", room.Status, room.OwnerID)
	}
	if n := len(fs.RoomPlayers[gs.RoomID]); n != 3 {
		t.Errorf("seats after the rematch = %d, want 3", n)
	}
}

// In a simultaneous phase the last human leaving ends the session as well:
// the bots' pending commits are dropped and nothing is revealed.
func TestSimultaneous_LastHumanLeavingEndsSession(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 3}, 1, 2)
	ctx := context.Background()

	r, err := e.svc.Surrender(ctx, e.session.ID, e.players[0])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !r.IsOver || r.Result.EndedBy != string(store.EndedByForfeit) || r.Result.Status != engine.ResultDraw {
		t.Fatalf("over=%v result=%+v, want a forfeit end", r.IsOver, r.Result)
	}
	if commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, e.session.MoveCount); len(commits) != 0 {
		t.Errorf("commits left after the end: %d", len(commits))
	}
	if moves := e.moves(t); len(moves) != 1 || moves[0].PlayerID != e.players[0] {
		t.Errorf("moves = %v, want only the withdrawal", movePlayers(moves))
	}
	if _, cancelled, _ := e.timer.snapshot(); len(cancelled) != 1 {
		t.Errorf("phase timer cancelled %v, want once", cancelled)
	}
}
