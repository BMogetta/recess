package containmentprotocol

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

var game = &Protocol{}

// newSeededGame deals the game whose secret is fixed by seed.
func newSeededGame(p []engine.Player, variant string, seed int64) (engine.GameState, error) {
	return newGame(p, variant, dealrand.SecretFromSeed(seed))
}

// pid returns the player ID of seat i.
func pid(i int) engine.PlayerID { return engine.PlayerID(fmt.Sprintf("p%d", i)) }

func players(n int) []engine.Player {
	out := make([]engine.Player, n)
	for i := range out {
		out[i] = engine.Player{ID: pid(i), Username: fmt.Sprintf("user%d", i)}
	}
	return out
}

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = string(pid(i))
	}
	return out
}

// card builds a card from a short code like "R3" (color initial, value) with
// the given ID. "M" is multicolor.
func card(id int, code string) Card {
	colors := map[byte]Color{'R': Red, 'B': Blue, 'G': Green, 'Y': Yellow, 'W': White, 'M': Multi}
	c, ok := colors[code[0]]
	if !ok || len(code) != 2 {
		panic("bad card code " + code)
	}
	return Card{ID: id, Color: c, Value: int8(code[1] - '0')}
}

// scenario describes a hand-built table. Card IDs are assigned in order:
// hands first (seat by seat), then the deck.
type scenario struct {
	hands   [][]string
	deck    []string
	colors  int
	stacks  map[Color]int8
	discard []string
	clues   int
	faults  int
	current int
}

func (sc scenario) table() *table {
	colors := sc.colors
	if colors == 0 {
		colors = 5
	}
	t := &table{NumColors: colors, Hands: make([][]HandCard, len(sc.hands)), Clues: maxClues, FinalTurnsLeft: -1}
	if sc.clues != 0 {
		t.Clues = sc.clues
	}
	if sc.clues < 0 {
		t.Clues = 0
	}
	t.Faults = sc.faults
	t.Current = sc.current
	id := 0
	for p, h := range sc.hands {
		for _, code := range h {
			t.Hands[p] = append(t.Hands[p], HandCard{Card: card(id, code), Know: t.freshKnowledge()})
			id++
		}
	}
	for _, code := range sc.deck {
		t.Deck = append(t.Deck, card(id, code))
		id++
	}
	t.DeckCount = len(t.Deck)
	for c, v := range sc.stacks {
		t.Stacks[c] = v
	}
	for _, code := range sc.discard {
		t.Discard = append(t.Discard, card(id, code))
		id++
	}
	return t
}

func stateOf(t *table) engine.GameState {
	variant := VariantBase
	if t.NumColors == 6 {
		variant = VariantAdvanced
	}
	w := wireState{Players: ids(len(t.Hands)), Variant: variant, DealSecret: dealrand.SecretFromSeed(42)}
	writeTable(&w, t)
	return engine.GameState{CurrentPlayerID: pid(t.Current), Data: encodeWire(&w)}
}

func (sc scenario) state() engine.GameState { return stateOf(sc.table()) }

func tableOf(t *testing.T, st engine.GameState) *table {
	t.Helper()
	w, err := decodeWire(st.Data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	tb, err := tableFromWire(&w, string(st.CurrentPlayerID))
	if err != nil {
		t.Fatalf("table: %v", err)
	}
	return tb
}

func move(p engine.PlayerID, payload map[string]any) engine.Move {
	return engine.Move{PlayerID: p, Payload: payload}
}

func play(id int) map[string]any    { return map[string]any{"action": ActionPlay, "card_id": id} }
func discard(id int) map[string]any { return map[string]any{"action": ActionDiscard, "card_id": id} }
func colorClue(target engine.PlayerID, c string) map[string]any {
	return map[string]any{"action": ActionClue, "target": string(target), "color": c}
}
func valueClue(target engine.PlayerID, v int) map[string]any {
	return map[string]any{"action": ActionClue, "target": string(target), "value": v}
}

// mustApply validates and applies a move, failing the test on any error.
func mustApply(t *testing.T, st engine.GameState, p engine.PlayerID, payload map[string]any) engine.GameState {
	t.Helper()
	m := move(p, payload)
	if err := game.ValidateMove(st, m); err != nil {
		t.Fatalf("ValidateMove(%v): %v", payload, err)
	}
	next, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatalf("ApplyMove(%v): %v", payload, err)
	}
	return roundtrip(t, next)
}

// mustReject asserts that a move fails validation.
func mustReject(t *testing.T, st engine.GameState, p engine.PlayerID, payload map[string]any) {
	t.Helper()
	if err := game.ValidateMove(st, move(p, payload)); err == nil {
		t.Fatalf("ValidateMove(%v) accepted an illegal move", payload)
	}
}

// roundtrip passes a state through JSON like Postgres does.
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

// simulate plays a full bot-only game from seed and returns the final table.
func simulate(t testing.TB, n, colors int, seed int64) *table {
	variant := VariantBase
	if colors == 6 {
		variant = VariantAdvanced
	}
	st, err := newSeededGame(players(n), variant, seed)
	if err != nil {
		t.Fatalf("newGame: %v", err)
	}
	w, _ := decodeWire(st.Data)
	tb, err := tableFromWire(&w, string(st.CurrentPlayerID))
	if err != nil {
		t.Fatalf("table: %v", err)
	}
	for steps := 0; !tb.Over; steps++ {
		if steps > 500 {
			t.Fatalf("seed %d: game did not end", seed)
		}
		me := tb.Current
		d := decide(viewFor(tb, me), me)
		if err := tb.validate(me, d.Action); err != nil {
			t.Fatalf("seed %d turn %d: bot chose an illegal move (%s): %v", seed, tb.Turn, d.Reason, err)
		}
		tb.apply(me, d.Action)
	}
	return tb
}

func stateFromData(d map[string]any) engine.GameState {
	return engine.GameState{CurrentPlayerID: pid(0), Data: d}
}
