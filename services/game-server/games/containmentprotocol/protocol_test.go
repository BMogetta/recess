package containmentprotocol

import (
	"reflect"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

func TestInit_DealsBySeatCount(t *testing.T) {
	for n := 2; n <= 5; n++ {
		for _, variant := range []string{VariantBase, VariantAdvanced} {
			st, err := game.InitWithSettings(players(n), map[string]string{SettingVariant: variant})
			if err != nil {
				t.Fatalf("%d players %s: %v", n, variant, err)
			}
			tb := tableOf(t, st)
			size := 5
			if n >= 4 {
				size = 4
			}
			total := 50
			if variant == VariantAdvanced {
				total = 60
			}
			seen := map[int]bool{}
			for p := 0; p < n; p++ {
				if len(tb.Hands[p]) != size {
					t.Errorf("%d players: seat %d holds %d cards, want %d", n, p, len(tb.Hands[p]), size)
				}
				for _, hc := range tb.Hands[p] {
					seen[hc.ID] = true
				}
			}
			for _, c := range tb.Deck {
				seen[c.ID] = true
			}
			if len(seen) != total || tb.DeckCount != total-n*size {
				t.Errorf("%d players %s: %d distinct cards, deck %d", n, variant, len(seen), tb.DeckCount)
			}
			if tb.Clues != maxClues || tb.Faults != 0 || st.CurrentPlayerID != pid(0) {
				t.Errorf("start: clues %d faults %d current %s", tb.Clues, tb.Faults, st.CurrentPlayerID)
			}
			if got := st.Data["max_score"]; got != float64(5*tb.NumColors) && got != 5*tb.NumColors {
				t.Errorf("max_score = %v", got)
			}
		}
	}
}

func TestInit_DeckDistribution(t *testing.T) {
	st, err := newSeededGame(players(2), VariantAdvanced, 7)
	if err != nil {
		t.Fatal(err)
	}
	tb := tableOf(t, st)
	var n counts
	for _, h := range tb.Hands {
		for _, hc := range h {
			n[hc.Color][hc.Value]++
		}
	}
	for _, c := range tb.Deck {
		n[c.Color][c.Value]++
	}
	for c := 0; c < 6; c++ {
		for v := 1; v <= 5; v++ {
			if int(n[c][v]) != copiesPerValue[v] {
				t.Errorf("%s %d: %d copies, want %d", Color(c), v, n[c][v], copiesPerValue[v])
			}
		}
	}
}

func TestInit_Rejects(t *testing.T) {
	if _, err := game.Init(players(1)); err == nil {
		t.Error("1 player accepted")
	}
	if _, err := game.Init(players(6)); err == nil {
		t.Error("6 players accepted")
	}
	if _, err := game.InitWithSettings(players(2), map[string]string{SettingVariant: "chaos"}); err == nil {
		t.Error("unknown variant accepted")
	}
	dup := []engine.Player{{ID: "a"}, {ID: "a"}}
	if _, err := game.Init(dup); err == nil {
		t.Error("duplicate players accepted")
	}
}

func TestFilterState_HidesOwnHandOnly(t *testing.T) {
	st := scenario{
		hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "B3", "G4", "Y5", "W1"}, {"R3", "B4", "G5", "Y1", "W2"}},
		deck:  []string{"R4", "R5"},
	}.state()
	st = mustApply(t, st, pid(0), valueClue(pid(1), 3))
	st = mustApply(t, st, pid(1), colorClue(pid(0), "RED"))

	view := roundtrip(t, game.FilterState(st, pid(0)))
	if _, ok := view.Data[dealrand.StateKey]; ok {
		t.Error("deal secret leaked")
	}
	if deck := view.Data["deck"].([]any); len(deck) != 0 {
		t.Errorf("deck leaked: %v", deck)
	}
	tb := tableOf(t, view)
	for _, hc := range tb.Hands[0] {
		if !hc.hidden() {
			t.Errorf("own card %d visible: %v", hc.ID, hc.Card)
		}
	}
	if !tb.Hands[0][0].Know.Touched || tb.Hands[0][0].Know.Colors != colorBit(Red) {
		t.Errorf("own clue knowledge lost: %+v", tb.Hands[0][0].Know)
	}
	if tb.Hands[0][0].ID != 0 {
		t.Errorf("own card ID changed: %d", tb.Hands[0][0].ID)
	}
	for p := 1; p < 3; p++ {
		for _, hc := range tb.Hands[p] {
			if hc.hidden() {
				t.Errorf("seat %d card %d hidden from a teammate", p, hc.ID)
			}
		}
	}
	if tb.DeckCount != 2 {
		t.Errorf("deck_count = %d, want 2", tb.DeckCount)
	}

	for _, outsider := range []engine.PlayerID{"", "someone-else"} {
		view := tableOf(t, roundtrip(t, game.FilterState(st, outsider)))
		for p := range view.Hands {
			for _, hc := range view.Hands[p] {
				if !hc.hidden() {
					t.Errorf("non-participant %q sees seat %d card %d", outsider, p, hc.ID)
				}
			}
		}
		if !view.Hands[0][0].Know.Touched {
			t.Errorf("non-participant %q lost the public clue knowledge", outsider)
		}
	}
}

