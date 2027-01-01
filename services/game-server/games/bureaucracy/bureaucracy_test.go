package bureaucracy

import (
	"reflect"
	"slices"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

func TestSetup_DealsEveryCardAsEvenlyAsPossible(t *testing.T) {
	want := map[int][]int{
		2: {27, 27},
		3: {22, 21, 21},
		4: {16, 16, 16, 16},
		5: {13, 13, 13, 13, 12},
		6: {11, 11, 11, 11, 10, 10},
	}
	for n := 2; n <= 6; n++ {
		st, err := newSeededGame(players(n), 7)
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(0) || w.Phase != phaseOffer {
			t.Errorf("%d players: current %s phase %s, want p0 to offer", n, st.CurrentPlayerID, w.Phase)
		}
		seen := map[int]bool{}
		for i := 0; i < n; i++ {
			id := string(pid(i))
			if len(w.Hands[id]) != want[n][i] || w.HandCounts[id] != want[n][i] {
				t.Errorf("%d players: seat %d holds %d (count %d), want %d", n, i, len(w.Hands[id]), w.HandCounts[id], want[n][i])
			}
			for _, c := range w.Hands[id] {
				seen[c.ID] = true
				if c.Type != typeName(c.ID) {
					t.Errorf("card %d has type %s", c.ID, c.Type)
				}
			}
		}
		removed := 0
		if n == 2 {
			removed = twoPlayerRemoved
		}
		if len(w.Removed) != removed || w.RemovedCount != removed {
			t.Errorf("%d players: %d removed (count %d), want %d", n, len(w.Removed), w.RemovedCount, removed)
		}
		for _, c := range w.Removed {
			seen[c.ID] = true
		}
		if len(seen) != deckSize {
			t.Errorf("%d players: %d distinct cards in play, want %d", n, len(seen), deckSize)
		}
	}
}

func TestSetup_SeededAndBounded(t *testing.T) {
	a, _ := newSeededGame(players(4), 3)
	b, _ := newSeededGame(players(4), 3)
	c, _ := newSeededGame(players(4), 4)
	if !reflect.DeepEqual(a.Data, b.Data) {
		t.Error("the same seed dealt two different games")
	}
	if reflect.DeepEqual(a.Data["hands"], c.Data["hands"]) {
		t.Error("two seeds dealt the same hands")
	}
	for _, n := range []int{1, 7} {
		if _, err := newSeededGame(players(n), 1); err == nil {
			t.Errorf("%d players accepted", n)
		}
	}
	dup := []engine.Player{{ID: "x"}, {ID: "x"}}
	if _, err := newSeededGame(dup, 1); err == nil {
		t.Error("duplicate players accepted")
	}
	if game.MinPlayers() != 2 || game.MaxPlayers() != 6 || game.ID() != "bureaucracy" {
		t.Error("wrong registration bounds")
	}
}

func TestOffer_Validation(t *testing.T) {
	st := table([][]int{{cid(tax, 0)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
	mustReject(t, st, pid(1), offer(cid(zoning, 0), pid(0), zoning)) // not p1's turn
	mustReject(t, st, pid(0), offer(cid(zoning, 0), pid(1), zoning)) // not in hand
	mustReject(t, st, pid(0), offer(cid(tax, 0), pid(0), tax))       // to self
	mustReject(t, st, pid(0), offer(cid(tax, 0), "stranger", tax))   // not seated
	mustReject(t, st, pid(0), map[string]any{"action": ActionOffer, "card_id": cid(tax, 0), "to": "p1", "declared": "parking"})
	mustReject(t, st, pid(0), judge(verdictTrue))                      // no card in play
	mustReject(t, st, pid(0), map[string]any{"action": ActionTimeout}) // only the timer
	mustReject(t, st, "stranger", offer(cid(tax, 0), pid(1), tax))
}

func TestOffer_StartsTheChain(t *testing.T) {
	st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(2), subpoena))
	w := wireOf(t, st)
	if st.CurrentPlayerID != pid(2) || w.Phase != phaseRespond {
		t.Fatalf("current %s phase %s, want p2 to respond", st.CurrentPlayerID, w.Phase)
	}
	r := w.Round
	if r.Starter != "p0" || r.Sender != "p0" || r.Receiver != "p2" || r.Declared != "subpoena" || r.Card.ID != cid(tax, 0) {
		t.Errorf("round = %+v", r)
	}
	if !slices.Equal(r.Involved, []string{"p0", "p2"}) || !slices.Equal(r.SeenBy, []string{"p0"}) || len(r.Chain) != 1 {
		t.Errorf("round tracking = %+v", r)
	}
	if w.HandCounts["p0"] != 1 {
		t.Errorf("p0 hand count %d, want 1", w.HandCounts["p0"])
	}
}

func TestJudge_GivesTheCardToTheRightPlayer(t *testing.T) {
	for _, c := range []struct {
		name     string
		declared int
		verdict  string
		taker    engine.PlayerID
		correct  bool
	}{
		{"true declaration called true", tax, verdictTrue, pid(0), true},
		{"true declaration called false", tax, verdictFalse, pid(1), false},
		{"bluff called false", health, verdictFalse, pid(0), true},
		{"bluff called true", health, verdictTrue, pid(1), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
			st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), c.declared))
			st = mustApply(t, st, pid(1), judge(c.verdict))
			w := wireOf(t, st)
			if st.CurrentPlayerID != c.taker || w.Phase != phaseOffer {
				t.Fatalf("current %s phase %s, want %s to start the next round", st.CurrentPlayerID, w.Phase, c.taker)
			}
			if got := w.Trays[string(c.taker)]; len(got) != 1 || got[0].ID != cid(tax, 0) {
				t.Errorf("taker tray = %v", got)
			}
			lr := w.LastRound
			if lr == nil || lr.Correct != c.correct || lr.Taker != string(c.taker) || lr.Judge != "p1" || lr.Sender != "p0" || lr.Card.Type != "tax_audit" {
				t.Errorf("last round = %+v", lr)
			}
			if w.Round != nil || w.RoundsPlayed != 1 {
				t.Errorf("round %+v, rounds played %d", w.Round, w.RoundsPlayed)
			}
		})
	}
}

