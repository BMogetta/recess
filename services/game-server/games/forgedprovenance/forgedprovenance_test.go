package forgedprovenance

import (
	"slices"
	"strings"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

func TestInit_SetsUpEveryPlayer(t *testing.T) {
	for n := 3; n <= 6; n++ {
		st, err := game.Init(players(n))
		if err != nil {
			t.Fatal(err)
		}
		if st.CurrentPlayerID != "" {
			t.Fatalf("%d players: the opening has %q on the move", n, st.CurrentPlayerID)
		}
		w := wireOf(t, st)
		if w.Phase != phaseOpening || w.Round != 1 || w.Starter != sid(0) {
			t.Fatalf("%d players: phase %s round %d starter %s", n, w.Phase, w.Round, w.Starter)
		}
		for i, p := range w.Players {
			if count(w.Hands[p], R) != 3 || count(w.Hands[p], F) != 1 || w.TileCounts[p] != 4 || w.Seals[p] != 0 {
				t.Fatalf("seat %d starts with %v", i, w.Hands[p])
			}
			if w.Identities[p] != identities[i] {
				t.Fatalf("seat %d identity %s", i, w.Identities[p])
			}
		}
		if got := game.SimultaneousPlayers(st); len(got) != n || got[0] != pid(0) {
			t.Fatalf("opening players %v", got)
		}
	}
	for _, n := range []int{2, 7} {
		if _, err := game.Init(players(n)); err == nil {
			t.Fatalf("%d players accepted", n)
		}
	}
	if _, err := game.Init([]engine.Player{{ID: "a"}, {ID: "a"}, {ID: "b"}}); err == nil {
		t.Fatal("duplicate players accepted")
	}
}

func TestOpening_IsSimultaneous(t *testing.T) {
	st, _ := newSeededGame(players(3), 1)
	// Seat 2 may commit before seat 0: the order does not matter.
	if err := game.ValidateMove(st, move(pid(2), place(F))); err != nil {
		t.Fatal(err)
	}
	mustReject(t, st, pid(0), add(R))
	mustReject(t, st, pid(0), bid(1))
	mustReject(t, st, "stranger", place(R))
	// Apply one at a time: the state stays in the phase until the last.
	mid := mustApply(t, st, pid(0), place(R))
	if mid.CurrentPlayerID != "" || len(game.SimultaneousPlayers(mid)) != 2 {
		t.Fatalf("after one placement: current %q, phase %v", mid.CurrentPlayerID, game.SimultaneousPlayers(mid))
	}
	mustReject(t, mid, pid(0), place(R))
	st = openAll(t, st, R, F, R)
	w := wireOf(t, st)
	if w.Phase != phasePlacement || st.CurrentPlayerID != pid(0) || len(game.SimultaneousPlayers(st)) != 0 {
		t.Fatalf("after the opening: phase %s, current %s", w.Phase, st.CurrentPlayerID)
	}
	if !slices.Equal(w.Stacks[sid(1)], []string{F}) || w.StackCounts[sid(1)] != 1 || w.HandCounts[sid(1)] != 3 {
		t.Fatalf("seat 1: stack %v counts %d/%d", w.Stacks[sid(1)], w.StackCounts[sid(1)], w.HandCounts[sid(1)])
	}
}

func TestOpening_RefusesATileNotInHand(t *testing.T) {
	st := edit(t, mustNew(t, 3), "", func(w *wireState) { w.Hands[sid(0)] = tiles(R, R) })
	mustReject(t, st, pid(0), place(F))
	// The error does not say what the player holds.
	err := game.ValidateMove(st, move(pid(0), place(F)))
	if strings.Contains(err.Error(), "forgery") || strings.Contains(err.Error(), "relic") {
		t.Fatalf("error names a tile: %v", err)
	}
}

func mustNew(t *testing.T, n int) engine.GameState {
	t.Helper()
	st, err := newSeededGame(players(n), 7)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestPlacement_AddPassesClockwise(t *testing.T) {
	st := table(t, [][]string{{R, R, F}, {R, R, R}, {R, F}}, [][]string{{R}, {F}, {R}}, 0)
	mustReject(t, st, pid(1), add(R))
	mustReject(t, st, pid(0), pass())
	st = mustApply(t, st, pid(0), add(F))
	if st.CurrentPlayerID != pid(1) {
		t.Fatalf("after an add, %s is on the move", st.CurrentPlayerID)
	}
	mustReject(t, st, pid(1), add(F)) // not in hand
	st = mustApply(t, st, pid(1), add(R))
	st = mustApply(t, st, pid(2), add(F))
	if st.CurrentPlayerID != pid(0) || wireOf(t, st).StackCounts[sid(0)] != 2 {
		t.Fatalf("the turn did not come round: %s", st.CurrentPlayerID)
	}
}

func TestPlacement_EmptyHandMustBid(t *testing.T) {
	st := table(t, [][]string{{}, {R}, {R}}, [][]string{{R, R, R, F}, {F}, {R}}, 0)
	mustReject(t, st, pid(0), add(R))
	mustReject(t, st, pid(0), bid(0))
	mustReject(t, st, pid(0), bid(7))
	st = mustApply(t, st, pid(0), bid(2))
	w := wireOf(t, st)
	if w.Phase != phaseBidding || w.Bid != 2 || w.Bidder != sid(0) || st.CurrentPlayerID != pid(1) {
		t.Fatalf("after the first bid: %s bid %d by %s, %s on the move", w.Phase, w.Bid, w.Bidder, st.CurrentPlayerID)
	}
}

func TestBidding_RaisePassAndAppraiser(t *testing.T) {
	st := table(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R, R}, {R}, {F}}, 1)
	st = mustApply(t, st, pid(1), bid(1))
	mustReject(t, st, pid(2), bid(1))
	mustReject(t, st, pid(2), add(R))
	st = mustApply(t, st, pid(2), bid(2))
	st = mustApply(t, st, pid(3), pass())
	st = mustApply(t, st, pid(0), pass())
	if st.CurrentPlayerID != pid(1) {
		t.Fatalf("passed seats were not skipped: %s", st.CurrentPlayerID)
	}
	st = mustApply(t, st, pid(1), pass())
	// Everyone else passed: seat 2 appraises; its own crate reveals at once.
	w := wireOf(t, st)
	if w.Phase != phaseAppraisal || w.Appraiser != sid(2) || st.CurrentPlayerID != pid(2) {
		t.Fatalf("appraisal: phase %s appraiser %s", w.Phase, w.Appraiser)
	}
	if len(w.Reveals) != 1 || w.Reveals[0] != (wireReveal{Owner: sid(2), Tile: R}) || w.StackCounts[sid(2)] != 0 {
		t.Fatalf("own stack not revealed first: %+v", w.Reveals)
	}
	if !slices.Equal(wireOf(t, st).Bids, []wireBid{{sid(1), 1}, {sid(2), 2}, {sid(3), 0}, {sid(0), 0}, {sid(1), 0}}) {
		t.Fatalf("bids %+v", wireOf(t, st).Bids)
	}
}