func TestFilterState_GameOverRevealsAll(t *testing.T) {
	st := scenario{
		hands:  [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "B3", "G4", "Y5", "W1"}},
		deck:   []string{"R4"},
		faults: 2,
	}.state()
	st = mustApply(t, st, pid(0), play(1)) // B2 on an empty stack: 3rd fault
	tb := tableOf(t, roundtrip(t, game.FilterState(st, pid(0))))
	for _, hc := range tb.Hands[0] {
		if hc.hidden() {
			t.Fatalf("own card %d still hidden after the game ended", hc.ID)
		}
	}
}

func TestClue_KnowledgePositiveAndNegative(t *testing.T) {
	st := scenario{
		hands: [][]string{{"R1", "R1", "B1", "G1", "Y1"}, {"R2", "B3", "R4", "G2", "W2"}},
		deck:  []string{"W1", "W3"},
	}.state()
	st = mustApply(t, st, pid(0), colorClue(pid(1), "RED"))
	tb := tableOf(t, st)
	if tb.Clues != maxClues-1 {
		t.Errorf("clues = %d, want 7", tb.Clues)
	}
	h := tb.Hands[1]
	for i, hc := range h {
		red := hc.Color == Red
		if hc.Know.Touched != red {
			t.Errorf("card %d touched=%v", i, hc.Know.Touched)
		}
		if red && hc.Know.Colors != colorBit(Red) {
			t.Errorf("red card %d colors %b", i, hc.Know.Colors)
		}
		if !red && hc.Know.Colors.has(Red) {
			t.Errorf("non-red card %d still may be red", i)
		}
	}
	rec := tb.Log[0]
	if !reflect.DeepEqual(rec.Touched, []int{5, 7}) || !reflect.DeepEqual(rec.Newly, []int{5, 7}) || rec.Chop != 5 {
		t.Errorf("clue record = %+v", rec)
	}

	st = mustApply(t, st, pid(1), valueClue(pid(0), 1))
	st = mustApply(t, st, pid(0), valueClue(pid(1), 2))
	tb = tableOf(t, st)
	if got := tb.Hands[1][0].Know; got.Values != valueBit(2) || got.ValueClue != 2 || got.Colors != colorBit(Red) {
		t.Errorf("R2 knowledge = %+v", got)
	}
	if got := tb.Hands[1][1].Know; got.Values.has(2) || got.Touched {
		t.Errorf("B3 knowledge = %+v", got)
	}
	if rec := tb.Log[2]; !reflect.DeepEqual(rec.Newly, []int{8, 9}) || rec.Chop != 6 {
		t.Errorf("second clue record = %+v", rec)
	}
}

