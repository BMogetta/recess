package runtime_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	sharedEvents "github.com/recess/shared/events"
)

// seedRankedReadyCheck seats the table like seedRootAccessTable, in a ranked
// session still in the ready check with only the players in ready voted.
func seedRankedReadyCheck(t *testing.T, fs *testutil.FakeStore, bots []bool, ready []int) (store.GameSession, []uuid.UUID) {
	t.Helper()
	gs, ids := seedRootAccessTable(t, fs, bots)
	gs.Mode = store.SessionModeRanked
	gs.ReadyPlayers = nil
	for _, i := range ready {
		gs.ReadyPlayers = append(gs.ReadyPlayers, ids[i].String())
	}
	fs.Sessions[gs.ID] = gs
	return gs, ids
}

// checkReadyTimeoutEnd asserts a session ended as a ready timeout: the
// stored result and game.session.finished agree, ended_by ready_timeout
// (so rating-service and user-service treat it as aborted), no ranks, the
// leavers forfeit (match-service counts a forfeit in a ranked ready timeout
// as a no-show) and winners as listed.
func checkReadyTimeoutEnd(t *testing.T, fs *testutil.FakeStore, gs store.GameSession, leavers, winners []uuid.UUID) {
	t.Helper()
	res := fs.GameResults[gs.ID]
	if res.EndedBy != store.EndedByReadyTimeout {
		t.Errorf("stored ended_by = %s, want ready_timeout", res.EndedBy)
	}
	stored := map[uuid.UUID]store.Outcome{}
	for _, p := range fs.GameResultPlayers[gs.ID] {
		stored[p.PlayerID] = p.Outcome
	}
	evt := onlyFinishedEvent(t, fs)
	if evt.EndedBy != sharedEvents.EndedByReadyTimeout || evt.Mode != string(store.SessionModeRanked) {
		t.Errorf("event ended_by=%s mode=%s", evt.EndedBy, evt.Mode)
	}
	for _, id := range leavers {
		if stored[id] != store.OutcomeForgeit {
			t.Errorf("leaver %s stored %q, want forfeit", id, stored[id])
		}
		if got := eventPlayer(evt, id); got.Outcome != sharedEvents.OutcomeForfeit || got.Rank != 0 {
			t.Errorf("leaver %s in event: %+v, want forfeit and no rank", id, got)
		}
		if res.WinnerID != nil && *res.WinnerID == id {
			t.Errorf("leaver %s is the stored winner", id)
		}
		if evt.WinnerID == id.String() {
			t.Errorf("leaver %s is the event's winner", id)
		}
	}
	for _, id := range winners {
		if stored[id] != store.OutcomeWin {
			t.Errorf("winner %s stored %q, want win", id, stored[id])
		}
		if got := eventPlayer(evt, id); got.Outcome != sharedEvents.OutcomeWin || got.Rank != 0 {
			t.Errorf("winner %s in event: %+v, want win and no rank", id, got)
		}
	}
}

// Ranked {human, human, bot}, only the bot ready: both humans surrender
// during the ready check. The second surrender also ends the game by its
// own rule (one player left), but the game never started: the session ends
// as a ready timeout, not as a rated forfeit won by the bot.
func TestWithdrawBeforeStart_GameEndingWithdrawalIsReadyTimeout(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRankedReadyCheck(t, fs, []bool{false, false, true}, []int{2})

	if res, err := svc.Surrender(ctx, gs.ID, ids[0]); err != nil || res.IsOver {
		t.Fatalf("first surrender: over=%v err=%v, want the ready check to go on", res.IsOver, err)
	}
	res, err := svc.Surrender(ctx, gs.ID, ids[1])
	if err != nil {
		t.Fatalf("second surrender: %v", err)
	}
	if !res.IsOver || res.Result.EndedBy != string(store.EndedByReadyTimeout) {
		t.Fatalf("over=%v result=%+v, want a ready_timeout end", res.IsOver, res.Result)
	}
	checkReadyTimeoutEnd(t, fs, gs, []uuid.UUID{ids[0], ids[1]}, []uuid.UUID{ids[2]})
}

// Ranked {human, bot}, only the bot ready: the human's surrender during the
// ready check ends the session as a ready timeout.
func TestWithdrawBeforeStart_TwoSeatsIsReadyTimeout(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	gs, ids := seedRankedReadyCheck(t, fs, []bool{false, true}, []int{1})

	res, err := svc.Surrender(context.Background(), gs.ID, ids[0])
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if !res.IsOver || res.Result.EndedBy != string(store.EndedByReadyTimeout) {
		t.Fatalf("over=%v result=%+v, want a ready_timeout end", res.IsOver, res.Result)
	}
	checkReadyTimeoutEnd(t, fs, gs, []uuid.UUID{ids[0]}, []uuid.UUID{ids[1]})
}

// Seats bot, bot, H2 (not ready), H1 (ready). H2 surrenders, then H1: a
// withdrawn player who had readied up is still out of the game, never the
// winner, and forfeit everywhere (stored result, event, surrender result).
func TestWithdrawBeforeStart_ReadyLeaverNeverWins(t *testing.T) {
	svc, fs, _ := newWithdrawRuntime(t)
	ctx := context.Background()
	gs, ids := seedRankedReadyCheck(t, fs, []bool{true, true, false, false}, []int{0, 1, 3})
	h2, h1 := ids[2], ids[3]

	if res, err := svc.Surrender(ctx, gs.ID, h2); err != nil || res.IsOver {
		t.Fatalf("H2 surrender: over=%v err=%v, want the ready check to go on", res.IsOver, err)
	}
	res, err := svc.Surrender(ctx, gs.ID, h1)
	if err != nil {
		t.Fatalf("H1 surrender: %v", err)
	}
	if !res.IsOver || res.Result.WinnerID == nil || string(*res.Result.WinnerID) == h1.String() {
		t.Errorf("surrender result = %+v, want a bot as the winner", res.Result)
	}
	checkReadyTimeoutEnd(t, fs, gs, []uuid.UUID{h1, h2}, []uuid.UUID{ids[0], ids[1]})
}