func TestBidding_MaximumEndsAtOnce(t *testing.T) {
	st := table(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0)
	st = mustApply(t, st, pid(0), bid(1))
	mustReject(t, st, pid(1), bid(4))
	st = mustApply(t, st, pid(1), bid(3))
	w := wireOf(t, st)
	if w.Phase != phaseAppraisal || w.Appraiser != sid(1) {
		t.Fatalf("the maximum bid did not start the appraisal: %s", w.Phase)
	}
	// A first bid at the maximum skips the bidding too.
	st = table(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0)
	st = mustApply(t, st, pid(0), bid(3))
	if wireOf(t, st).Phase != phaseAppraisal {
		t.Fatal("a first bid at the maximum did not start the appraisal")
	}
}

// appraise builds a table where seat appraiser has won the bidding at bid.
func appraise(t *testing.T, hands, stacks [][]string, appraiser, amount int) engine.GameState {
	t.Helper()
	st := table(t, hands, stacks, appraiser)
	st = mustApply(t, st, pid(appraiser), bid(amount))
	for i := 1; wireOf(t, st).Phase == phaseBidding; i++ {
		st = mustApply(t, st, st.CurrentPlayerID, pass())
	}
	return st
}

func TestAppraisal_OwnStackFirstThenRivals(t *testing.T) {
	st := appraise(t, [][]string{{R, R}, {R, F}, {R}}, [][]string{{R, R}, {R, R}, {F, R}}, 0, 4)
	w := wireOf(t, st)
	if len(w.Reveals) != 2 || w.Phase != phaseAppraisal {
		t.Fatalf("own stack: %+v", w.Reveals)
	}
	mustReject(t, st, pid(0), reveal(0))
	mustReject(t, st, pid(1), reveal(2))
	mustReject(t, st, pid(0), pass())
	// Switch freely between stacks.
	st = mustApply(t, st, pid(0), reveal(2))
	st = mustApply(t, st, pid(0), reveal(1))
	w = wireOf(t, st)
	if w.Phase != phaseOpening || w.Seals[sid(0)] != 1 || w.Starter != sid(0) || w.Round != 2 {
		t.Fatalf("success: phase %s seals %d starter %s", w.Phase, w.Seals[sid(0)], w.Starter)
	}
	last := w.LastAppraisal
	if last == nil || !last.Success || last.Bid != 4 || len(last.Reveals) != 4 || last.Lost {
		t.Fatalf("last appraisal %+v", last)
	}
	// Every tile went back to its owner.
	for i, n := range []int{4, 4, 3} {
		if w.HandCounts[sid(i)] != n || w.StackCounts[sid(i)] != 0 || w.TileCounts[sid(i)] != n {
			t.Fatalf("seat %d: hand %d stack %d", i, w.HandCounts[sid(i)], w.StackCounts[sid(i)])
		}
	}
}

