package centralyard

import (
	"slices"
	"testing"

	"github.com/recess/game-server/internal/bot"
)

// overCounted reports whether tb holds more copies of some card than the
// deck has.
func overCounted(tb *table) bool {
	var counts [numGoods + 1]int
	for p := 0; p < 2; p++ {
		for g := 0; g < numGoods; g++ {
			counts[g] += int(tb.Hands[p][g])
		}
		counts[Guard] += int(tb.Favors[p])
	}
	for _, c := range tb.Market {
		if c != cardNone {
			counts[c]++
		}
	}
	for _, c := range tb.Deck {
		counts[c]++
	}
	for _, c := range tb.Discard {
		counts[c]++
	}
	for c, n := range counts {
		if n > deckComposition[c] {
			return true
		}
	}
	return false
}

// Full forgetting lets discarded cards back into the opponent's hand or the
// deck and stops forcing the opponent's known cards into its hand, while
// every hidden zone keeps its real size. Full memory does neither.
func TestDeterminize_ForgettingTreatsHistoryAsUnseen(t *testing.T) {
	for _, c := range []struct {
		forgetting float64
		want       bool
	}{{0, false}, {1, true}} {
		a := newSeededAdapter(bot.PersonalityProfile{Forgetting: c.forgetting}, 5)
		sawExcess, sawUnknown := false, false
		for _, st := range midGameStates(t, 2, 60) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			obs := st.CurrentPlayerID
			o := seatOf([]string{alice, bob}, string(obs))
			truth := tableOf(t, st)
			d := a.Determinize(toBotState(st), obs).(*simState).t
			if d.handSize(1-o) != truth.handSize(1-o) || len(d.Deck) != len(truth.Deck) {
				t.Fatalf("forgetting %v: opp hand %d/%d deck %d/%d", c.forgetting,
					d.handSize(1-o), truth.handSize(1-o), len(d.Deck), len(truth.Deck))
			}
			if d.Hands[o] != truth.Hands[o] || d.Market != truth.Market || !slices.Equal(d.Discard, truth.Discard) {
				t.Fatalf("forgetting %v: determinization changed what the observer sees", c.forgetting)
			}
			for g := 0; g < numGoods; g++ {
				if d.Known[1-o][g] > d.Hands[1-o][g] {
					t.Fatalf("forgetting %v: known cards exceed the sampled hand", c.forgetting)
				}
				if d.Hands[1-o][g] < truth.Known[1-o][g] {
					sawUnknown = true
				}
			}
			sawExcess = sawExcess || overCounted(&d)
		}
		if sawExcess != c.want || sawUnknown != c.want {
			t.Errorf("forgetting %v: discarded card came back %v, known card dropped %v, want %v",
				c.forgetting, sawExcess, sawUnknown, c.want)
		}
	}
}