func TestPassOn_ChainAndForcedJudge(t *testing.T) {
	st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), tax))
	mustReject(t, st, pid(1), passOn(pid(2), tax)) // must look first
	st = mustApply(t, st, pid(1), look())
	w := wireOf(t, st)
	if w.Phase != phasePassOn || st.CurrentPlayerID != pid(1) || !slices.Contains(w.Round.SeenBy, "p1") {
		t.Fatalf("after look: phase %s current %s seen %v", w.Phase, st.CurrentPlayerID, w.Round.SeenBy)
	}
	mustReject(t, st, pid(1), judge(verdictTrue))  // looked: must pass on
	mustReject(t, st, pid(1), passOn(pid(0), tax)) // p0 is involved
	mustReject(t, st, pid(1), passOn(pid(1), tax)) // self
	st = mustApply(t, st, pid(1), passOn(pid(2), permit))
	w = wireOf(t, st)
	r := w.Round
	if st.CurrentPlayerID != pid(2) || w.Phase != phaseRespond || r.Sender != "p1" || r.Receiver != "p2" || r.Declared != "permit_freeze" {
		t.Fatalf("after pass: current %s round %+v", st.CurrentPlayerID, r)
	}
	if len(r.Chain) != 2 || r.Chain[1] != (wirePass{From: "p1", To: "p2", Declared: "permit_freeze"}) {
		t.Errorf("chain = %v", r.Chain)
	}
	// Everyone has been involved: p2 must judge.
	mustReject(t, st, pid(2), look())
	// The last declaration is what counts: permit_freeze is false, so a
	// "false" verdict is right and the last sender (p1) takes the card.
	st = mustApply(t, st, pid(2), judge(verdictFalse))
	w = wireOf(t, st)
	if st.CurrentPlayerID != pid(1) || len(w.Trays["p1"]) != 1 || len(w.Trays["p0"]) != 0 {
		t.Errorf("current %s trays %v", st.CurrentPlayerID, w.Trays)
	}
}

