package consumer

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/events"
)

func handleEvent(t *testing.T, c *Consumer, evt events.GameSessionFinished) {
	t.Helper()
	evt.Meta = events.Meta{EventID: uuid.NewString(), Version: 1}
	evt.SessionID = uuid.NewString()
	b, err := json.Marshal(evt)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.handle(context.Background(), b); err != nil {
		t.Fatalf("handle: %v", err)
	}
}

// tableWin is a won competitive session for playerID.
func tableWin(playerID uuid.UUID) events.GameSessionFinished {
	return events.GameSessionFinished{
		GameID: "tictactoe", Mode: "casual", EndedBy: "win", WinnerID: playerID.String(),
		Players: []events.SessionPlayer{
			{PlayerID: playerID.String(), Outcome: events.OutcomeWin},
			{PlayerID: uuid.NewString(), Outcome: events.OutcomeLoss},
		},
	}
}

// soloRun is a solo session of playerID ending with outcome (cooperative, or
// forfeit after a surrender).
func soloRun(playerID uuid.UUID, endedBy, outcome, teamOutcome string) events.GameSessionFinished {
	return events.GameSessionFinished{
		GameID: "sologame", Mode: "casual", EndedBy: endedBy,
		Solo: true, Cooperative: true,
		Team:    &events.TeamResult{Outcome: teamOutcome, Score: 12, MaxScore: 30},
		Players: []events.SessionPlayer{{PlayerID: playerID.String(), Outcome: outcome}},
	}
}

func progress(st *fakeStore, playerID uuid.UUID, key string) store.PlayerAchievement {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.rows[playerID][key]
}

// A solo run counts as a game played, never as a win, and leaves the win
// streak alone, also when it ends in a surrender.
func TestHandle_SoloCountsAsPlayedNotWon(t *testing.T) {
	st := newFakeStore()
	c := &Consumer{store: st, pub: taskBuilder{}, log: slog.Default()}
	playerID := uuid.New()

	handleEvent(t, c, tableWin(playerID))
	handleEvent(t, c, tableWin(playerID))
	handleEvent(t, c, soloRun(playerID, "win", events.OutcomeCooperative, "victory"))
	handleEvent(t, c, soloRun(playerID, "forfeit", events.OutcomeForfeit, "defeat"))

	if got := progress(st, playerID, "games_played").Progress; got != 4 {
		t.Errorf("games_played = %d, want 4", got)
	}
	if got := progress(st, playerID, "games_won").Progress; got != 2 {
		t.Errorf("games_won = %d, want 2 (the table wins only)", got)
	}
	if got := progress(st, playerID, "win_streak").Progress; got != 2 {
		t.Errorf("win_streak = %d, want 2 (solo runs leave it alone)", got)
	}
}

// A surrender in a cooperative session is a forfeit outcome, but the session
// is against the game, so the win streak stays.
func TestHandle_CooperativeSurrenderKeepsWinStreak(t *testing.T) {
	st := newFakeStore()
	c := &Consumer{store: st, pub: taskBuilder{}, log: slog.Default()}
	playerID := uuid.New()

	handleEvent(t, c, tableWin(playerID))
	handleEvent(t, c, events.GameSessionFinished{
		GameID: "containmentprotocol", Mode: "casual", EndedBy: "forfeit", Cooperative: true,
		Team: &events.TeamResult{Outcome: "defeat", Score: 0, MaxScore: 25},
		Players: []events.SessionPlayer{
			{PlayerID: playerID.String(), Outcome: events.OutcomeForfeit},
			{PlayerID: uuid.NewString(), Outcome: events.OutcomeCooperative},
		},
		SurrenderedPlayerIDs: []string{playerID.String()},
	})

	if got := progress(st, playerID, "win_streak").Progress; got != 1 {
		t.Errorf("win_streak = %d, want 1", got)
	}

	// A table surrender still resets it.
	handleEvent(t, c, events.GameSessionFinished{
		GameID: "tictactoe", Mode: "casual", EndedBy: "forfeit",
		Players: []events.SessionPlayer{
			{PlayerID: playerID.String(), Outcome: events.OutcomeForfeit},
			{PlayerID: uuid.NewString(), Outcome: events.OutcomeWin},
		},
	})
	if got := progress(st, playerID, "win_streak").Progress; got != 0 {
		t.Errorf("win_streak after a table surrender = %d, want 0", got)
	}
}
