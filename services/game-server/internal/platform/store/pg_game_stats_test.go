package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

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

// Solo runs count as games played and in the solo figures, never in the
// outcome counts, the win rate or the streaks, per game and globally; match
// history marks them.
func TestPlayerStats_SoloRunsApart(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, guest, room := setupRoom(t, s)
	// Every session ends before the next starts: a room holds at most one
	// active session.
	finish := func(id uuid.UUID) {
		t.Helper()
		if err := s.FinishSession(ctx, id); err != nil {
			t.Fatalf("FinishSession: %v", err)
		}
	}

	table := func(ownerOutcome, guestOutcome store.Outcome) {
		t.Helper()
		session := createSession(t, s, room.ID)
		params := store.CreateGameResultParams{
			SessionID: session.ID, GameID: "tictactoe", EndedBy: store.EndedByNormal,
			Players: []store.GameResultPlayer{
				{PlayerID: owner.ID, Seat: 0, Outcome: ownerOutcome},
				{PlayerID: guest.ID, Seat: 1, Outcome: guestOutcome},
			},
		}
		if ownerOutcome == store.OutcomeWin {
			params.WinnerID = &owner.ID
		} else {
			params.WinnerID = &guest.ID
		}
		if _, err := s.CreateGameResult(ctx, params); err != nil {
			t.Fatalf("CreateGameResult table: %v", err)
		}
		finish(session.ID)
	}
	solo := func(outcome store.Outcome, endedBy store.EndedBy, team store.TeamResult) {
		t.Helper()
		session, err := s.CreateSoloGameSession(ctx, room.ID, "tictactoe", []byte(`{"data":{}}`))
		if err != nil {
			t.Fatalf("CreateSoloGameSession: %v", err)
		}
		if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{
			SessionID: session.ID, GameID: "tictactoe", EndedBy: endedBy,
			Players: []store.GameResultPlayer{{PlayerID: owner.ID, Seat: 0, Outcome: outcome}},
			Team:    &team,
		}); err != nil {
			t.Fatalf("CreateGameResult solo: %v", err)
		}
		finish(session.ID)
	}

	// Oldest first: W, solo completed 7, solo surrender 9, W, L, W,
	// solo idle expiry 2. The table record reads W W L W.
	table(store.OutcomeWin, store.OutcomeLoss)
	solo(store.OutcomeCooperative, store.EndedByNormal, store.TeamResult{Outcome: "completed", Score: 7, MaxScore: 10})
	solo(store.OutcomeForgeit, store.EndedByForfeit, store.TeamResult{Outcome: "defeat", Score: 9, MaxScore: 10})
	table(store.OutcomeWin, store.OutcomeLoss)
	table(store.OutcomeLoss, store.OutcomeWin)
	table(store.OutcomeWin, store.OutcomeLoss)
	solo(store.OutcomeCooperative, store.EndedByTimeout, store.TeamResult{Outcome: "defeat", Score: 2, MaxScore: 10})

	games, err := s.ListPlayerGameStats(ctx, owner.ID)
	if err != nil {
		t.Fatalf("ListPlayerGameStats: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("got %d games, want 1", len(games))
	}
	g := games[0]
	if g.GamesPlayed != 7 || g.Wins != 3 || g.Losses != 1 || g.Draws != 0 || g.Forfeits != 0 || g.Cooperative != 0 {
		t.Errorf("totals = %+v, want 7 played, 3 wins, 1 loss and nothing else", g)
	}
	if g.Solo != 3 || g.BestSoloScore == nil || *g.BestSoloScore != 9 {
		t.Errorf("solo = %d best = %v, want 3 and 9", g.Solo, g.BestSoloScore)
	}
	if g.WinRate == nil || *g.WinRate != 0.75 {
		t.Errorf("win rate = %v, want 0.75 (table games only)", g.WinRate)
	}
	if g.CurrentStreak != 1 || g.BestStreak != 2 {
		t.Errorf("streaks = current %d best %d, want 1 and 2 (solo runs skipped)", g.CurrentStreak, g.BestStreak)
	}

	// The guest played only table games: no solo figures.
	guestGames, err := s.ListPlayerGameStats(ctx, guest.ID)
	if err != nil || len(guestGames) != 1 || guestGames[0].Solo != 0 || guestGames[0].BestSoloScore != nil {
		t.Errorf("guest = %+v, %v; want no solo figures", guestGames, err)
	}

	totals, err := s.GetPlayerStats(ctx, owner.ID)
	if err != nil {
		t.Fatalf("GetPlayerStats: %v", err)
	}
	if totals.TotalGames != 7 || totals.Wins != 3 || totals.Losses != 1 || totals.Draws != 0 || totals.Forfeits != 0 {
		t.Errorf("global = %+v, want 7 games, 3 wins, 1 loss, no forfeit", totals)
	}

	matches, err := s.ListPlayerMatches(ctx, owner.ID, 10, 0)
	if err != nil {
		t.Fatalf("ListPlayerMatches: %v", err)
	}
	soloRows := 0
	for _, m := range matches {
		if m.Solo {
			soloRows++
			if m.OpponentID != nil || m.Team == nil {
				t.Errorf("solo row = %+v, want no opponent and a team result", m)
			}
		}
	}
	if len(matches) != 7 || soloRows != 3 {
		t.Errorf("matches = %d with %d solo, want 7 with 3", len(matches), soloRows)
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