func TestEnd_SanctionLoser(t *testing.T) {
	// p1 already holds three Subpoenas; a fourth ends the game.
	st := table(
		[][]int{{cid(subpoena, 3), cid(tax, 0)}, {cid(zoning, 0)}, {cid(noise, 0)}},
		[][]int{nil, {cid(subpoena, 0), cid(subpoena, 1), cid(subpoena, 2)}},
		0)
	st = mustApply(t, st, pid(0), offer(cid(subpoena, 3), pid(1), tax))
	st = mustApply(t, st, pid(1), judge(verdictTrue)) // wrong: p1 takes it
	w := wireOf(t, st)
	if w.Phase != phaseOver || w.LoserID != "p1" || w.EndReason != endSanction || w.SanctionType != "subpoena" {
		t.Fatalf("phase %s loser %s reason %s type %s", w.Phase, w.LoserID, w.EndReason, w.SanctionType)
	}
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultWin || res.LoserID == nil || *res.LoserID != pid(1) || res.WinnerID != nil {
		t.Errorf("IsOver = %v %+v, want p1 as the one loser and no single winner", over, res)
	}
	mustReject(t, st, pid(1), offer(cid(zoning, 0), pid(0), zoning))
}

func TestEnd_FourOfOtherTypesDoNotCount(t *testing.T) {
	st := table(
		[][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}},
		[][]int{nil, {cid(subpoena, 0), cid(subpoena, 1), cid(subpoena, 2), cid(zoning, 1), cid(zoning, 2), cid(zoning, 3)}},
		0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), tax))
	st = mustApply(t, st, pid(1), judge(verdictFalse))
	if over, _ := game.IsOver(st); over {
		t.Fatal("game over without four of one type")
	}
}

func TestEnd_EmptyHandLoser(t *testing.T) {
	// p1 has no cards; when it takes a card it must start the next round.
	st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {}, {cid(noise, 0)}}, nil, 0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), tax))
	st = mustApply(t, st, pid(1), judge(verdictFalse)) // wrong: p1 takes it
	w := wireOf(t, st)
	if w.Phase != phaseOver || w.LoserID != "p1" || w.EndReason != endEmptyHand {
		t.Fatalf("phase %s loser %s reason %s", w.Phase, w.LoserID, w.EndReason)
	}
}

func TestEnd_EmptyHandOnlyWhenStarting(t *testing.T) {
	// p0 passes its last card; p1 judges right, so p0 takes it and must
	// start a round with no cards.
	st := table([][]int{{cid(tax, 0)}, {cid(zoning, 0)}}, nil, 0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), tax))
	if over, _ := game.IsOver(st); over {
		t.Fatal("an empty hand mid-round ended the game")
	}
	st = mustApply(t, st, pid(1), judge(verdictTrue))
	w := wireOf(t, st)
	if w.LoserID != "p0" || w.EndReason != endEmptyHand || w.WinnerID != "p1" {
		t.Fatalf("loser %s reason %s winner %s", w.LoserID, w.EndReason, w.WinnerID)
	}
	_, res := game.IsOver(st)
	if res.WinnerID == nil || *res.WinnerID != pid(1) || res.LoserID == nil || *res.LoserID != pid(0) {
		t.Errorf("two-player result %+v, want p1 winner and p0 loser", res)
	}
}