func TestAppraisal_StopsWhenTheBidIsReachedInTheOwnStack(t *testing.T) {
	st := appraise(t, [][]string{{R}, {R}, {R}}, [][]string{{F, R, R}, {R}, {R}}, 0, 2)
	w := wireOf(t, st)
	if w.Seals[sid(0)] != 1 || !w.LastAppraisal.Success || len(w.LastAppraisal.Reveals) != 2 {
		t.Fatalf("the forgery under the bid was revealed: %+v", w.LastAppraisal)
	}
}

func TestAppraisal_SecondSealWins(t *testing.T) {
	st := table(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0)
	st = edit(t, st, pid(0), func(w *wireState) { w.Seals[sid(0)] = 1 })
	st = mustApply(t, st, pid(0), bid(3))
	st = mustApply(t, st, pid(0), reveal(1))
	st = mustApply(t, st, pid(0), reveal(2))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultWin || res.WinnerID == nil || *res.WinnerID != pid(0) {
		t.Fatalf("over %v result %+v", over, res)
	}
	if w := wireOf(t, st); w.EndReason != endSeals || w.Seals[sid(0)] != 2 {
		t.Fatalf("end %s seals %d", w.EndReason, w.Seals[sid(0)])
	}
	mustReject(t, st, pid(1), add(R))
}

func TestFailure_OwnForgeryLetsTheAppraiserChoose(t *testing.T) {
	st := appraise(t, [][]string{{R}, {R}, {R}}, [][]string{{R, F}, {R}, {R}}, 0, 3)
	w := wireOf(t, st)
	if w.Phase != phaseDiscard || st.CurrentPlayerID != pid(0) || w.LastAppraisal.ForgeryOwner != sid(0) {
		t.Fatalf("own forgery: phase %s", w.Phase)
	}
	mustReject(t, st, pid(1), discard(R))
	// The appraiser keeps the forgery and loses a relic.
	st = mustApply(t, st, pid(0), discard(R))
	w = wireOf(t, st)
	if !slices.Equal(w.Hands[sid(0)], []string{R, F}) || w.TileCounts[sid(0)] != 2 || w.Starter != sid(0) {
		t.Fatalf("after the discard: hand %v starter %s", w.Hands[sid(0)], w.Starter)
	}
	if !w.LastAppraisal.Lost || w.LastAppraisal.LostTile != R {
		t.Fatalf("last appraisal %+v", w.LastAppraisal)
	}
	// Only the appraiser sees which tile it was.
	for _, viewer := range []engine.PlayerID{pid(1), ""} {
		v := wireOf(t, game.FilterState(st, viewer))
		if v.LastAppraisal.LostTile != "" || !v.LastAppraisal.Lost {
			t.Fatalf("%q sees the lost tile: %+v", viewer, v.LastAppraisal)
		}
	}
	if v := wireOf(t, game.FilterState(st, pid(0))); v.LastAppraisal.LostTile != R {
		t.Fatal("the appraiser does not see the tile they lost")
	}
}

