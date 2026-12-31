package service

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/events"
)

// A placement in the event decides the order: a player who surrendered
// (rank 3) loses more than one who lost while still playing (rank 2), though
// both outcomes count as a loss.
func TestProcessGameFinished_UsesEventRank(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	winner, loser, leaver := uuid.New(), uuid.New(), uuid.New()

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "rootaccess",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: winner.String(), Outcome: "win", Rank: 1},
			{PlayerID: loser.String(), Outcome: "loss", Rank: 2},
			{PlayerID: leaver.String(), Outcome: "forfeit", Rank: 3},
		},
		SurrenderedPlayerIDs: []string{leaver.String()},
	}
	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("ProcessGameFinished: %v", err)
	}

	mmr := map[uuid.UUID]float64{}
	for _, u := range st.upserts {
		mmr[u.PlayerID] = u.MMR
	}
	if !(mmr[winner] > mmr[loser] && mmr[loser] > mmr[leaver]) {
		t.Fatalf("MMR order winner %f > loser %f > leaver %f does not hold", mmr[winner], mmr[loser], mmr[leaver])
	}
}

// Events published before Rank existed still rate from the outcome.
func TestProcessGameFinished_RankFallsBackToOutcome(t *testing.T) {
	for _, tc := range []struct {
		sp   events.SessionPlayer
		want int
	}{
		{events.SessionPlayer{Outcome: "win"}, 1},
		{events.SessionPlayer{Outcome: "forfeit"}, 2},
		{events.SessionPlayer{Outcome: "forfeit", Rank: 4}, 4},
	} {
		if got := playerRank(tc.sp); got != tc.want {
			t.Errorf("playerRank(%+v) = %d, want %d", tc.sp, got, tc.want)
		}
	}
}
