package borderwatch

import (
	"slices"
	"testing"

	"github.com/recess/game-server/internal/bot"
)

// overCounted reports whether tb holds more copies of some card than the
// game has.
func overCounted(tb *table) bool {
	var seen, want [numCards]int
	for c := Card(0); c < numTroops; c++ {
		want[c] = 1
	}
	if tb.orders {
		for _, c := range orderDeckComposition {
			want[c]++
		}
	}
	add := func(cs []Card) {
		for _, c := range cs {
			seen[c]++
		}
	}
	for i := range tb.posts {
		add(tb.posts[i].sides[0].list())
		add(tb.posts[i].sides[1].list())
		if tb.posts[i].blizzard {
			seen[OrdBlizzard]++
		}
		if tb.posts[i].trench {
			seen[OrdTrench]++
		}
	}
	add(tb.hands[0].list())
	add(tb.hands[1].list())
	add(tb.decks[deckTroop])
	add(tb.decks[deckOrder])
	add(tb.discard)
	for c := range seen {
		if seen[c] > want[c] {
			return true
		}
	}
	return false
}

// Full forgetting lets played and discarded cards back into the opponent's
// hand or a deck, while every hidden zone keeps its real size and the
// opponent its public Order card count. Full memory never does.
func TestDeterminize_ForgettingTreatsPlayedCardsAsUnseen(t *testing.T) {
	for _, c := range []struct {
		forgetting float64
		want       bool
	}{{0, false}, {1, true}} {
		a := newSeededAdapter(bot.PersonalityProfile{Forgetting: c.forgetting}, 5)
		saw := false
		for _, st := range midGameStates(t, ModeOrders, 1, 60) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			obs := st.CurrentPlayerID
			o := seatOf([]string{alice, bob}, string(obs))
			truth := tableOf(t, st)
			d := a.Determinize(toBotState(st), obs).(*simState).t
			if d.hands[o] != truth.hands[o] || d.posts != truth.posts {
				t.Fatalf("forgetting %v: determinization changed what the observer sees", c.forgetting)
			}
			if d.hands[1-o].n != truth.hands[1-o].n || d.hands[1-o].orders() != truth.hands[1-o].orders() {
				t.Fatalf("forgetting %v: opponent hand size or order count changed", c.forgetting)
			}
			for dk := 0; dk < 2; dk++ {
				if len(d.decks[dk]) != len(truth.decks[dk]) {
					t.Fatalf("forgetting %v: deck %d size %d, want %d", c.forgetting, dk, len(d.decks[dk]), len(truth.decks[dk]))
				}
			}
			saw = saw || overCounted(&d)
		}
		if saw != c.want {
			t.Errorf("forgetting %v: a played card came back in some world = %v, want %v", c.forgetting, saw, c.want)
		}
	}
}

// A forgetful bot may forget the deck tops it put back with a Scout Report.
func TestDeterminize_ForgettingDropsScoutKnowledge(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1), tc("CRIMSON", 2))
	give(&tb, 1, tc("SLATE", 1))
	fillDeck(&tb)
	st := mustApply(t, stateOf(t, tb), alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	for tableP(t, st).phase == phaseScoutDraw {
		st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "order"})
	}
	st = mustApply(t, st, alice, scoutReturn(tc("CRIMSON", 1), tableP(t, st).scoutDrawn[0]))
	view := roundtrip(t, game.FilterState(st, alice))
	for _, c := range []struct {
		forgetting float64
		wantMoved  bool
	}{{0, false}, {1, true}} {
		a := newSeededAdapter(bot.PersonalityProfile{Forgetting: c.forgetting}, 3)
		moved := false
		for i := 0; i < 40; i++ {
			d := a.Determinize(toBotState(view), alice).(*simState).t
			if d.decks[deckTroop][0] != tc("CRIMSON", 1) {
				moved = true
			}
			if len(d.known[0][deckTroop]) > 0 && d.known[0][deckTroop][0] != d.decks[deckTroop][0] {
				t.Fatal("the remembered top card is not on top")
			}
		}
		if moved != c.wantMoved {
			t.Errorf("forgetting %v: the returned card left the top in some world = %v, want %v", c.forgetting, moved, c.wantMoved)
		}
	}
}

// A forgetful bot proves claims, scores moves and evaluates positions from
// what it remembers: forgotten Troop cards count as still unplayed, so a
// claim that rests on a forgotten card is not offered.
func TestDeterminize_ForgottenCardsAreUnplayedForTheHeuristics(t *testing.T) {
	tb := emptyTable(false)
	put(&tb, 0, 3, tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7))
	put(&tb, 1, 3, tc("AMBER", 9), tc("AMBER", 8))
	// AMBER 7 is gone, so AMBER 9-8 can no longer tie the Royal Phalanx.
	discardCard(&tb, tc("AMBER", 7))
	give(&tb, 0, tc("SLATE", 1))
	give(&tb, 1, tc("SLATE", 2))
	fillDeck(&tb)
	st := stateOf(t, tb)
	for _, c := range []struct {
		forgetting float64
		wantClaim  bool
	}{{0, true}, {1, false}} {
		a := newSeededAdapter(bot.PersonalityProfile{Forgetting: c.forgetting}, 1)
		w := a.Determinize(toBotState(st), alice)
		if got := w.(*simState).forgot.has(tc("AMBER", 7)); got == c.wantClaim {
			t.Fatalf("forgetting %v: AMBER 7 forgotten = %v", c.forgetting, got)
		}
		if got := slices.Contains(a.ValidMoves(w), moves().claim[3]); got != c.wantClaim {
			t.Errorf("forgetting %v: claim offered = %v, want %v", c.forgetting, got, c.wantClaim)
		}
	}
}