func TestFailure_OwnForgeryWithOneKindNeedsNoChoice(t *testing.T) {
	// The forgery is the appraiser's only tile: there is nothing to choose,
	// so it is lost at once (and with it the game).
	st := appraise(t, [][]string{{}, {R}, {R}}, [][]string{{F}, {R}, {R}}, 0, 2)
	w := wireOf(t, st)
	if w.Phase != phaseChooseStarter || w.TileCounts[sid(0)] != 0 || !w.LastAppraisal.Eliminated || w.LastAppraisal.LostTile != F {
		t.Fatalf("phase %s, tiles %d, last %+v", w.Phase, w.TileCounts[sid(0)], w.LastAppraisal)
	}
}

func TestFailure_RivalForgeryLosesARandomTile(t *testing.T) {
	hands := [][]string{{R, R, F}, {R}, {R}}
	stacks := [][]string{{R}, {F}, {R}}
	lost := map[string]int{}
	for seed := int64(0); seed < 40; seed++ {
		st := table(t, hands, stacks, 0)
		st = edit(t, st, pid(0), func(w *wireState) { w.DealSecret = dealrand.SecretFromSeed(seed) })
		st = mustApply(t, st, pid(0), bid(2))
		st = mustApply(t, st, pid(1), pass())
		st = mustApply(t, st, pid(2), pass())
		st = mustApply(t, st, pid(0), reveal(1))
		w := wireOf(t, st)
		if w.Phase != phaseOpening || w.TileCounts[sid(0)] != 3 || w.Starter != sid(0) || !w.LastAppraisal.Lost {
			t.Fatalf("seed %d: phase %s tiles %d starter %s", seed, w.Phase, w.TileCounts[sid(0)], w.Starter)
		}
		lost[w.LastAppraisal.LostTile]++
		// The same seed picks the same tile: a replay reproduces it.
		again := table(t, hands, stacks, 0)
		again = edit(t, again, pid(0), func(w *wireState) { w.DealSecret = dealrand.SecretFromSeed(seed) })
		again = mustApply(t, again, pid(0), bid(2))
		again = mustApply(t, again, pid(1), pass())
		again = mustApply(t, again, pid(2), pass())
		again = mustApply(t, again, pid(0), reveal(1))
		if wireOf(t, again).LastAppraisal.LostTile != w.LastAppraisal.LostTile {
			t.Fatal("the random loss is not reproducible")
		}
	}
	if lost[R] == 0 || lost[F] == 0 {
		t.Fatalf("random losses never hit one kind: %v", lost)
	}
}

func TestElimination_ByRivalForgeryHandsTheStartToItsOwner(t *testing.T) {
	st := appraise(t, [][]string{{}, {R}, {R, R}}, [][]string{{R}, {R}, {R, F}}, 0, 2)
	st = mustApply(t, st, pid(0), reveal(2))
	w := wireOf(t, st)
	if !slices.Equal(w.Eliminated, []string{sid(0)}) || w.Starter != sid(2) || w.Phase != phaseOpening {
		t.Fatalf("eliminated %v starter %s phase %s", w.Eliminated, w.Starter, w.Phase)
	}
	// The eliminated player takes no part in the opening.
	if got := game.SimultaneousPlayers(st); !slices.Equal(got, []engine.PlayerID{pid(1), pid(2)}) {
		t.Fatalf("opening players %v", got)
	}
	mustReject(t, st, pid(0), place(R))
	st = openAll(t, st, R, R)
	if st.CurrentPlayerID != pid(2) {
		t.Fatalf("starter %s", st.CurrentPlayerID)
	}
	st = mustApply(t, st, pid(2), add(R))
	if st.CurrentPlayerID != pid(1) {
		t.Fatalf("the eliminated seat was not skipped: %s", st.CurrentPlayerID)
	}
}