func TestClue_Legality(t *testing.T) {
	st := scenario{
		hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "R3", "R4", "R5", "B1"}},
		deck:  []string{"W1"},
	}.state()
	mustReject(t, st, pid(0), colorClue(pid(0), "RED"))         // self
	mustReject(t, st, pid(0), colorClue(pid(1), "GREEN"))       // touches nothing
	mustReject(t, st, pid(0), valueClue(pid(1), 6))             // no such value
	mustReject(t, st, pid(0), colorClue(pid(1), "MULTI"))       // multicolor cannot be named
	mustReject(t, st, pid(0), colorClue(pid(1), "PURPLE"))      // unknown color
	mustReject(t, st, pid(0), colorClue("nobody", "RED"))       // not seated
	mustReject(t, st, pid(1), colorClue(pid(0), "RED"))         // not their turn
	mustReject(t, st, pid(0), map[string]any{"action": "clue"}) // nothing named
	mustReject(t, st, pid(0), map[string]any{"action": "clue", "target": "p1", "color": "RED", "value": 2})

	empty := scenario{hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "R3", "R4", "R5", "B1"}}, deck: []string{"W1"}, clues: -1}.state()
	mustReject(t, empty, pid(0), colorClue(pid(1), "RED"))
}

func TestClue_MulticolorStrictRule(t *testing.T) {
	st := scenario{
		colors: 6,
		hands:  [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"M2", "G2", "G3", "W4", "W5"}},
		deck:   []string{"W1"},
	}.state()
	mustReject(t, st, pid(0), colorClue(pid(1), "MULTI"))
	// RED touches only the multicolor card, so the clue is legal.
	st = mustApply(t, st, pid(0), colorClue(pid(1), "RED"))
	tb := tableOf(t, st)
	multi := tb.Hands[1][0].Know
	if !multi.Touched || multi.Colors != colorBit(Red)|colorBit(Multi) {
		t.Errorf("multicolor card after RED: %+v", multi)
	}
	if g := tb.Hands[1][1].Know; g.Colors.has(Red) || g.Colors.has(Multi) {
		t.Errorf("green card after RED still may be red or multi: %b", g.Colors)
	}
	st = mustApply(t, st, pid(1), valueClue(pid(0), 1))
	st = mustApply(t, st, pid(0), colorClue(pid(1), "GREEN"))
	tb = tableOf(t, st)
	if got := tb.Hands[1][0].Know.Colors; got != colorBit(Multi) {
		t.Errorf("RED then GREEN should prove multicolor, colors %b", got)
	}
}

func TestDiscard(t *testing.T) {
	sc := scenario{hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "R3", "R4", "R5", "B1"}}, deck: []string{"W1", "W2"}}
	mustReject(t, sc.state(), pid(0), discard(0)) // 8 tokens

	sc.clues = 5
	st := mustApply(t, sc.state(), pid(0), discard(1))
	tb := tableOf(t, st)
	if tb.Clues != 6 || len(tb.Discard) != 1 || tb.Discard[0].ID != 1 {
		t.Errorf("after discard: clues %d discard %v", tb.Clues, tb.Discard)
	}
	if len(tb.Hands[0]) != 5 || tb.Hands[0][4].ID != 10 || tb.DeckCount != 1 {
		t.Errorf("drew wrong card: hand %v deck %d", tb.Hands[0], tb.DeckCount)
	}
	if tb.Hands[0][4].Know.Touched {
		t.Error("a drawn card carries old knowledge")
	}
	mustReject(t, st, pid(1), discard(0)) // card of another player
}

