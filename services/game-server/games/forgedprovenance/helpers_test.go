package forgedprovenance

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

var game = &ForgedProvenance{}

// newSeededGame deals the game whose secret is fixed by seed.
func newSeededGame(p []engine.Player, seed int64) (engine.GameState, error) {
	return newGame(p, dealrand.SecretFromSeed(seed))
}

// pid returns the player ID of seat i.
func pid(i int) engine.PlayerID { return engine.PlayerID(fmt.Sprintf("p%d", i)) }

func sid(i int) string { return string(pid(i)) }

func players(n int) []engine.Player {
	out := make([]engine.Player, n)
	for i := range out {
		out[i] = engine.Player{ID: pid(i), Username: fmt.Sprintf("user%d", i)}
	}
	return out
}

// Tile shorthands.
const (
	R = tileRelic
	F = tileForgery
)

func tiles(ts ...string) []string { return append([]string{}, ts...) }

// table builds a state in the placement phase, after the opening: hands
// and stacks by seat (stacks bottom to top), seat current on the move,
// seat 0 the starter.
func table(t *testing.T, hands, stacks [][]string, current int) engine.GameState {
	t.Helper()
	w := wireState{Phase: phasePlacement, Round: 1, DealSecret: dealrand.SecretFromSeed(42), Identities: map[string]string{},
		Hands: map[string][]string{}, Stacks: map[string][]string{}}
	for i := range hands {
		id := sid(i)
		w.Players = append(w.Players, id)
		w.Identities[id] = identities[i]
		w.Hands[id] = tiles(hands[i]...)
		w.Stacks[id] = tiles(stacks[i]...)
	}
	w.Starter = sid(0)
	normalise(&w)
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: pid(current), Data: encodeWire(&w)}
}

// edit decodes st, lets f change it, and encodes it back with current on
// the move.
func edit(t *testing.T, st engine.GameState, current engine.PlayerID, f func(w *wireState)) engine.GameState {
	t.Helper()
	w := wireOf(t, st)
	f(&w)
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: current, Data: encodeWire(&w)}
}

func wireOf(t *testing.T, st engine.GameState) wireState {
	t.Helper()
	w, err := decodeWire(st.Data)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// roundtrip sends st through JSON, as the database does.
func roundtrip(t *testing.T, st engine.GameState) engine.GameState {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var out engine.GameState
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func move(p engine.PlayerID, payload map[string]any) engine.Move {
	return engine.Move{PlayerID: p, Payload: payload}
}

func mustApply(t *testing.T, st engine.GameState, p engine.PlayerID, payload map[string]any) engine.GameState {
	t.Helper()
	m := move(p, payload)
	if err := game.ValidateMove(st, m); err != nil {
		t.Fatalf("%s %v: %v", p, payload, err)
	}
	next, err := game.ApplyMove(roundtrip(t, st), m)
	if err != nil {
		t.Fatalf("apply %s %v: %v", p, payload, err)
	}
	return roundtrip(t, next)
}

func mustReject(t *testing.T, st engine.GameState, p engine.PlayerID, payload map[string]any) {
	t.Helper()
	if err := game.ValidateMove(st, move(p, payload)); err == nil {
		t.Fatalf("%s %v was accepted", p, payload)
	}
}

func place(tile string) map[string]any { return map[string]any{"action": ActionPlace, "tile": tile} }
func add(tile string) map[string]any   { return map[string]any{"action": ActionAdd, "tile": tile} }
func bid(n int) map[string]any         { return map[string]any{"action": ActionBid, "amount": n} }
func pass() map[string]any             { return map[string]any{"action": ActionPass} }
func reveal(i int) map[string]any      { return map[string]any{"action": ActionReveal, "owner": sid(i)} }
func discard(tile string) map[string]any {
	return map[string]any{"action": ActionDiscard, "tile": tile}
}
func chooseStarter(i int) map[string]any {
	return map[string]any{"action": ActionChooseStarter, "player": sid(i)}
}
func timeout() map[string]any { return map[string]any{"action": ActionTimeout} }

// openAll plays the opening: seat i places tiles[i], each validated against
// the phase state and applied in seat order, as the runtime reveals it.
func openAll(t *testing.T, st engine.GameState, ts ...string) engine.GameState {
	t.Helper()
	order := game.SimultaneousPlayers(st)
	if len(order) != len(ts) {
		t.Fatalf("opening players %v, got %d tiles", order, len(ts))
	}
	for i, p := range order {
		if err := game.ValidateMove(st, move(p, place(ts[i]))); err != nil {
			t.Fatalf("opening %s: %v", p, err)
		}
	}
	for i, p := range order {
		next, err := game.ApplyMove(roundtrip(t, st), move(p, place(ts[i])))
		if err != nil {
			t.Fatalf("reveal %s: %v", p, err)
		}
		st = roundtrip(t, next)
	}
	return st
}