func TestElimination_ByOwnForgeryLetsTheAppraiserChooseTheStarter(t *testing.T) {
	st := appraise(t, [][]string{{}, {R}, {R}, {R}}, [][]string{{F}, {R}, {R}, {R}}, 0, 2)
	w := wireOf(t, st)
	if w.Phase != phaseChooseStarter || st.CurrentPlayerID != pid(0) || !w.eliminated(sid(0)) {
		t.Fatalf("phase %s current %s", w.Phase, st.CurrentPlayerID)
	}
	mustReject(t, st, pid(0), chooseStarter(0))
	mustReject(t, st, pid(1), chooseStarter(2))
	st = mustApply(t, st, pid(0), chooseStarter(2))
	w = wireOf(t, st)
	if w.Phase != phaseOpening || w.Starter != sid(2) {
		t.Fatalf("phase %s starter %s", w.Phase, w.Starter)
	}
}

func TestEnd_LastPlayerStandingWins(t *testing.T) {
	st := table(t, [][]string{{}, {R}, {R}}, [][]string{{R}, {R}, {F}}, 0)
	st = edit(t, st, pid(0), func(w *wireState) { w.Eliminated = []string{sid(1)} })
	st = mustApply(t, st, pid(0), bid(2))
	if st.CurrentPlayerID != pid(2) {
		t.Fatalf("eliminated seat not skipped in the bidding: %s", st.CurrentPlayerID)
	}
	st = mustApply(t, st, pid(2), pass())
	st = mustApply(t, st, pid(0), reveal(2))
	over, res := game.IsOver(st)
	if !over || res.WinnerID == nil || *res.WinnerID != pid(2) || wireOf(t, st).EndReason != endLastPlayer {
		t.Fatalf("over %v result %+v", over, res)
	}
}

func TestTimeouts_PlayALegalDefaultInEveryPhase(t *testing.T) {
	timer := func(st engine.GameState, p engine.PlayerID) engine.GameState {
		t.Helper()
		m := engine.Move{PlayerID: p, Payload: timeout(), FromTurnTimer: true}
		if err := game.ValidateMove(st, m); err != nil {
			t.Fatalf("timeout for %s: %v", p, err)
		}
		if err := game.ValidateMove(st, move(p, timeout())); err == nil {
			t.Fatal("a client timeout was accepted")
		}
		next, err := game.ApplyMove(st, m)
		if err != nil {
			t.Fatal(err)
		}
		return roundtrip(t, next)
	}
	st := mustNew(t, 3)
	if p := game.SimultaneousTimeoutMove(st, pid(1), "lose_turn"); p["action"] != ActionTimeout {
		t.Fatalf("simultaneous timeout %v", p)
	}
	for i := 0; i < 3; i++ {
		st = timer(st, pid(i))
	}
	if wireOf(t, st).Phase != phasePlacement {
		t.Fatal("the opening did not end")
	}
	st = timer(st, st.CurrentPlayerID) // the lowest bid
	if w := wireOf(t, st); w.Phase != phaseBidding || w.Bid != 1 {
		t.Fatalf("placement timeout: %s %d", w.Phase, w.Bid)
	}
	st = timer(st, st.CurrentPlayerID) // pass
	st = timer(st, st.CurrentPlayerID) // pass: appraisal
	if w := wireOf(t, st); w.Phase != phaseAppraisal && w.Phase != phaseOpening && w.Phase != phaseDiscard {
		t.Fatalf("bidding timeout: %s", w.Phase)
	}
	if p := game.TimeoutMove("lose_game"); p["action"] != ActionTimeout {
		t.Fatalf("turn timeout %v", p)
	}
	// Appraisal, discard and choose-starter defaults.
	ap := appraise(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0, 3)
	ap = timer(ap, pid(0))
	if len(wireOf(t, ap).Reveals) != 2 {
		t.Fatal("the appraisal timeout did not reveal")
	}
	dc := appraise(t, [][]string{{R}, {R}, {R}}, [][]string{{R, F}, {R}, {R}}, 0, 3)
	dc = timer(dc, pid(0))
	if w := wireOf(t, dc); w.Phase != phaseOpening || w.TileCounts[sid(0)] != 2 {
		t.Fatalf("discard timeout: %s %d", w.Phase, w.TileCounts[sid(0)])
	}
	cs := appraise(t, [][]string{{}, {R}, {R}, {R}}, [][]string{{F}, {R}, {R}, {R}}, 0, 2)
	cs = timer(cs, pid(0))
	if w := wireOf(t, cs); w.Phase != phaseOpening || w.Starter != sid(1) {
		t.Fatalf("starter timeout: %s %s", w.Phase, w.Starter)
	}
}

