package store_test

import (
	"context"
	"testing"

	"github.com/recess/game-server/internal/platform/store"
)

// Per game stats count every finished result, leave aborted ones out, and
// compute win rate and streaks from competitive results only.
func TestListPlayerGameStats(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, guest, room := setupRoom(t, s)

	record := func(gameID string, ownerOutcome, guestOutcome store.Outcome) {
		t.Helper()
		session := createSession(t, s, room.ID)
		params := store.CreateGameResultParams{
			SessionID: session.ID,
			GameID:    gameID,
			EndedBy:   store.EndedByNormal,
			Players: []store.GameResultPlayer{
				{PlayerID: owner.ID, Seat: 0, Outcome: ownerOutcome},
				{PlayerID: guest.ID, Seat: 1, Outcome: guestOutcome},
			},
		}
		switch {
		case ownerOutcome == store.OutcomeWin:
			params.WinnerID = &owner.ID
		case guestOutcome == store.OutcomeWin:
			params.WinnerID = &guest.ID
		case ownerOutcome == store.OutcomeDraw:
			params.EndedBy, params.IsDraw = store.EndedByDraw, true
		case ownerOutcome == store.OutcomeAborted:
			params.EndedBy = store.EndedByAdmin
		case ownerOutcome == store.OutcomeCooperative:
			params.Team = &store.TeamResult{Outcome: "completed", Score: 3, MaxScore: 5}
		}
		if _, err := s.CreateGameResult(ctx, params); err != nil {
			t.Fatalf("CreateGameResult %s %s: %v", gameID, ownerOutcome, err)
		}
		// Finished, so the room's next game can start.
		if err := s.FinishSession(ctx, session.ID); err != nil {
			t.Fatalf("FinishSession: %v", err)
		}
	}
	win, loss, draw := store.OutcomeWin, store.OutcomeLoss, store.OutcomeDraw

	// tictactoe, oldest first: W W L W D W W W -> best 3, current 3.
	for _, o := range []store.Outcome{win, win, loss, win, draw, win, win, win} {
		opp := loss
		switch o {
		case loss:
			opp = win
		case draw:
			opp = draw
		}
		record("tictactoe", o, opp)
	}
	// borderwatch: W, aborted, cooperative, W: the run is not broken.
	record("borderwatch", win, loss)
	record("borderwatch", store.OutcomeAborted, store.OutcomeAborted)
	record("borderwatch", store.OutcomeCooperative, store.OutcomeCooperative)
	record("borderwatch", win, loss)
	// rootaccess: W L, then an aborted game that changes nothing.
	record("rootaccess", win, loss)
	record("rootaccess", loss, win)
	record("rootaccess", store.OutcomeAborted, store.OutcomeAborted)
	// containmentprotocol: cooperative only, so no win rate.
	record("containmentprotocol", store.OutcomeCooperative, store.OutcomeCooperative)

	got, err := s.ListPlayerGameStats(ctx, owner.ID)
	if err != nil {
		t.Fatalf("ListPlayerGameStats: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d games, want 4: %+v", len(got), got)
	}
	ttt, bw, ra, coop := got[0], got[1], got[2], got[3]
	if ttt.GameID != "tictactoe" || bw.GameID != "borderwatch" || ra.GameID != "rootaccess" || coop.GameID != "containmentprotocol" {
		t.Fatalf("order = %s, %s, %s, %s; want most played first", ttt.GameID, bw.GameID, ra.GameID, coop.GameID)
	}
	if bw.GamesPlayed != 3 || bw.Cooperative != 1 || bw.CurrentStreak != 2 || bw.BestStreak != 2 {
		t.Errorf("borderwatch = %+v, want 3 played, streak 2 across the aborted and cooperative games", bw)
	}
	if ttt.GamesPlayed != 8 || ttt.Wins != 6 || ttt.Losses != 1 || ttt.Draws != 1 {
		t.Errorf("tictactoe totals = %+v", ttt)
	}
	if ttt.WinRate == nil || *ttt.WinRate != 0.75 {
		t.Errorf("tictactoe win rate = %v, want 0.75", ttt.WinRate)
	}
	if ttt.BestStreak != 3 || ttt.CurrentStreak != 3 {
		t.Errorf("tictactoe streaks = best %d current %d, want 3 and 3", ttt.BestStreak, ttt.CurrentStreak)
	}
	if ra.GamesPlayed != 2 || ra.BestStreak != 1 || ra.CurrentStreak != 0 {
		t.Errorf("rootaccess = %+v, want 2 played (aborted left out), best 1, current 0", ra)
	}
	if coop.GamesPlayed != 1 || coop.Cooperative != 1 || coop.WinRate != nil || coop.BestStreak != 0 {
		t.Errorf("cooperative = %+v, want 1 played, no win rate, no streak", coop)
	}

	// The opponent's stats are their own rows only.
	guestStats, err := s.ListPlayerGameStats(ctx, guest.ID)
	if err != nil {
		t.Fatalf("ListPlayerGameStats guest: %v", err)
	}
	if guestStats[0].GameID != "tictactoe" || guestStats[0].Wins != 1 || guestStats[0].CurrentStreak != 0 {
		t.Errorf("guest tictactoe = %+v", guestStats[0])
	}
}

func TestListPlayerGameStats_NoGames(t *testing.T) {
	s := newTestStore(t)
	owner, _, _ := setupRoom(t, s)
	got, err := s.ListPlayerGameStats(context.Background(), owner.ID)
	if err != nil {
		t.Fatalf("ListPlayerGameStats: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want an empty, non-nil slice", got)
	}
}
