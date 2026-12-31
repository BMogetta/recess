package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
)

// ListMMRHistory returns one player's rows in one game, oldest first.
func TestListMMRHistory(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	write := func(player uuid.UUID, gameID string, before, after float64) uuid.UUID {
		t.Helper()
		sessionID, resultID := env.seedGameResult(t, alice, gameID)
		if err := env.store.UpsertRatings(ctx, nil, []store.HistoryEntry{{
			PlayerID: player, GameID: gameID, SessionID: sessionID, ResultID: resultID,
			MMRBefore: before, MMRAfter: after, Delta: after - before,
		}}); err != nil {
			t.Fatalf("UpsertRatings: %v", err)
		}
		return sessionID
	}
	first := write(alice, "tictactoe", 1500, 1520)
	second := write(alice, "tictactoe", 1520, 1505)
	write(alice, "rootaccess", 1500, 1530)
	write(bob, "tictactoe", 1500, 1480)

	got, err := env.store.ListMMRHistory(ctx, alice, "tictactoe")
	if err != nil {
		t.Fatalf("ListMMRHistory: %v", err)
	}
	if len(got) != 2 || got[0].MMRAfter != 1520 || got[1].MMRAfter != 1505 {
		t.Fatalf("history = %+v, want alice's two tictactoe rows oldest first", got)
	}
	if got[0].SessionID != first || got[1].SessionID != second {
		t.Fatalf("history = %+v, want each row tied to the session that produced it", got)
	}

	none, err := env.store.ListMMRHistory(ctx, bob, "rootaccess")
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("no rows: got %#v, %v", none, err)
	}
}