func TestFilterState_HidesRivalTilesAndKeepsCounts(t *testing.T) {
	st := appraise(t, [][]string{{R, F}, {R, R}, {F}}, [][]string{{R}, {R, F}, {R, R, R}}, 0, 3)
	st = mustApply(t, st, pid(0), reveal(2))
	for _, viewer := range []engine.PlayerID{pid(0), pid(1), pid(2), ""} {
		v := wireOf(t, roundtrip(t, game.FilterState(st, viewer)))
		for i := 0; i < 3; i++ {
			own := viewer == pid(i)
			if (len(v.Hands[sid(i)]) > 0) != (own && v.HandCounts[sid(i)] > 0) {
				t.Fatalf("viewer %q sees hand of seat %d: %v", viewer, i, v.Hands[sid(i)])
			}
			if (len(v.Stacks[sid(i)]) > 0) != (own && v.StackCounts[sid(i)] > 0) {
				t.Fatalf("viewer %q sees stack of seat %d: %v", viewer, i, v.Stacks[sid(i)])
			}
		}
		if v.TileCounts[sid(1)] != 4 || v.StackCounts[sid(1)] != 2 || v.StackCounts[sid(2)] != 2 {
			t.Fatalf("viewer %q: counts %v %v", viewer, v.TileCounts, v.StackCounts)
		}
		// Revealed tiles are public.
		if len(v.Reveals) != 2 || v.Reveals[1] != (wireReveal{Owner: sid(2), Tile: R}) {
			t.Fatalf("viewer %q reveals %+v", viewer, v.Reveals)
		}
		if _, ok := game.FilterState(st, viewer).Data[dealrand.StateKey]; ok {
			t.Fatalf("viewer %q sees the deal secret", viewer)
		}
	}
}

func TestFilterMovePayload_HidesTheTile(t *testing.T) {
	for _, p := range []map[string]any{place(F), add(R), discard(F)} {
		if got := game.FilterMovePayload(p, pid(0), pid(1)); got["tile"] != nil || got["action"] != p["action"] {
			t.Fatalf("rival sees %v", got)
		}
		if got := game.FilterMovePayload(p, pid(0), ""); got["tile"] != nil {
			t.Fatalf("spectator sees %v", got)
		}
		if got := game.FilterMovePayload(p, pid(0), pid(0)); got["tile"] != p["tile"] {
			t.Fatalf("mover sees %v", got)
		}
		if p["tile"] == nil {
			t.Fatal("FilterMovePayload mutated its input")
		}
	}
	if got := game.FilterMovePayload(bid(3), pid(0), pid(1)); got["amount"] != 3 {
		t.Fatalf("bids are public: %v", got)
	}
}