func TestFilterState_HidesHandsRemovedAndSeed(t *testing.T) {
	st, _ := newSeededGame(players(2), 5)
	for _, viewer := range []engine.PlayerID{pid(0), pid(1), ""} {
		v := roundtrip(t, game.FilterState(st, viewer))
		w := wireOf(t, v)
		if _, ok := v.Data[dealrand.StateKey]; ok {
			t.Errorf("viewer %q sees the seed", viewer)
		}
		if len(w.Removed) != 0 || w.RemovedCount != twoPlayerRemoved {
			t.Errorf("viewer %q: removed %v count %d", viewer, w.Removed, w.RemovedCount)
		}
		for i := 0; i < 2; i++ {
			id := string(pid(i))
			if w.HandCounts[id] != 27 {
				t.Errorf("viewer %q: count of %s is %d", viewer, id, w.HandCounts[id])
			}
			if own := engine.PlayerID(id) == viewer; own != (len(w.Hands[id]) == 27) {
				t.Errorf("viewer %q sees %d cards of %s", viewer, len(w.Hands[id]), id)
			}
		}
	}
}

func TestFilterState_CardInFlightOnlyForThoseWhoSawIt(t *testing.T) {
	st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}, {cid(noise, 0)}, {cid(health, 0)}}, nil, 0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), bribery))
	sees := func(st engine.GameState, viewer engine.PlayerID) bool {
		return wireOf(t, roundtrip(t, game.FilterState(st, viewer))).Round.Card != nil
	}
	check := func(st engine.GameState, want map[engine.PlayerID]bool) {
		t.Helper()
		for viewer, ok := range want {
			if sees(st, viewer) != ok {
				t.Errorf("viewer %q sees the card: %v, want %v", viewer, !ok, ok)
			}
		}
	}
	check(st, map[engine.PlayerID]bool{pid(0): true, pid(1): false, pid(2): false, pid(3): false, "": false})
	st = mustApply(t, st, pid(1), look())
	check(st, map[engine.PlayerID]bool{pid(0): true, pid(1): true, pid(2): false, pid(3): false, "": false})
	st = mustApply(t, st, pid(1), passOn(pid(2), bribery))
	check(st, map[engine.PlayerID]bool{pid(0): true, pid(1): true, pid(2): false, pid(3): false, "": false})
	// Declarations and who looked stay public.
	w := wireOf(t, roundtrip(t, game.FilterState(st, pid(3))))
	if len(w.Round.Chain) != 2 || !slices.Equal(w.Round.SeenBy, []string{"p0", "p1"}) || w.Round.Declared != "bribery_probe" {
		t.Errorf("public round = %+v", w.Round)
	}
	// Once judged, the card is revealed in the tray and the last round.
	st = mustApply(t, st, pid(2), judge(verdictTrue))
	w = wireOf(t, roundtrip(t, game.FilterState(st, pid(3))))
	if w.LastRound == nil || w.LastRound.Card.ID != cid(tax, 0) || len(w.Trays["p2"]) != 1 {
		t.Errorf("after the reveal: last round %+v trays %v", w.LastRound, w.Trays)
	}
}

func TestFilterState_KeepsTheFullStateIntact(t *testing.T) {
	st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}}, nil, 0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), bribery))
	before := roundtrip(t, st)
	_ = game.FilterState(st, pid(1))
	if !reflect.DeepEqual(before.Data, roundtrip(t, st).Data) {
		t.Error("FilterState changed its input")
	}
}

func TestFilterMovePayload_HidesTheOfferedCard(t *testing.T) {
	p := offer(cid(tax, 0), pid(1), bribery)
	if got := game.FilterMovePayload(p, pid(0), pid(0)); got["card_id"] == nil {
		t.Error("the mover lost its own card")
	}
	for _, viewer := range []engine.PlayerID{pid(1), pid(2), ""} {
		got := game.FilterMovePayload(p, pid(0), viewer)
		if _, ok := got["card_id"]; ok {
			t.Errorf("viewer %q sees the offered card", viewer)
		}
		if got["declared"] != "bribery_probe" || got["to"] != "p1" {
			t.Errorf("viewer %q lost the public part: %v", viewer, got)
		}
	}
	if p["card_id"] == nil {
		t.Error("FilterMovePayload mutated its input")
	}
	j := judge(verdictTrue)
	if got := game.FilterMovePayload(j, pid(1), pid(2)); !reflect.DeepEqual(got, j) {
		t.Error("a judge payload was filtered")
	}
}

