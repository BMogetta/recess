package containmentprotocol

import (
	"math/rand"
	"sort"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// benchSeeds is the fixed seed set of the score benchmark.
const benchSeeds = 200

// minMeanScore is a floor on the bot-only mean score per player count (Base
// Mode). It catches a policy regression without pinning exact numbers.
var minMeanScore = map[int]float64{2: 16, 3: 16, 4: 16, 5: 16}

// TestBots_ScoreDistribution plays full bot-only tables over fixed seeds for
// every player count and reports the score distribution. Run with -v to see
// it.
func TestBots_ScoreDistribution(t *testing.T) {
	// The floor is checked on the 5-color game only. The 6-color run is a
	// report that still drives the variant's code paths, so a light run
	// keeps it to a handful of seeds.
	seeds := benchSeeds
	if arena.Light() {
		seeds = 24
	}
	for _, colors := range []int{5, 6} {
		seeds := seeds
		if colors == 6 && arena.Light() {
			seeds = 4
		}
		for n := 2; n <= 5; n++ {
			scores := make([]int, 0, seeds)
			defeats, perfect := 0, 0
			for s := 0; s < seeds; s++ {
				tb := simulate(t, n, colors, int64(1000+s))
				scores = append(scores, tb.score())
				switch tb.Outcome {
				case outcomeDefeat:
					defeats++
				case outcomeVictory:
					perfect++
				}
			}
			sort.Ints(scores)
			sum := 0
			for _, v := range scores {
				sum += v
			}
			mean := float64(sum) / float64(len(scores))
			t.Logf("%d colors, %d players, %d seeds: mean %.2f, median %d, min %d, max %d, defeats %d, perfect %d",
				colors, n, seeds, mean, scores[len(scores)/2], scores[0], scores[len(scores)-1], defeats, perfect)
			if colors == 5 && mean < minMeanScore[n] {
				t.Errorf("%d players: mean score %.2f below the %.0f floor", n, mean, minMeanScore[n])
			}
		}
	}
}

// The bot decides from its own view only: changing the identities of its
// own hidden cards (keeping the deck consistent) never changes its move.
func TestBots_NeverUseOwnHiddenCards(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	checked := 0
	for seed := int64(0); seed < int64(arena.Sized(30, 12)); seed++ {
		for n := 2; n <= 5; n++ {
			st, _ := newSeededGame(players(n), VariantBase, seed)
			w, _ := decodeWire(st.Data)
			tb, _ := tableFromWire(&w, string(st.CurrentPlayerID))
			stop := rng.Intn(40)
			for step := 0; step < stop && !tb.Over; step++ {
				me := tb.Current
				tb.apply(me, decide(viewFor(tb, me), me).Action)
			}
			if tb.Over || len(tb.Deck) == 0 {
				continue
			}
			me := tb.Current
			want := decide(viewFor(tb, me), me)
			for k := 0; k < 5; k++ {
				alt := swapOwnHand(tb, me, rng)
				got := decide(viewFor(alt, me), me)
				if got.Action != want.Action {
					t.Fatalf("seed %d: decision changed with the bot's own hidden cards: %+v vs %+v", seed, got, want)
				}
				// The full-state adapter path must agree with the view.
				a := NewAdapter()
				m, err := a.Decide(&simState{es: stateOf(alt)}, pid(me))
				if err != nil {
					t.Fatal(err)
				}
				wantMove, _ := bot.MoveFromPayload(actionPayload(want.Action, ids(n)))
				if m != wantMove {
					t.Fatalf("seed %d: adapter decided %s, view decided %s", seed, m, wantMove)
				}
			}
			checked++
		}
	}
	if checked < arena.Sized(50, 20) {
		t.Fatalf("only %d positions checked", checked)
	}
}

// swapOwnHand exchanges each of seat me's cards with a random deck card,
// keeping IDs and knowledge in place: the bot cannot tell the difference.
func swapOwnHand(tb *table, me int, rng *rand.Rand) *table {
	alt := tb.clone()
	for i := range alt.Hands[me] {
		j := rng.Intn(len(alt.Deck))
		hc := &alt.Hands[me][i]
		hc.Color, alt.Deck[j].Color = alt.Deck[j].Color, hc.Color
		hc.Value, alt.Deck[j].Value = alt.Deck[j].Value, hc.Value
	}
	return alt
}

func TestPolicy_PlaysKnownPlayable(t *testing.T) {
	tb := scenario{
		hands: [][]string{{"B2", "G3", "R1", "Y4", "W5"}, {"R2", "B3", "R4", "G2", "W2"}},
		deck:  []string{"W1"},
	}.table()
	tb.Hands[0][2].Know.Values = valueBit(1) // a known 1 on empty stacks
	tb.Hands[0][2].Know.Touched = true
	d := decide(viewFor(tb, 0), 0)
	if d.Action != (action{Kind: actPlay, CardID: 2}) {
		t.Fatalf("decision = %+v, want to play card 2", d)
	}
}

func TestPolicy_GivesPlayClue(t *testing.T) {
	tb := scenario{
		hands: [][]string{{"B2", "G3", "B3", "Y4", "W5"}, {"G4", "B4", "Y3", "W3", "R1"}},
		deck:  []string{"W1"},
	}.table()
	d := decide(viewFor(tb, 0), 0)
	if d.Action.Kind != actClue || d.Action.Target != 1 {
		t.Fatalf("decision = %+v, want a clue to seat 1", d)
	}
	// The newest card R1 is the only playable one; the clue must focus it
	// and not touch the chop (G4), which would read as a save.
	next := tb.clone()
	next.apply(0, d.Action)
	focus, kind := readClue(next.Log[0], focusKnowledge(next, next.Log[0]), next.NumColors)
	if kind != cluePlay || focus != 9 {
		t.Fatalf("clue %+v read as focus %d kind %d", d.Action, focus, kind)
	}
	// Seat 1 then plays it.
	d1 := decide(viewFor(next, 1), 1)
	if d1.Action != (action{Kind: actPlay, CardID: 9}) {
		t.Fatalf("receiver decision = %+v, want to play card 9", d1)
	}
}

func TestPolicy_SavesCriticalChop(t *testing.T) {
	tb := scenario{
		hands:   [][]string{{"B2", "G3", "B3", "Y4", "W4"}, {"G5", "B4", "Y3", "W3", "R3"}},
		deck:    []string{"W1"},
		discard: []string{"R1", "R1", "R1"},
		clues:   5,
	}.table()
	d := decide(viewFor(tb, 0), 0)
	if d.Action.Kind != actClue || d.Action.Target != 1 {
		t.Fatalf("decision = %+v, want to save seat 1's G5", d)
	}
	next := tb.clone()
	next.apply(0, d.Action)
	if focus, kind := readClue(next.Log[0], focusKnowledge(next, next.Log[0]), next.NumColors); kind != clueSave || focus != 5 {
		t.Fatalf("clue %+v read as focus %d kind %d", d.Action, focus, kind)
	}
}

func TestPolicy_DiscardsChop(t *testing.T) {
	tb := scenario{
		hands:   [][]string{{"B2", "G3", "B3", "Y4", "W4"}, {"G4", "B4", "Y3", "W3", "R3"}},
		deck:    []string{"W1"},
		discard: []string{"R1", "R1", "R1"},
		clues:   2,
	}.table()
	tb.Hands[0][0].Know.Touched = true
	d := decide(viewFor(tb, 0), 0)
	if d.Action != (action{Kind: actDiscard, CardID: 1}) {
		t.Fatalf("decision = %+v, want to discard the chop (card 1)", d)
	}
}

// Bots keep playing correctly next to a player who moves at random, as in a
// table with one human and several bots.
func TestBots_MixedTableWithUnpredictablePlayer(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	a := NewAdapter()
	for seed := int64(0); seed < int64(arena.Sized(40, 8)); seed++ {
		n := 2 + int(seed%4)
		st, _ := newSeededGame(players(n), VariantAdvanced, seed)
		var s bot.BotGameState = &simState{es: st}
		for steps := 0; !a.IsTerminal(s); steps++ {
			if steps > 500 {
				t.Fatalf("seed %d: game did not end", seed)
			}
			cur := a.CurrentPlayer(s)
			var m bot.BotMove
			if cur == pid(0) {
				moves := a.ValidMoves(s)
				m = moves[rng.Intn(len(moves))]
			} else {
				var err error
				if m, err = a.Decide(s, cur); err != nil {
					t.Fatalf("seed %d: Decide: %v", seed, err)
				}
			}
			payload, _ := m.Payload()
			es := s.EngineState()
			if err := game.ValidateMove(es, engine.Move{PlayerID: cur, Payload: payload}); err != nil {
				t.Fatalf("seed %d: %s chose an illegal move %s: %v", seed, cur, m, err)
			}
			s = a.ApplyMove(s, m)
		}
		if r := a.Result(s, pid(0)); r < 0 || r > 1 {
			t.Fatalf("result %v out of range", r)
		}
	}
}

func TestAdapter_DeterminizeKeepsKnowledge(t *testing.T) {
	st, _ := newSeededGame(players(3), VariantBase, 3)
	st = mustApply(t, st, pid(0), valueClue(pid(1), int(tableOf(t, st).Hands[1][0].Value)))
	a := NewAdapter()
	for i := 0; i < 20; i++ {
		det := a.Determinize(&simState{es: st}, pid(1))
		tb := tableOf(t, det.EngineState())
		for _, hc := range tb.Hands[1] {
			if hc.hidden() || !hc.Know.Colors.has(hc.Color) || !hc.Know.Values.has(hc.Value) {
				t.Fatalf("determinized card %+v contradicts its knowledge", hc)
			}
		}
		if len(tb.Deck) != tb.DeckCount {
			t.Fatalf("deck %d cards, count %d", len(tb.Deck), tb.DeckCount)
		}
	}
	if len(a.ValidMoves(&simState{es: st})) == 0 {
		t.Fatal("no valid moves at the start")
	}
}

// focusKnowledge returns the current knowledge of a clue's focus card.
func focusKnowledge(tb *table, rec ClueRecord) Knowledge {
	f, _ := clueFocus(rec)
	for _, h := range tb.Hands {
		for _, hc := range h {
			if hc.ID == f {
				return hc.Know
			}
		}
	}
	return Knowledge{}
}
