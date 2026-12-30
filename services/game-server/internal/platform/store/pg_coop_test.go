package store_test

import (
	"context"
	"testing"

	"github.com/recess/game-server/internal/platform/store"
)

// A cooperative result round-trips its team columns, its players count as
// played but neither won nor lost, and match history carries the team result.
func TestCreateGameResult_Cooperative(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	owner, guest, room := setupRoom(t, s)
	session := createSession(t, s, room.ID)

	team := &store.TeamResult{Outcome: "completed", Score: 18, MaxScore: 25}
	created, err := s.CreateGameResult(ctx, store.CreateGameResultParams{
		SessionID: session.ID,
		GameID:    "containmentprotocol",
		EndedBy:   store.EndedByNormal,
		Team:      team,
		Players: []store.GameResultPlayer{
			{PlayerID: owner.ID, Seat: 0, Outcome: store.OutcomeCooperative},
			{PlayerID: guest.ID, Seat: 1, Outcome: store.OutcomeCooperative},
		},
	})
	if err != nil {
		t.Fatalf("CreateGameResult: %v", err)
	}
	if created.Team == nil || *created.Team != *team {
		t.Fatalf("created team = %+v, want %+v", created.Team, team)
	}

	fetched, err := s.GetGameResult(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetGameResult: %v", err)
	}
	if fetched.Team == nil || *fetched.Team != *team || fetched.WinnerID != nil {
		t.Fatalf("fetched = %+v team = %+v", fetched, fetched.Team)
	}

	stats, err := s.GetPlayerStats(ctx, owner.ID)
	if err != nil {
		t.Fatalf("GetPlayerStats: %v", err)
	}
	if stats.TotalGames != 1 || stats.Wins != 0 || stats.Losses != 0 || stats.Draws != 0 {
		t.Errorf("stats = %+v, want one game and no win, loss or draw", stats)
	}

	matches, err := s.ListPlayerMatches(ctx, owner.ID, 10, 0)
	if err != nil {
		t.Fatalf("ListPlayerMatches: %v", err)
	}
	if len(matches) != 1 || matches[0].Outcome != store.OutcomeCooperative || matches[0].Team == nil || *matches[0].Team != *team {
		t.Fatalf("matches = %+v", matches)
	}

	history, err := s.ListPlayerHistory(ctx, guest.ID, 10, 0)
	if err != nil {
		t.Fatalf("ListPlayerHistory: %v", err)
	}
	if len(history) != 1 || history[0].Team == nil {
		t.Fatalf("history = %+v", history)
	}
}

// A competitive result keeps NULL team columns.
func TestCreateGameResult_CompetitiveHasNoTeam(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	owner, guest, room := setupRoom(t, s)
	session := createSession(t, s, room.ID)
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{
		SessionID: session.ID,
		GameID:    "tictactoe",
		WinnerID:  &owner.ID,
		EndedBy:   store.EndedByNormal,
		Players: []store.GameResultPlayer{
			{PlayerID: owner.ID, Seat: 0, Outcome: store.OutcomeWin},
			{PlayerID: guest.ID, Seat: 1, Outcome: store.OutcomeLoss},
		},
	}); err != nil {
		t.Fatalf("CreateGameResult: %v", err)
	}
	fetched, err := s.GetGameResult(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetGameResult: %v", err)
	}
	if fetched.Team != nil {
		t.Fatalf("team = %+v, want nil", fetched.Team)
	}
}