func TestTimeout_PlaysTheDefaultActionOfThePhase(t *testing.T) {
	timeout := func(st engine.GameState) engine.GameState {
		t.Helper()
		m := engine.Move{PlayerID: st.CurrentPlayerID, Payload: game.TimeoutMove("lose_game"), FromTurnTimer: true}
		if err := game.ValidateMove(st, m); err != nil {
			t.Fatal(err)
		}
		next, err := game.ApplyMove(st, m)
		if err != nil {
			t.Fatal(err)
		}
		return roundtrip(t, next)
	}
	st := table([][]int{{cid(zoning, 0), cid(tax, 1)}, {cid(zoning, 1)}, {cid(noise, 0)}}, nil, 0)
	st = timeout(st)
	w := wireOf(t, st)
	if w.Round == nil || (w.Round.Card.ID != cid(zoning, 0) && w.Round.Card.ID != cid(tax, 1)) ||
		w.Round.Receiver != "p1" || typeIndex(w.Round.Declared) < 0 {
		t.Fatalf("offer timeout: round %+v", w.Round)
	}
	timerDeclared := w.Round.Declared
	timerType := typeNames[typeOf(w.Round.Card.ID)]
	st = mustApply(t, st, pid(1), look())
	st = timeout(st)
	w = wireOf(t, st)
	if w.Round.Receiver != "p2" || w.Round.Declared != timerDeclared {
		t.Fatalf("pass-on timeout: round %+v", w.Round)
	}
	st = timeout(st) // judge: true
	w = wireOf(t, st)
	wantTaker := "p2" // a wrong verdict
	if timerDeclared == timerType {
		wantTaker = "p1"
	}
	if w.LastRound == nil || w.LastRound.Verdict != verdictTrue || w.LastRound.Taker != wantTaker {
		t.Fatalf("judge timeout: last round %+v", w.LastRound)
	}
}

// TestTimeout_OfferedCardFollowsTheHand checks that the timer draws the
// offered card at random from the hand, so its type follows the hand's type
// mix rather than id order, and that the draw is reproducible from the state.
func TestTimeout_OfferedCardFollowsTheHand(t *testing.T) {
	hand := []int{cid(tax, 0), cid(tax, 1), cid(tax, 2), cid(seizure, 0)}
	w := wireOf(t, table([][]int{hand, {cid(zoning, 0)}}, nil, 0))
	const draws = 4000
	picks := map[int]int{}
	types := map[int]int{}
	for i := range draws {
		w.DealSecret = dealrand.SecretFromSeed(int64(i))
		w.RoundsPlayed = i % 5
		a := w.timeoutAction("p0")
		if a.kind != ActionOffer || a.to != "p1" {
			t.Fatalf("draw %d: action %+v", i, a)
		}
		if again := w.timeoutAction("p0"); again != a {
			t.Fatalf("draw %d: %+v then %+v from the same state", i, a, again)
		}
		picks[a.cardID]++
		types[typeOf(a.cardID)]++
	}
	if len(picks) != len(hand) {
		t.Errorf("offered cards %v, want every card of the hand %v and no other", picks, hand)
	}
	for _, id := range hand {
		if share := float64(picks[id]) / draws; share < 0.20 || share > 0.30 {
			t.Errorf("card %d offered in %.3f of timeouts, want about 0.25", id, share)
		}
	}
	if share := float64(types[tax]) / draws; share < 0.70 || share > 0.80 {
		t.Errorf("tax offered in %.3f of timeouts, want about 0.75", share)
	}
}

