package centralyard

import (
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
)

// loopTable is a round where both players can swap two cards with the
// Market forever: each holds a pair of one type the Market's slots 0 and 1
// never hold at the same time, plus one Cigarettes card to sell.
func loopTable() table {
	tb := baseTable()
	tb.Market = marketOf(GoodTea, GoodTea, GoodCigs, GoodCigs, GoodPhone)
	tb.Deck = repeat(GoodPills, 10)
	tb.Hands[0] = hand(GoodClothes, GoodClothes)
	tb.Hands[1] = hand(GoodShiv, GoodShiv)
	tb.Hands[0][GoodCigs] = 1
	tb.Hands[1][GoodCigs] = 1
	return tb
}

// swapPair has the player to move give their pair for Market slots 0 and 1.
func swapPair(t *testing.T, st engine.GameState) engine.GameState {
	t.Helper()
	tb := tableOf(t, st)
	p := seatOf(wireOf(t, st).Players, string(st.CurrentPlayerID))
	for g := Card(0); g < numGoods; g++ {
		if g != GoodCigs && tb.Hands[p][g] == 2 {
			return mustApply(t, st, string(st.CurrentPlayerID), exchange([]int{0, 1}, g, g))
		}
	}
	t.Fatalf("seat %d holds no pair: %v", p, tb.Hands[p])
	return st
}

func TestNoProgress_ExchangeLoopEndsTheRoundAtTheLimit(t *testing.T) {
	st := stateWith(t, loopTable(), scenario{})
	for turn := 1; turn < noProgressLimit; turn++ {
		st = swapPair(t, st)
		w := wireOf(t, st)
		if w.LastRound != nil {
			t.Fatalf("round ended after %d idle turns, limit %d", turn, noProgressLimit)
		}
		if w.NoProgress != turn {
			t.Fatalf("after %d exchanges no_progress_turns = %d", turn, w.NoProgress)
		}
	}
	before := tableOf(t, st)
	st = swapPair(t, st)
	w := wireOf(t, st)
	if w.LastRound == nil || w.LastRound.Reason != reasonNoProgress {
		t.Fatalf("round did not end on turn %d: %+v", noProgressLimit, w.LastRound)
	}
	if w.Round != 2 || w.NoProgress != 0 {
		t.Fatalf("next round not dealt with a fresh count: round %d, no_progress_turns %d", w.Round, w.NoProgress)
	}
	// The round is scored normally: Yard Control and tokens as they stood.
	s, _ := before.scores()
	for p, id := range w.Players {
		if got := w.LastRound.Scores[id]; got.Total != s[p].Total {
			t.Errorf("%s scored %d, want %d", id, got.Total, s[p].Total)
		}
	}
}

func TestNoProgress_DrawOrSaleResetsTheCount(t *testing.T) {
	idle := func(st engine.GameState) int { return wireOf(t, st).NoProgress }
	cases := []struct {
		name string
		move map[string]any
	}{
		{"take a good (refill draws)", takeGood(4)},
		{"take the guards (refill draws)", takeGuards()},
		{"sell", sell(GoodCigs, 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := loopTable()
			tb.Market[4] = Guard
			if tc.name == "take a good (refill draws)" {
				tb.Market[4] = GoodPhone
			}
			st := stateWith(t, tb, scenario{})
			for i := 0; i < 10; i++ {
				st = swapPair(t, st)
			}
			if idle(st) != 10 {
				t.Fatalf("no_progress_turns = %d after 10 exchanges", idle(st))
			}
			st = mustApply(t, st, string(st.CurrentPlayerID), tc.move)
			if w := wireOf(t, st); w.LastRound != nil || idle(st) != 0 {
				t.Fatalf("want the count reset in the same round, got %d (last_round %+v)", idle(st), w.LastRound)
			}
		})
	}
}

func TestNoProgress_LostTurnsCount(t *testing.T) {
	st := stateWith(t, loopTable(), scenario{})
	for i := 0; i < noProgressLimit-1; i++ {
		if i%2 == 0 {
			st = swapPair(t, st)
		} else {
			st = mustApply(t, st, string(st.CurrentPlayerID), game.TimeoutMove(penaltyLoseTurn))
		}
	}
	if w := wireOf(t, st); w.LastRound != nil || w.NoProgress != noProgressLimit-1 {
		t.Fatalf("want %d idle turns in round 1, got %d (last_round %+v)", noProgressLimit-1, w.NoProgress, w.LastRound)
	}
	st = mustApply(t, st, string(st.CurrentPlayerID), game.TimeoutMove(penaltyLoseTurn))
	if w := wireOf(t, st); w.LastRound == nil || w.LastRound.Reason != reasonNoProgress {
		t.Fatalf("the 20th idle turn, a lost turn, did not end the round: %+v", w.LastRound)
	}
}

func TestNoProgress_EndsAQuickMatch(t *testing.T) {
	st := stateWith(t, loopTable(), scenario{mode: ModeQuick})
	for i := 0; i < noProgressLimit; i++ {
		st = swapPair(t, st)
	}
	w := wireOf(t, st)
	if w.Phase != phaseGameOver || w.LastRound == nil || w.LastRound.Reason != reasonNoProgress {
		t.Fatalf("quick match did not end on the no-progress rule: phase %s, last_round %+v", w.Phase, w.LastRound)
	}
	// The final state keeps the count at the limit and must still load.
	if _, err := tableFromWire(&w); err != nil {
		t.Fatalf("final state does not load: %v", err)
	}
}

func TestNoProgress_RejectsAnOutOfRangeCount(t *testing.T) {
	st := stateWith(t, loopTable(), scenario{})
	st.Data["no_progress_turns"] = float64(noProgressLimit + 1)
	if err := game.ValidateMove(st, mv(alice, takeGood(4))); err == nil {
		t.Fatal("a state already past the limit was accepted")
	}
}

// The bot's simulation must end the round where the engine does, reading
// the count from the state it is handed.
func TestAdapter_SimulationAppliesTheNoProgressRule(t *testing.T) {
	tb := loopTable()
	tb.Idle = noProgressLimit - 2
	st := stateWith(t, tb, scenario{})
	a := newSeededAdapter(zeroProfile, 1)
	s := toBotState(st)
	for i := 0; i < 2; i++ {
		if a.IsTerminal(s) {
			t.Fatalf("simulation ended after %d of the 2 remaining idle turns", i)
		}
		ss, _ := sim(s)
		p := ss.current
		pair := cardNone
		for g := Card(0); g < numGoods; g++ {
			if g != GoodCigs && ss.t.Hands[p][g] == 2 {
				pair = g
			}
		}
		s = a.ApplyMove(s, exchangeMove([]int{0, 1}, []Card{pair, pair}))
	}
	if !a.IsTerminal(s) {
		t.Fatal("simulation did not end the round at the no-progress limit")
	}
	// And a fresh determinization keeps the count.
	if d := a.Determinize(toBotState(game.FilterState(st, alice)), alice).(*simState); d.t.Idle != noProgressLimit-2 {
		t.Fatalf("determinized world lost the count: %d", d.t.Idle)
	}
}
