package centralyard

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

const (
	alice = "alice"
	bob   = "bob"
)

var game = &CentralYard{}

func twoPlayers() []engine.Player {
	return []engine.Player{{ID: alice, Username: alice}, {ID: bob, Username: bob}}
}

func mustNewMatch(t *testing.T, mode string, seed int64) engine.GameState {
	t.Helper()
	st, err := newMatch(twoPlayers(), mode, dealrand.SecretFromSeed(seed))
	if err != nil {
		t.Fatalf("newMatch: %v", err)
	}
	return st
}

// baseTable returns a round with full token stacks, unshuffled bonus stacks,
// an empty Market and no hands. Scenario tests fill in what they need.
func baseTable() table {
	var tb table
	for i := range tb.Market {
		tb.Market[i] = cardNone
	}
	for g := 0; g < numGoods; g++ {
		tb.GoodsLeft[g] = int8(len(goodsTokenValues[g]))
	}
	for i := 0; i < numTiers; i++ {
		tb.Bonus[i] = append([]int8(nil), bonusTokenValues[i]...)
	}
	return tb
}

func marketOf(cs ...Card) [marketSize]Card {
	var v [marketSize]Card
	for i := range v {
		v[i] = cardNone
		if i < len(cs) {
			v[i] = cs[i]
		}
	}
	return v
}

func hand(cs ...Card) [numGoods]int8 {
	var h [numGoods]int8
	for _, c := range cs {
		h[c]++
	}
	return h
}

func repeat(c Card, n int) []Card {
	out := make([]Card, n)
	for i := range out {
		out[i] = c
	}
	return out
}

type scenario struct {
	mode    string
	current int
	seals   [2]int
	round   int
	starter int
}

// stateWith wraps tb in a full engine state.
func stateWith(t *testing.T, tb table, sc scenario) engine.GameState {
	t.Helper()
	if sc.mode == "" {
		sc.mode = ModeStandard
	}
	if sc.round == 0 {
		sc.round = 1
	}
	w := wireState{
		Players:      []string{alice, bob},
		Mode:         sc.mode,
		SealsToWin:   sealsToWin(sc.mode),
		Seals:        map[string]int{alice: sc.seals[0], bob: sc.seals[1]},
		Round:        sc.round,
		Phase:        phasePlaying,
		DealSecret:   dealrand.SecretFromSeed(42),
		RoundStarter: []string{alice, bob}[sc.starter],
		Rounds:       []wireRound{},
	}
	writeTable(&w, &tb)
	return engine.GameState{CurrentPlayerID: engine.PlayerID(w.Players[sc.current]), Data: encodeWire(&w)}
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

// mustApply round-trips the state through JSON like the runtime does, then
// validates and applies the move.
func mustApply(t *testing.T, st engine.GameState, player string, payload map[string]any) engine.GameState {
	t.Helper()
	st = roundtrip(t, st)
	m := mv(player, roundtripPayload(t, payload))
	// Timeout payloads are only legal when the runtime's turn timer sends them.
	m.FromTurnTimer = payload["action"] == ActionTimeout
	if err := game.ValidateMove(st, m); err != nil {
		t.Fatalf("ValidateMove(%v): %v", payload, err)
	}
	out, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatalf("ApplyMove(%v): %v", payload, err)
	}
	return out
}

func roundtripPayload(t *testing.T, p map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	return out
}

func expectInvalid(t *testing.T, st engine.GameState, player string, payload map[string]any, wantSubstr string) {
	t.Helper()
	err := game.ValidateMove(roundtrip(t, st), mv(player, roundtripPayload(t, payload)))
	if err == nil {
		t.Fatalf("ValidateMove(%v) = nil, want error containing %q", payload, wantSubstr)
	}
	if !strings.Contains(err.Error(), wantSubstr) {
		t.Fatalf("ValidateMove(%v) = %q, want it to contain %q", payload, err, wantSubstr)
	}
}

func wireOf(t *testing.T, st engine.GameState) wireState {
	t.Helper()
	w, err := decodeWire(st.Data)
	if err != nil {
		t.Fatalf("decodeWire: %v", err)
	}
	return w
}

func tableOf(t *testing.T, st engine.GameState) table {
	t.Helper()
	w := wireOf(t, st)
	tb, err := tableFromWire(&w)
	if err != nil {
		t.Fatalf("tableFromWire: %v", err)
	}
	return tb
}

func takeGood(slot int) map[string]any {
	return map[string]any{"action": ActionTakeGood, "slot": slot}
}

func exchange(slots []int, give ...Card) map[string]any {
	names := make([]string, len(give))
	for i, c := range give {
		names[i] = c.String()
	}
	return map[string]any{"action": ActionExchange, "take_slots": slots, "give": names}
}

func takeGuards() map[string]any { return map[string]any{"action": ActionTakeGuards} }

func sell(g Card, n int) map[string]any {
	return map[string]any{"action": ActionSell, "good": g.String(), "count": n}
}