func TestWithdraw(t *testing.T) {
	hands := [][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0), cid(zoning, 1)}, {cid(noise, 0)}, {cid(health, 0)}}
	t.Run("the current starter leaves", func(t *testing.T) {
		st, err := game.Withdraw(table(hands, nil, 0), pid(0))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(1) || w.Phase != phaseOffer || slices.Contains(w.Players, "p0") || !slices.Equal(w.Withdrawn, []string{"p0"}) {
			t.Fatalf("current %s phase %s players %v", st.CurrentPlayerID, w.Phase, w.Players)
		}
		if w.HandCounts["p0"] != 0 || w.RemovedCount != 2 {
			t.Errorf("hand count %d removed %d", w.HandCounts["p0"], w.RemovedCount)
		}
	})
	t.Run("the receiver leaves", func(t *testing.T) {
		st := mustApply(t, table(hands, nil, 0), pid(0), offer(cid(tax, 0), pid(1), tax))
		st, err := game.Withdraw(st, pid(1))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(0) || w.Phase != phaseOffer || w.Round != nil || len(w.Hands["p0"]) != 2 || w.RoundsPlayed != 1 {
			t.Fatalf("current %s phase %s hand %v", st.CurrentPlayerID, w.Phase, w.Hands["p0"])
		}
	})
	t.Run("the sender leaves", func(t *testing.T) {
		st := mustApply(t, table(hands, nil, 0), pid(0), offer(cid(tax, 0), pid(1), tax))
		st = mustApply(t, st, pid(1), look())
		st = mustApply(t, st, pid(1), passOn(pid(2), tax))
		st, err := game.Withdraw(st, pid(1))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(2) || w.Phase != phaseOffer || len(w.Hands["p2"]) != 2 {
			t.Fatalf("current %s phase %s hand %v", st.CurrentPlayerID, w.Phase, w.Hands["p2"])
		}
	})
	t.Run("a bystander leaves mid-round", func(t *testing.T) {
		st := mustApply(t, table(hands, nil, 0), pid(0), offer(cid(tax, 0), pid(1), tax))
		st, err := game.Withdraw(st, pid(3))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(1) || w.Phase != phaseRespond || w.Round == nil {
			t.Fatalf("current %s phase %s", st.CurrentPlayerID, w.Phase)
		}
	})
	t.Run("the last uninvolved player leaves after a look", func(t *testing.T) {
		st := table(hands[:3], nil, 0)
		st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), tax))
		st = mustApply(t, st, pid(1), look())
		st, err := game.Withdraw(st, pid(2))
		if err != nil {
			t.Fatal(err)
		}
		w := wireOf(t, st)
		if st.CurrentPlayerID != pid(1) || w.Phase != phaseOffer || len(w.Hands["p1"]) != 3 {
			t.Fatalf("current %s phase %s hand %v", st.CurrentPlayerID, w.Phase, w.Hands["p1"])
		}
	})
	t.Run("the last opponent leaves", func(t *testing.T) {
		st, err := game.Withdraw(table(hands[:2], nil, 0), pid(1))
		if err != nil {
			t.Fatal(err)
		}
		over, res := game.IsOver(st)
		if !over || res.WinnerID == nil || *res.WinnerID != pid(0) || res.LoserID != nil {
			t.Fatalf("IsOver = %v %+v, want p0 to win", over, res)
		}
	})
	t.Run("errors", func(t *testing.T) {
		if _, err := game.Withdraw(table(hands, nil, 0), "stranger"); err == nil {
			t.Error("a stranger withdrew")
		}
		st, _ := game.Withdraw(table(hands, nil, 0), pid(3))
		if _, err := game.Withdraw(st, pid(3)); err == nil {
			t.Error("a player withdrew twice")
		}
	})
}