func TestRedactFinishedState_HidesEveryLossAndTheSeed(t *testing.T) {
	// Seat 0 keeps the forgery and loses a relic: seat 0 now owns three
	// tiles, seats 1 and 2 still own four.
	st := appraise(t, [][]string{{R, R}, {R, R, F}, {R, R, F}}, [][]string{{R, F}, {R}, {R}}, 0, 3)
	st = mustApply(t, st, pid(0), discard(R))
	// The redaction also runs on a reader's filtered view.
	for name, in := range map[string]engine.GameState{"stored": st, "own view": game.FilterState(st, pid(0))} {
		out := game.RedactFinishedState(roundtrip(t, in))
		if _, ok := out.Data[dealrand.StateKey]; ok {
			t.Fatalf("%s: the deal secret is served", name)
		}
		v := wireOf(t, roundtrip(t, out))
		if v.LastAppraisal.LostTile != "" || !v.LastAppraisal.Lost {
			t.Fatalf("%s: last appraisal %+v", name, v.LastAppraisal)
		}
		if len(v.Hands[sid(0)]) != 0 || len(v.Stacks[sid(0)]) != 0 || v.TileCounts[sid(0)] != 3 || v.HandCounts[sid(0)] != 3 {
			t.Fatalf("%s: the loser's tiles show what they lost: hand %v, counts %d/%d", name, v.Hands[sid(0)], v.TileCounts[sid(0)], v.HandCounts[sid(0)])
		}
	}
	// A player who lost nothing keeps the replay's full view.
	if v := wireOf(t, game.RedactFinishedState(st)); len(v.Hands[sid(1)]) != 4 {
		t.Fatalf("seat 1 hand %v", v.Hands[sid(1)])
	}
	if wireOf(t, st).LastAppraisal.LostTile != R {
		t.Fatal("RedactFinishedState mutated its input")
	}
	if out := game.RedactFinishedState(engine.GameState{Data: map[string]any{}}); len(out.Data) != 0 {
		t.Fatalf("an undecodable state must come out empty, got %v", out.Data)
	}
}

func TestRedactFinishedMovePayload_DropsEveryTile(t *testing.T) {
	for _, p := range []map[string]any{place(F), add(R), discard(F)} {
		if got := game.RedactFinishedMovePayload(p); got["tile"] != nil || got["action"] != p["action"] {
			t.Fatalf("finished replay shows %v", got)
		}
		if p["tile"] == nil {
			t.Fatal("RedactFinishedMovePayload mutated its input")
		}
	}
	if got := game.RedactFinishedMovePayload(reveal(1)); got["owner"] != sid(1) {
		t.Fatalf("reveals are public: %v", got)
	}
}

