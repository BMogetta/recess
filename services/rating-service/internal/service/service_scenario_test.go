package service

import (
	"context"
	"log/slog"
	"math"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/events"
)

// Scenario tests: events in, rating rows and history out.

func rankedEvent(gameID string, outcomes map[uuid.UUID]string, order []uuid.UUID) events.GameSessionFinished {
	players := make([]events.SessionPlayer, len(order))
	for i, id := range order {
		players[i] = events.SessionPlayer{PlayerID: id.String(), Seat: i, Outcome: outcomes[id]}
	}
	return events.GameSessionFinished{
		Meta:      events.Meta{EventID: uuid.NewString()},
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    gameID,
		Mode:      "ranked",
		Players:   players,
	}
}

// Every history row chains onto the previous one for that player, matches
// its own delta, and the stored rating equals the last mmr_after with one
// game counted per history row.
func TestScenario_HistoryChainsAcrossSessions(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	a, b, c := uuid.New(), uuid.New(), uuid.New()

	sessions := []events.GameSessionFinished{
		rankedEvent("tictactoe", map[uuid.UUID]string{a: "win", b: "loss"}, []uuid.UUID{a, b}),
		rankedEvent("tictactoe", map[uuid.UUID]string{b: "win", c: "loss"}, []uuid.UUID{b, c}),
		rankedEvent("tictactoe", map[uuid.UUID]string{a: "draw", c: "draw"}, []uuid.UUID{a, c}),
		rankedEvent("tictactoe", map[uuid.UUID]string{a: "forfeit", b: "win"}, []uuid.UUID{a, b}),
	}
	for _, evt := range sessions {
		if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
			t.Fatalf("ProcessGameFinished: %v", err)
		}
	}

	byPlayer := map[uuid.UUID][]store.HistoryEntry{}
	for _, h := range st.history {
		byPlayer[h.PlayerID] = append(byPlayer[h.PlayerID], h)
	}
	for _, id := range []uuid.UUID{a, b, c} {
		rows := byPlayer[id]
		prev := rating.DefaultMMR
		for i, h := range rows {
			if math.Abs(h.MMRBefore-prev) > 1e-9 {
				t.Errorf("%s row %d: mmr_before %.4f, want previous mmr_after %.4f", id, i, h.MMRBefore, prev)
			}
			if math.Abs(h.MMRAfter-h.MMRBefore-h.Delta) > 1e-9 {
				t.Errorf("%s row %d: after-before %.4f != delta %.4f", id, i, h.MMRAfter-h.MMRBefore, h.Delta)
			}
			prev = h.MMRAfter
		}
		r, _ := st.GetRating(context.Background(), id, "tictactoe")
		if math.Abs(r.MMR-prev) > 1e-9 {
			t.Errorf("%s: stored mmr %.4f, want last mmr_after %.4f", id, r.MMR, prev)
		}
		if r.GamesPlayed != len(rows) {
			t.Errorf("%s: games_played %d, want %d history rows", id, r.GamesPlayed, len(rows))
		}
	}
}

// A forfeit is rated exactly like a loss.
func TestScenario_ForfeitRatedAsLoss(t *testing.T) {
	run := func(loserOutcome string) [2]float64 {
		st := newMockStore()
		svc := New(st, rating.NewDefaultEngine(), slog.Default())
		w, l := uuid.New(), uuid.New()
		evt := rankedEvent("tictactoe", map[uuid.UUID]string{w: "win", l: loserOutcome}, []uuid.UUID{w, l})
		if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
			t.Fatalf("ProcessGameFinished: %v", err)
		}
		// History rows follow the event's player order: winner, loser.
		return [2]float64{st.history[0].Delta, st.history[1].Delta}
	}
	if loss, forfeit := run("loss"), run("forfeit"); loss != forfeit {
		t.Errorf("forfeit deltas %v differ from loss deltas %v", forfeit, loss)
	}
}

// A Root Access table with one winner: every player gets a history row,
// the winner gains, every loser loses the same amount, and the session is
// zero-sum because all four start with the same K.
func TestScenario_FourPlayerOneWinner(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	outcomes := map[uuid.UUID]string{ids[0]: "win", ids[1]: "loss", ids[2]: "loss", ids[3]: "loss"}

	if err := svc.ProcessGameFinished(context.Background(), rankedEvent("rootaccess", outcomes, ids)); err != nil {
		t.Fatalf("ProcessGameFinished: %v", err)
	}
	if len(st.history) != 4 {
		t.Fatalf("history rows: got %d, want 4", len(st.history))
	}
	sum := 0.0
	var loserDelta *float64
	for _, h := range st.history {
		sum += h.Delta
		if h.PlayerID == ids[0] {
			if h.Delta <= 0 {
				t.Errorf("winner delta %.4f, want > 0", h.Delta)
			}
			continue
		}
		if h.Delta >= 0 {
			t.Errorf("loser delta %.4f, want < 0", h.Delta)
		}
		if loserDelta != nil && math.Abs(*loserDelta-h.Delta) > 1e-9 {
			t.Errorf("losers differ: %.4f vs %.4f", *loserDelta, h.Delta)
		}
		d := h.Delta
		loserDelta = &d
	}
	if math.Abs(sum) > 1e-9 {
		t.Errorf("sum of deltas %.4f, want 0", sum)
	}
	for _, id := range ids[1:] {
		r, _ := st.GetRating(context.Background(), id, "rootaccess")
		if r.LossStreak != 1 || r.WinStreak != 0 {
			t.Errorf("loser %s: want loss streak 1, got win=%d loss=%d", id, r.WinStreak, r.LossStreak)
		}
	}
}

// Ratings are per game: a result in one game leaves the other untouched,
// and a game id the service has never seen starts from the default rating
// with no code change.
func TestScenario_RatingsArePerGame(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	a, b := uuid.New(), uuid.New()

	if err := svc.ProcessGameFinished(context.Background(),
		rankedEvent("tictactoe", map[uuid.UUID]string{a: "win", b: "loss"}, []uuid.UUID{a, b})); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessGameFinished(context.Background(),
		rankedEvent("brand-new-game", map[uuid.UUID]string{a: "loss", b: "win"}, []uuid.UUID{a, b})); err != nil {
		t.Fatal(err)
	}

	ttt, _ := st.GetRating(context.Background(), a, "tictactoe")
	fresh, _ := st.GetRating(context.Background(), a, "brand-new-game")
	if ttt.MMR <= rating.DefaultMMR || ttt.GamesPlayed != 1 {
		t.Errorf("tictactoe rating: mmr %.2f games %d, want a single win", ttt.MMR, ttt.GamesPlayed)
	}
	if fresh.MMR >= rating.DefaultMMR || fresh.GamesPlayed != 1 {
		t.Errorf("new game rating: mmr %.2f games %d, want a single loss from default", fresh.MMR, fresh.GamesPlayed)
	}
	for _, h := range st.history {
		if h.GameID == "brand-new-game" && h.MMRBefore != rating.DefaultMMR {
			t.Errorf("new game history started at %.2f, want default %.0f", h.MMRBefore, rating.DefaultMMR)
		}
	}
}
