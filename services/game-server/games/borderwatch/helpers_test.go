package borderwatch

import (
	"encoding/json"
	"sort"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

const (
	alice = "alice"
	bob   = "bob"
)

var game = &Borderwatch{}

func twoPlayers() []engine.Player {
	return []engine.Player{{ID: alice, Username: alice}, {ID: bob, Username: bob}}
}

func mustNewGame(t *testing.T, mode string, seed int64) engine.GameState {
	t.Helper()
	st, err := newGame(twoPlayers(), mode, dealrand.SecretFromSeed(seed))
	if err != nil {
		t.Fatalf("newGame: %v", err)
	}
	return st
}

// emptyTable returns a table with no cards anywhere. Scenario tests put
// every card they need, and the rest of the deck goes where they say.
func emptyTable(orders bool) table {
	t := table{orders: orders, winner: noSeat, turn: 1}
	for i := range t.posts {
		t.posts[i].owner = noSeat
		for s := 0; s < 2; s++ {
			for j := range t.posts[i].sides[s].cards {
				t.posts[i].sides[s].cards[j] = cardNone
			}
		}
	}
	for p := 0; p < 2; p++ {
		for j := range t.hands[p].cards {
			t.hands[p].cards[j] = cardNone
		}
	}
	t.decks[deckTroop] = []Card{}
	t.decks[deckOrder] = []Card{}
	t.discard = []Card{}
	return t
}

// put places cards on seat's side of post i, bumping seq so the side gets a
// fill timestamp when it fills.
func put(tb *table, seat, i int, cards ...Card) {
	for _, c := range cards {
		tb.seq++
		tb.place(seat, i, c)
	}
}

func give(tb *table, seat int, cards ...Card) {
	for _, c := range cards {
		tb.hands[seat].add(c)
	}
}

// fillDeck puts every Troop card that is nowhere else into the Troop Deck
// (ascending order), and in Orders Mode every unaccounted Order card into
// the Order Deck, so card conservation holds.
func fillDeck(tb *table) {
	var seen [numCards]int
	count := func(cs []Card) {
		for _, c := range cs {
			if c >= 0 {
				seen[c]++
			}
		}
	}
	for i := range tb.posts {
		count(tb.posts[i].sides[0].list())
		count(tb.posts[i].sides[1].list())
		if tb.posts[i].blizzard {
			seen[OrdBlizzard]++
		}
		if tb.posts[i].trench {
			seen[OrdTrench]++
		}
	}
	count(tb.hands[0].list())
	count(tb.hands[1].list())
	count(tb.discard)
	count(tb.decks[deckTroop])
	count(tb.decks[deckOrder])
	for c := Card(0); c < numTroops; c++ {
		if seen[c] == 0 {
			tb.decks[deckTroop] = append(tb.decks[deckTroop], c)
		}
	}
	if tb.orders {
		var want [numCards]int
		for _, c := range orderDeckComposition {
			want[c]++
		}
		for c := OrdChampion; c < cardEnd; c++ {
			for i := seen[c]; i < want[c]; i++ {
				tb.decks[deckOrder] = append(tb.decks[deckOrder], c)
			}
		}
	}
}

// stateOf wraps tb in a full engine state.
func stateOf(t *testing.T, tb table) engine.GameState {
	t.Helper()
	w := wireState{Players: []string{alice, bob}, DealSecret: dealrand.SecretFromSeed(42)}
	writeTable(&w, &tb)
	return engine.GameState{CurrentPlayerID: engine.PlayerID(w.Players[tb.current]), Data: encodeWire(&w)}
}

func tableOf(t *testing.T, st engine.GameState) table {
	t.Helper()
	w := wireOf(t, st)
	tb, err := tableFromWire(&w, string(st.CurrentPlayerID))
	if err != nil {
		t.Fatalf("tableFromWire: %v", err)
	}
	return tb
}

func wireOf(t *testing.T, st engine.GameState) wireState {
	t.Helper()
	w, err := decodeWire(st.Data)
	if err != nil {
		t.Fatalf("decodeWire: %v", err)
	}
	return w
}

func roundtrip(t *testing.T, st engine.GameState) engine.GameState {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out engine.GameState
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func mv(player string, payload map[string]any) engine.Move {
	return engine.Move{PlayerID: engine.PlayerID(player), Payload: payload}
}

func mustApply(t *testing.T, st engine.GameState, player string, payload map[string]any) engine.GameState {
	t.Helper()
	m := mv(player, payload)
	if err := game.ValidateMove(st, m); err != nil {
		t.Fatalf("ValidateMove(%v): %v", payload, err)
	}
	next, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatalf("ApplyMove(%v): %v", payload, err)
	}
	return roundtrip(t, next)
}

func mustReject(t *testing.T, st engine.GameState, player string, payload map[string]any) {
	t.Helper()
	if err := game.ValidateMove(st, mv(player, payload)); err == nil {
		t.Fatalf("move %v was accepted", payload)
	}
	if _, err := game.ApplyMove(st, mv(player, payload)); err == nil {
		t.Fatalf("ApplyMove accepted %v", payload)
	}
}

func timeoutMove(st engine.GameState, penalty string) engine.Move {
	return engine.Move{PlayerID: st.CurrentPlayerID, Payload: game.TimeoutMove(penalty), FromTurnTimer: true}
}

func play(card Card, post int) map[string]any {
	return map[string]any{"action": ActionPlay, "card": card.String(), "post": post}
}

func claim(post int) map[string]any {
	return map[string]any{"action": ActionClaim, "post": post}
}

func draw(deck string) map[string]any {
	return map[string]any{"action": ActionDraw, "deck": deck}
}

func maneuver(card Card, post int, target Card, toPost int) map[string]any {
	m := map[string]any{"action": ActionPlay, "card": card.String(), "post": post, "target": target.String()}
	if card != OrdAmbush {
		m["to_post"] = toPost
	}
	return m
}

// assertConservation checks that every card is in exactly one place.
func assertConservation(t *testing.T, tb *table) {
	t.Helper()
	var seen [numCards]int
	add := func(cs []Card) {
		for _, c := range cs {
			if c < 0 || c >= cardEnd {
				t.Fatalf("invalid card %d", c)
			}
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
	for c := Card(0); c < numTroops; c++ {
		if seen[c] != 1 {
			t.Fatalf("troop %s seen %d times", c, seen[c])
		}
	}
	var want [numCards]int
	if tb.orders {
		for _, c := range orderDeckComposition {
			want[c]++
		}
	}
	for c := OrdChampion; c < cardEnd; c++ {
		if seen[c] != want[c] {
			t.Fatalf("order %s seen %d times, want %d", c, seen[c], want[c])
		}
	}
}

func sortedNames(cs []string) []string {
	out := append([]string(nil), cs...)
	sort.Strings(out)
	return out
}

// tableP is tableOf for call chains that need an addressable table.
func tableP(t *testing.T, st engine.GameState) *table {
	t.Helper()
	tb := tableOf(t, st)
	return &tb
}

func engineID(s string) engine.PlayerID { return engine.PlayerID(s) }
