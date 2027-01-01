package bureaucracy

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

var game = &Bureaucracy{}

// newSeededGame deals the game whose secret is fixed by seed.
func newSeededGame(p []engine.Player, seed int64) (engine.GameState, error) {
	return newGame(p, dealrand.SecretFromSeed(seed))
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

// Card ids of each type: the k-th copy of type t is t*8+k.
const (
	tax = iota
	zoning
	noise
	health
	subpoena
	permit
	bribery
	seizure
)

func cid(t, k int) int { return t*copiesPerType + k }

func cards(ids ...int) []wireCard {
	out := make([]wireCard, len(ids))
	for i, id := range ids {
		out[i] = cardWire(id)
	}
	return out
}

// table builds a state in the offer phase with the given hands and trays
// (indexed by seat); seat current starts the round.
func table(hands, trays [][]int, current int) engine.GameState {
	w := wireState{Phase: phaseOffer, Hands: map[string][]wireCard{}, Trays: map[string][]wireCard{}}
	for i := range hands {
		id := string(pid(i))
		w.Players = append(w.Players, id)
		w.Hands[id] = cards(hands[i]...)
		if i < len(trays) {
			w.Trays[id] = cards(trays[i]...)
		}
	}
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: pid(current), Data: encodeWire(&w)}
}

func wireOf(t *testing.T, st engine.GameState) wireState {
	t.Helper()
	w, err := decodeWire(st.Data)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func mustApply(t *testing.T, st engine.GameState, p engine.PlayerID, payload map[string]any) engine.GameState {
	t.Helper()
	m := engine.Move{PlayerID: p, Payload: payload}
	if err := game.ValidateMove(st, m); err != nil {
		t.Fatalf("validate %v for %s: %v", payload, p, err)
	}
	next, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatalf("apply %v for %s: %v", payload, p, err)
	}
	return roundtrip(t, next)
}

func mustReject(t *testing.T, st engine.GameState, p engine.PlayerID, payload map[string]any) {
	t.Helper()
	if err := game.ValidateMove(st, engine.Move{PlayerID: p, Payload: payload}); err == nil {
		t.Fatalf("%v for %s: accepted, want an error", payload, p)
	}
}

// roundtrip passes state through JSON, as storage does.
func roundtrip(t testing.TB, st engine.GameState) engine.GameState {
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

func offer(card int, to engine.PlayerID, declared int) map[string]any {
	return map[string]any{"action": ActionOffer, "card_id": card, "to": string(to), "declared": typeNames[declared]}
}

func judge(verdict string) map[string]any {
	return map[string]any{"action": ActionJudge, "verdict": verdict}
}

func look() map[string]any { return map[string]any{"action": ActionLook} }

func passOn(to engine.PlayerID, declared int) map[string]any {
	return map[string]any{"action": ActionPassOn, "to": string(to), "declared": typeNames[declared]}
}