func TestPlay_LegalIllegalAndBonus(t *testing.T) {
	sc := scenario{
		hands:  [][]string{{"R5", "B2", "G1", "Y4", "W5"}, {"R2", "R3", "R4", "W4", "B1"}},
		deck:   []string{"W1", "W2", "W3"},
		stacks: map[Color]int8{Red: 4, White: 4},
		clues:  6,
	}
	st := mustApply(t, sc.state(), pid(0), play(0)) // R5 on R4: legal, +1 token
	tb := tableOf(t, st)
	if tb.Stacks[Red] != 5 || tb.Clues != 7 || tb.Faults != 0 {
		t.Errorf("legal 5: stack %d clues %d faults %d", tb.Stacks[Red], tb.Clues, tb.Faults)
	}
	st = mustApply(t, st, pid(1), play(5)) // R2 on a complete stack: fault
	tb = tableOf(t, st)
	if tb.Faults != 1 || len(tb.Discard) != 1 || tb.Discard[0].ID != 5 {
		t.Errorf("illegal play: faults %d discard %v", tb.Faults, tb.Discard)
	}
	if len(tb.Hands[1]) != 5 {
		t.Errorf("no draw after a failed play: %d cards", len(tb.Hands[1]))
	}

	sc.clues = 8
	st = mustApply(t, sc.state(), pid(0), play(4)) // W5 with 8 tokens: no bonus
	if tb := tableOf(t, st); tb.Stacks[White] != 5 || tb.Clues != 8 {
		t.Errorf("5 at 8 tokens: stack %d clues %d", tb.Stacks[White], tb.Clues)
	}
}

func TestThirdFault_DefeatScoresZero(t *testing.T) {
	st := scenario{
		hands:  [][]string{{"R1", "B3", "G1", "Y4", "W5"}, {"R2", "R3", "R4", "W4", "B1"}},
		deck:   []string{"W1"},
		stacks: map[Color]int8{Red: 3, Green: 4},
		faults: 2,
	}.state()
	st = mustApply(t, st, pid(0), play(1))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultCooperative || res.Team == nil {
		t.Fatalf("IsOver = %v %+v", over, res)
	}
	if *res.Team != (engine.TeamResult{Outcome: engine.TeamDefeat, Score: 0, MaxScore: 25}) {
		t.Errorf("team = %+v", res.Team)
	}
	mustReject(t, st, pid(1), play(5))
}

func TestVictory_AllStacksComplete(t *testing.T) {
	st := scenario{
		hands:  [][]string{{"W5", "B3", "G1", "Y4", "R1"}, {"R2", "R3", "R4", "W4", "B1"}},
		deck:   []string{"W1"},
		stacks: map[Color]int8{Red: 5, Blue: 5, Green: 5, Yellow: 5, White: 4},
	}.state()
	st = mustApply(t, st, pid(0), play(0))
	over, res := game.IsOver(st)
	if !over || *res.Team != (engine.TeamResult{Outcome: engine.TeamVictory, Score: 25, MaxScore: 25}) {
		t.Fatalf("IsOver = %v %+v", over, res.Team)
	}
}

func TestFinalRound_EachPlayerOneMoreTurn(t *testing.T) {
	st := scenario{
		hands:   [][]string{{"R1", "B2", "G3", "Y4"}, {"R2", "B3", "G4", "Y5"}, {"R3", "B4", "G5", "Y1"}, {"W1", "W2", "W3", "W4"}},
		deck:    []string{"B1"},
		clues:   4,
		current: 1,
	}.state()
	st = mustApply(t, st, pid(1), discard(4)) // draws the last card
	tb := tableOf(t, st)
	if tb.DeckCount != 0 || tb.FinalTurnsLeft != 4 {
		t.Fatalf("final round not started: deck %d turns left %d", tb.DeckCount, tb.FinalTurnsLeft)
	}
	if st.Data["final_round"] != true {
		t.Error("final_round flag missing")
	}
	for _, p := range []int{2, 3, 0} {
		st = mustApply(t, st, pid(p), valueClue(pid((p+1)%4), int(tableOf(t, st).Hands[(p+1)%4][0].Value)))
		if over, _ := game.IsOver(st); over {
			t.Fatalf("game ended before seat 1 took its final turn")
		}
	}
	if st.CurrentPlayerID != pid(1) {
		t.Fatalf("seat 1 should take the last turn, current %s", st.CurrentPlayerID)
	}
	st = mustApply(t, st, pid(1), play(5)) // B3 on an empty stack: a fault, not the 3rd
	over, res := game.IsOver(st)
	if !over || res.Team.Outcome != engine.TeamCompleted {
		t.Fatalf("after the final round: over %v team %+v", over, res.Team)
	}
}