func TestWithdraw(t *testing.T) {
	t.Run("opening", func(t *testing.T) {
		st, err := game.Withdraw(mustNew(t, 3), pid(0))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if got := game.SimultaneousPlayers(st); !slices.Equal(got, []engine.PlayerID{pid(1), pid(2)}) || w.Starter != sid(1) {
			t.Fatalf("opening players %v starter %s", got, w.Starter)
		}
	})
	t.Run("placement on the leaver's turn", func(t *testing.T) {
		st := table(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R}, {R}, {R}}, 1)
		st, err := game.Withdraw(st, pid(1))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(2) || w.tableTotal() != 3 {
			t.Fatalf("current %s", st.CurrentPlayerID)
		}
	})
	t.Run("the high bidder leaves", func(t *testing.T) {
		st := table(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R}, {R}, {R}}, 0)
		st = mustApply(t, st, pid(0), bid(2))
		st, err := game.Withdraw(st, pid(0))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if w.Phase != phaseOpening || w.Starter != sid(1) || w.HandCounts[sid(1)] != 2 {
			t.Fatalf("round not called off: %s starter %s", w.Phase, w.Starter)
		}
	})
	t.Run("all but one passed", func(t *testing.T) {
		st := table(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R}, {R}, {R}}, 0)
		st = mustApply(t, st, pid(0), bid(1))
		st = mustApply(t, st, pid(1), pass())
		st = mustApply(t, st, pid(2), pass())
		st, err := game.Withdraw(st, pid(3))
		if err != nil {
			t.Fatal(err)
		}
		if w := wireOf(t, st); w.Seals[sid(0)] != 1 {
			t.Fatalf("the appraisal did not run: %s", w.Phase)
		}
	})
	t.Run("the dealer on the move in the bidding leaves", func(t *testing.T) {
		st := table(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R}, {R}, {R}}, 0)
		st = mustApply(t, st, pid(0), bid(1))
		st = mustApply(t, st, pid(1), bid(2))
		st, err := game.Withdraw(st, pid(2))
		if err != nil {
			t.Fatal(err)
		}
		if st.CurrentPlayerID != pid(3) {
			t.Fatalf("the turn went to %s, want p3", st.CurrentPlayerID)
		}
	})
	t.Run("the bid becomes the maximum", func(t *testing.T) {
		st := table(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R}, {R}, {R}}, 0)
		st = mustApply(t, st, pid(0), bid(3))
		st, err := game.Withdraw(st, pid(2))
		if err != nil {
			t.Fatal(err)
		}
		if w := wireOf(t, st); w.Phase == phaseBidding {
			t.Fatal("the bidding went on at the maximum")
		}
	})
	t.Run("an eliminated dealer leaves during an appraisal", func(t *testing.T) {
		st := appraise(t, [][]string{{R}, {R}, {R}, {}}, [][]string{{R}, {R}, {R}, {}}, 0, 3)
		st = edit(t, st, pid(0), func(w *wireState) { w.Eliminated = []string{sid(3)} })
		before := wireOf(t, st)
		st, err := game.Withdraw(st, pid(3))
		if err != nil {
			t.Fatal(err)
		}
		if w := wireOf(t, st); w.Phase != phaseAppraisal || len(w.Reveals) != len(before.Reveals) {
			t.Fatalf("the appraisal was called off: %s", w.Phase)
		}
	})
	t.Run("appraisal", func(t *testing.T) {
		st := appraise(t, [][]string{{R}, {R}, {R}, {R}}, [][]string{{R}, {R}, {R}, {R}}, 0, 3)
		st, err := game.Withdraw(st, pid(2))
		if err != nil {
			t.Fatal(err)
		}
		if w := wireOf(t, st); w.Phase != phaseOpening || w.Starter != sid(0) || w.Seals[sid(0)] != 0 {
			t.Fatalf("appraisal not called off: %s", w.Phase)
		}
	})
	t.Run("last player wins", func(t *testing.T) {
		st := mustNew(t, 3)
		st, _ = game.Withdraw(st, pid(0))
		st, err := game.Withdraw(st, pid(2))
		if err != nil {
			t.Fatal(err)
		}
		over, res := game.IsOver(st)
		if !over || *res.WinnerID != pid(1) {
			t.Fatalf("over %v result %+v", over, res)
		}
		if _, err := game.Withdraw(st, pid(1)); err == nil {
			t.Fatal("withdrew from a finished game")
		}
	})
	t.Run("the chooser leaves", func(t *testing.T) {
		st := appraise(t, [][]string{{}, {R}, {R}, {R}}, [][]string{{F}, {R}, {R}, {R}}, 0, 2)
		st, err := game.Withdraw(st, pid(0))
		if err != nil {
			t.Fatal(err)
		}
		if w := wireOf(t, st); w.Phase != phaseOpening || w.Starter != sid(1) {
			t.Fatalf("phase %s starter %s", w.Phase, w.Starter)
		}
	})
	if _, err := game.Withdraw(mustNew(t, 3), "stranger"); err == nil {
		t.Fatal("a stranger withdrew")
	}
}

// The timer's opening pick and its discard pick of one round draw from
// separate streams, so a timed-out discard does not repeat the tile the
// timer opened with.
func TestTimeout_OpeningAndDiscardPicksAreIndependent(t *testing.T) {
	same := 0
	const secrets = 200
	for s := range int64(secrets) {
		w := wireState{Players: []string{"a", "b", "c"}, Round: 1, DealSecret: dealrand.SecretFromSeed(s),
			Hands: map[string][]string{"a": {R, R, R, F}}}
		w.Phase = phaseOpening
		opened := w.timeoutAction("a").tile
		w.Phase = phaseDiscard
		if w.timeoutAction("a").tile == opened {
			same++
		}
	}
	// Independent picks from three relics and a forgery agree 5/8 of the time.
	if same == secrets || same < secrets/2 {
		t.Fatalf("the discard repeated the opening pick in %d of %d games", same, secrets)
	}
}