func TestTimeout(t *testing.T) {
	sc := scenario{hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "R3", "R4", "W4", "B1"}}, deck: []string{"W1", "W2"}, clues: 5}
	st := sc.state()
	timeout := game.TimeoutMove("lose_turn")
	if err := game.ValidateMove(st, move(pid(0), timeout)); err == nil {
		t.Fatal("a client may not send the timeout payload")
	}
	m := engine.Move{PlayerID: pid(0), Payload: timeout, FromTurnTimer: true}
	next, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatal(err)
	}
	tb := tableOf(t, next)
	if len(tb.Discard) != 1 || tb.Discard[0].ID != 0 || tb.Clues != 6 || next.CurrentPlayerID != pid(1) {
		t.Errorf("lose_turn should discard the chop: discard %v clues %d", tb.Discard, tb.Clues)
	}
	if next.Data["last_action"].(map[string]any)["penalty"] != "lose_turn" {
		t.Errorf("last_action = %v", next.Data["last_action"])
	}

	sc.clues = 8
	next, err = game.ApplyMove(sc.state(), m)
	if err != nil {
		t.Fatal(err)
	}
	if tb := tableOf(t, next); tb.Clues != 7 || len(tb.Log) != 1 || tb.Log[0].Value != 2 || tb.Log[0].Target != 1 {
		t.Errorf("lose_turn with 8 tokens should clue the next player: %+v", tb.Log)
	}

	lose := engine.Move{PlayerID: pid(0), Payload: game.TimeoutMove("lose_game"), FromTurnTimer: true}
	next, err = game.ApplyMove(sc.state(), lose)
	if err != nil {
		t.Fatal(err)
	}
	if over, res := game.IsOver(next); !over || res.Team.Outcome != engine.TeamDefeat || res.Team.Score != 0 {
		t.Errorf("lose_game: over %v team %+v", over, res.Team)
	}
}

func TestMoves_TurnAndOwnership(t *testing.T) {
	st := scenario{hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "R3", "R4", "W4", "B1"}}, deck: []string{"W1"}}.state()
	mustReject(t, st, pid(1), play(5))
	mustReject(t, st, pid(0), play(5))
	mustReject(t, st, pid(0), play(99))
	mustReject(t, st, pid(0), map[string]any{"action": "dance"})
	mustReject(t, st, pid(0), map[string]any{"action": "play"})
}

func TestApplyMove_DoesNotMutateInput(t *testing.T) {
	st := roundtrip(t, scenario{hands: [][]string{{"R1", "B2", "G3", "Y4", "W5"}, {"R2", "R3", "R4", "W4", "B1"}}, deck: []string{"W1"}, clues: 5}.state())
	before := roundtrip(t, st)
	if _, err := game.ApplyMove(st, move(pid(0), discard(0))); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(st, before) {
		t.Error("ApplyMove mutated its input state")
	}
	a, _ := game.ApplyMove(st, move(pid(0), discard(0)))
	b, _ := game.ApplyMove(st, move(pid(0), discard(0)))
	if !reflect.DeepEqual(roundtrip(t, a), roundtrip(t, b)) {
		t.Error("ApplyMove is not deterministic")
	}
}

func TestAbandonedResult(t *testing.T) {
	base, _ := newSeededGame(players(3), VariantBase, 1)
	adv, _ := newSeededGame(players(3), VariantAdvanced, 1)
	if r := game.AbandonedResult(base); r != (engine.TeamResult{Outcome: engine.TeamDefeat, MaxScore: 25}) {
		t.Errorf("base = %+v", r)
	}
	if r := game.AbandonedResult(adv); r.MaxScore != 30 {
		t.Errorf("advanced = %+v", r)
	}
	if !engine.IsCooperative(game) {
		t.Error("the game must declare itself cooperative")
	}
}
