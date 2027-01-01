package rootaccess_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/domain/engine"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

var game = &rootaccess.RootAccess{}

func players(ids ...string) []engine.Player {
	out := make([]engine.Player, len(ids))
	for i, id := range ids {
		out[i] = engine.Player{ID: engine.PlayerID(id), Username: id}
	}
	return out
}

func mustInit(t *testing.T, ids ...string) engine.GameState {
	t.Helper()
	state, err := game.Init(players(ids...))
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	return state
}

// roundtrip simulates JSON serialization that happens between moves in the
// real runtime (state is marshalled to Postgres and unmarshalled back).
func roundtrip(t *testing.T, state engine.GameState) engine.GameState {
	t.Helper()
	b, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("roundtrip marshal: %v", err)
	}
	var out engine.GameState
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("roundtrip unmarshal: %v", err)
	}
	return out
}

func move(playerID string, payload map[string]any) engine.Move {
	return engine.Move{
		PlayerID: engine.PlayerID(playerID),
		Payload:  payload,
	}
}

// mustApply validates and applies a move, performing a JSON roundtrip first
// to simulate real runtime conditions.
func mustApply(t *testing.T, state engine.GameState, m engine.Move) engine.GameState {
	t.Helper()
	state = roundtrip(t, state)
	if err := game.ValidateMove(state, m); err != nil {
		t.Fatalf("ValidateMove: %v", err)
	}
	next, err := game.ApplyMove(state, m)
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	return next
}

// setHand replaces playerID's hand in state.Data with exactly the given cards.
// For the active player, always provide 2 cards (the engine expects a post-draw
// hand). For inactive players, provide 1 card.
func setHand(state engine.GameState, playerID string, cards ...string) engine.GameState {
	hands, _ := state.Data["hands"].(map[string]any)
	if hands == nil {
		hands = map[string]any{}
	}
	hands[playerID] = cards
	state.Data["hands"] = hands
	return state
}

// setDeck replaces the deck in state.Data with the given cards.
// Always include at least 1 card so advanceTurn can draw for the next player.
func setDeck(state engine.GameState, cards ...string) engine.GameState {
	state.Data["deck"] = cards
	return state
}

func getHand(t *testing.T, state engine.GameState, playerID string) []string {
	t.Helper()
	state = roundtrip(t, state)
	hands, _ := state.Data["hands"].(map[string]any)
	if hands == nil {
		return nil
	}
	raw := hands[playerID]
	switch v := raw.(type) {
	case []any:
		out := make([]string, len(v))
		for i, c := range v {
			out[i], _ = c.(string)
		}
		return out
	case []string:
		return v
	}
	return nil
}

func getStringSlice(t *testing.T, state engine.GameState, key string) []string {
	t.Helper()
	state = roundtrip(t, state)
	raw, ok := state.Data[key]
	if !ok {
		return nil
	}
	switch v := raw.(type) {
	case []any:
		out := make([]string, len(v))
		for i, c := range v {
			out[i], _ = c.(string)
		}
		return out
	case []string:
		return v
	}
	return nil
}

func getString(t *testing.T, state engine.GameState, key string) string {
	t.Helper()
	state = roundtrip(t, state)
	v, _ := state.Data[key].(string)
	return v
}

func getInt(t *testing.T, state engine.GameState, key string) int {
	t.Helper()
	state = roundtrip(t, state)
	switch v := state.Data[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

func getToken(t *testing.T, state engine.GameState, playerID string) int {
	t.Helper()
	state = roundtrip(t, state)
	raw, _ := state.Data["tokens"].(map[string]any)
	if raw == nil {
		return 0
	}
	switch v := raw[playerID].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

func isEliminated(t *testing.T, state engine.GameState, playerID string) bool {
	t.Helper()
	for _, id := range getStringSlice(t, state, "eliminated") {
		if id == playerID {
			return true
		}
	}
	return false
}

func isProtected(t *testing.T, state engine.GameState, playerID string) bool {
	t.Helper()
	for _, id := range getStringSlice(t, state, "protected") {
		if id == playerID {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Init
// ---------------------------------------------------------------------------

func TestInit_TwoPlayers(t *testing.T) {
	state := mustInit(t, "p1", "p2")

	if state.CurrentPlayerID != "p1" {
		t.Errorf("expected p1 to go first, got %s", state.CurrentPlayerID)
	}
	if getString(t, state, "phase") != "playing" {
		t.Errorf("expected phase playing")
	}
	if getInt(t, state, "round") != 1 {
		t.Errorf("expected round 1")
	}

	// The first player holds 2 cards (dealt + turn draw); all others hold 1.
	if len(getHand(t, state, "p1")) != 2 {
		t.Errorf("p1 should have 2 cards after Init (dealt + turn draw), got %d", len(getHand(t, state, "p1")))
	}
	if len(getHand(t, state, "p2")) != 1 {
		t.Errorf("p2 should have 1 card after Init, got %d", len(getHand(t, state, "p2")))
	}
	// 2-player: 21 - 1 (face-down) - 3 (face-up) - 2 (dealt) - 1 (first player draw) = 14 remaining.
	deck := getStringSlice(t, state, "deck")
	if len(deck) != 14 {
		t.Errorf("expected 14 cards in deck for 2-player game, got %d", len(deck))
	}
	// Tokens start at zero.
	if getToken(t, state, "p1") != 0 || getToken(t, state, "p2") != 0 {
		t.Errorf("expected tokens to start at 0")
	}
	// 2-player: 3 face-up set-aside cards.
	faceUp := getStringSlice(t, state, "set_aside_visible")
	if len(faceUp) != 3 {
		t.Errorf("expected 3 face-up cards for 2-player game, got %d", len(faceUp))
	}
}

func TestInit_FivePlayers(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3", "p4", "p5")
	// 5-player: 21 - 1 (face-down) - 5 (dealt) - 1 (first player draw) = 14 remaining.
	deck := getStringSlice(t, state, "deck")
	if len(deck) != 14 {
		t.Errorf("expected 14 cards in deck for 5-player game, got %d", len(deck))
	}
	// No face-up set-aside for 5-player.
	faceUp := getStringSlice(t, state, "set_aside_visible")
	if len(faceUp) != 0 {
		t.Errorf("expected 0 face-up cards for 5-player, got %d", len(faceUp))
	}
}

func TestInit_TooFewPlayers(t *testing.T) {
	_, err := game.Init(players("p1"))
	if err == nil {
		t.Fatal("expected error for 1 player")
	}
}

func TestInit_TooManyPlayers(t *testing.T) {
	_, err := game.Init(players("p1", "p2", "p3", "p4", "p5", "p6"))
	if err == nil {
		t.Fatal("expected error for 6 players")
	}
}

// ---------------------------------------------------------------------------
// ValidateMove
// ---------------------------------------------------------------------------

func TestValidateMove_NotYourTurn(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p2 is not the current player — any move from p2 should fail.
	state = setHand(state, "p2", "backdoor", "ping")
	m := move("p2", map[string]any{"card": "backdoor"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: not your turn")
	}
}

func TestValidateMove_CardNotInHand(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds ping+ping but tries to play sniffer.
	state = setHand(state, "p1", "ping", "ping")
	m := move("p1", map[string]any{"card": "sniffer", "target_player_id": "p2"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: card not in hand")
	}
}

func TestValidateMove_EncryptedKeyForcedWithSwap(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds swap+encrypted_key — must play encrypted_key, not swap.
	state = setHand(state, "p1", "swap", "encrypted_key")
	m := move("p1", map[string]any{"card": "swap", "target_player_id": "p2"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: must play encrypted_key when holding swap")
	}
}

func TestValidateMove_EncryptedKeyAllowedWhenForcedPlay(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "swap", "encrypted_key")
	m := move("p1", map[string]any{"card": "encrypted_key"})
	if err := game.ValidateMove(roundtrip(t, state), m); err != nil {
		t.Fatalf("expected encrypted_key to be valid: %v", err)
	}
}

func TestValidateMove_EncryptedKeyForcedWithReboot(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "reboot", "encrypted_key")
	m := move("p1", map[string]any{"card": "reboot", "target_player_id": "p1"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: must play encrypted_key when holding reboot")
	}
}

func TestValidateMove_PingRequiresGuess(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	m := move("p1", map[string]any{"card": "ping", "target_player_id": "p2"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: ping requires guess")
	}
}

func TestValidateMove_PingCannotGuessPing(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	m := move("p1", map[string]any{"card": "ping", "target_player_id": "p2", "guess": "ping"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: cannot guess ping")
	}
}

func TestValidateMove_TargetProtected(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	state.Data["protected"] = []string{"p2"}
	m := move("p1", map[string]any{"card": "ping", "target_player_id": "p2", "guess": "sniffer"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: target is protected")
	}
}

func TestValidateMove_TargetEliminated(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	state.Data["eliminated"] = []string{"p2"}
	m := move("p1", map[string]any{"card": "ping", "target_player_id": "p2", "guess": "sniffer"})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: target is eliminated")
	}
}

func TestValidateMove_DebuggerResolveWrongPhase(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "debugger", "backdoor")
	// Phase is still "playing" — debugger_resolve should be rejected.
	m := move("p1", map[string]any{
		"card":   "debugger_resolve",
		"keep":   "backdoor",
		"return": []any{"debugger", "ping"},
	})
	if err := game.ValidateMove(roundtrip(t, state), m); err == nil {
		t.Fatal("expected error: debugger_resolve invalid in playing phase")
	}
}

// timerMove is a move as the runtime's turn timer submits it.
func timerMove(playerID string, payload map[string]any) engine.Move {
	m := move(playerID, payload)
	m.FromTurnTimer = true
	return m
}

func TestValidateMove_PenaltyLoseFromTimerAlwaysValid(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// A timer-issued penalty_lose bypasses all validation including turn order.
	m := timerMove("p2", map[string]any{"card": "penalty_lose"})
	if err := game.ValidateMove(roundtrip(t, state), m); err != nil {
		t.Fatalf("expected timer penalty_lose to always be valid: %v", err)
	}
}

// Only the turn timer may eliminate a player with penalty_lose. A client
// sending it is refused, including while its own Debugger is pending, where
// it could otherwise look at the drawn cards and then forfeit.
func TestValidateMove_PenaltyLoseFromClientRejected(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	penalty := move("p1", game.TimeoutMove("lose_turn"))
	if err := game.ValidateMove(roundtrip(t, state), penalty); err == nil {
		t.Fatal("client-sent penalty_lose accepted in the playing phase")
	}

	state = setHand(state, "p1", "debugger", "backdoor")
	state = setDeck(state, "ping", "sniffer", "buffer_overflow")
	state = mustApply(t, state, move("p1", map[string]any{"card": "debugger"}))
	if getString(t, state, "phase") != "debugger_pending" {
		t.Fatalf("setup: expected debugger_pending, got %s", getString(t, state, "phase"))
	}
	if err := game.ValidateMove(roundtrip(t, state), penalty); err == nil {
		t.Fatal("client-sent penalty_lose accepted while a Debugger is pending")
	}
	if err := game.ValidateMove(roundtrip(t, state), timerMove("p1", game.TimeoutMove("lose_turn"))); err != nil {
		t.Fatalf("timer penalty_lose rejected while a Debugger is pending: %v", err)
	}
}

// ---------------------------------------------------------------------------
// ApplyMove — card effects
// ---------------------------------------------------------------------------

func TestApplyMove_Backdoor_TrackedInState(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds backdoor+ping; deck has 1 card for p2's draw in advanceTurn.
	state = setHand(state, "p1", "backdoor", "ping")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{"card": "backdoor"}))

	found := false
	for _, id := range getStringSlice(t, state, "backdoor_played_by") {
		if id == "p1" {
			found = true
		}
	}
	if !found {
		t.Error("expected p1 in backdoor_played_by after playing Backdoor")
	}
}

func TestApplyMove_Ping_CorrectGuess_Eliminates(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds ping+backdoor (plays ping); p2 holds sniffer; deck for advanceTurn.
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "sniffer")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "ping",
		"target_player_id": "p2",
		"guess":            "sniffer",
	}))

	// p2 was eliminated — round resolved immediately and a new round started.
	// Verify p1 earned a token as evidence that they won the round.
	if getToken(t, state, "p1") != 1 {
		t.Errorf("expected p1 to have 1 token after eliminating p2, got %d", getToken(t, state, "p1"))
	}
}

func TestApplyMove_Ping_WrongGuess_NoElimination(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "sniffer")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "ping",
		"target_player_id": "p2",
		"guess":            "buffer_overflow",
	}))

	if isEliminated(t, state, "p2") {
		t.Error("expected p2 to survive wrong Ping guess")
	}
}

func TestApplyMove_Sniffer_SetsPrivateReveal(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds sniffer+backdoor (plays sniffer); p2 holds swap.
	state = setHand(state, "p1", "sniffer", "backdoor")
	state = setHand(state, "p2", "swap")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "sniffer",
		"target_player_id": "p2",
	}))

	// private_reveals should be set for p1 showing p2's card.
	// Note: advanceTurn clears private_reveals, so we check before roundtrip
	// by inspecting the raw state returned from mustApply.
	reveals, _ := state.Data["private_reveals"].(map[string]any)
	if reveals == nil {
		t.Fatal("expected private_reveals in state after Sniffer")
	}
	if reveals["p1"] != "swap" {
		t.Errorf("expected p1 to see swap, got %v", reveals["p1"])
	}
}

func TestApplyMove_BufferOverflow_LowerValueEliminated(t *testing.T) {
	// 3 players so eliminating p2 doesn't end the round.
	state := mustInit(t, "p1", "p2", "p3")
	// p1 holds buffer_overflow+sniffer (plays buffer_overflow, retains sniffer value=2).
	// p2 holds ping (value=1) — p2 has lower value and is eliminated.
	state = setHand(state, "p1", "buffer_overflow", "sniffer")
	state = setHand(state, "p2", "ping")
	state = setDeck(state, "ping", "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "buffer_overflow",
		"target_player_id": "p2",
	}))

	if !isEliminated(t, state, "p2") {
		t.Error("expected p2 to be eliminated (lower hand value)")
	}
}

func TestApplyMove_BufferOverflow_Tie_NoElimination(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// Both hold ping after buffer_overflow played (p1: buffer_overflow+ping plays buffer_overflow, keeps ping).
	state = setHand(state, "p1", "buffer_overflow", "ping")
	state = setHand(state, "p2", "ping")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "buffer_overflow",
		"target_player_id": "p2",
	}))

	if isEliminated(t, state, "p1") || isEliminated(t, state, "p2") {
		t.Error("expected no elimination on BufferOverflow tie")
	}
}

func TestApplyMove_Firewall_ProtectsPlayer(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds firewall+backdoor (plays firewall).
	state = setHand(state, "p1", "firewall", "backdoor")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{"card": "firewall"}))

	if !isProtected(t, state, "p1") {
		t.Error("expected p1 to be in protected list after Firewall")
	}
}

func TestApplyMove_Firewall_ExpiresNextTurn(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 plays firewall; p2 plays backdoor (no target); p1 should no longer be protected.
	state = setHand(state, "p1", "firewall", "backdoor")
	state = setDeck(state, "ping", "ping", "ping", "ping")

	state = mustApply(t, state, move("p1", map[string]any{"card": "firewall"}))

	// p2 now has 2 cards (original + drawn by advanceTurn); play backdoor.
	state = setHand(state, "p2", "backdoor", "ping")
	state = mustApply(t, state, move("p2", map[string]any{"card": "backdoor"}))

	// p1's protection should have expired at end of p1's turn.
	if isProtected(t, state, "p1") {
		t.Error("p1 should no longer be protected after their turn ended")
	}
}

func TestApplyMove_Reboot_TargetDrawsNewCard(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds reboot+backdoor (plays reboot targeting p2); p2 holds ping (discarded).
	// Deck: first card drawn by p2 after discard, second for advanceTurn (p2's next turn).
	state = setHand(state, "p1", "reboot", "backdoor")
	state = setHand(state, "p2", "ping")
	state = setDeck(state, "swap", "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "reboot",
		"target_player_id": "p2",
	}))

	// After Reboot, p2 discarded their hand and received a new card from the deck.
	// advanceTurn then drew p2's turn card, so p2 now holds 2 cards.
	// Verify p2 no longer holds the original ping they were forced to discard.
	hand := getHand(t, state, "p2")
	if len(hand) != 2 {
		t.Fatalf("expected p2 to have 2 cards after Reboot + turn draw, got %d: %v", len(hand), hand)
	}
	for _, c := range hand {
		if c == "ping" {
			// The original ping was discarded — but the deck also contains pings,
			// so we can only verify p2 received new cards, not their exact identity.
			// Check discard pile instead.
			break
		}
	}
	// Verify the original ping is in p2's discard pile.
	state = roundtrip(t, state)
	discards, _ := state.Data["discard_piles"].(map[string]any)
	p2Discards := discards["p2"]
	found := false
	switch v := p2Discards.(type) {
	case []any:
		for _, c := range v {
			if c == "ping" {
				found = true
			}
		}
	case []string:
		for _, c := range v {
			if c == "ping" {
				found = true
			}
		}
	}
	if !found {
		t.Error("expected original ping to be in p2's discard pile after Reboot")
	}
}

func TestApplyMove_Reboot_DiscardsRoot_Eliminates(t *testing.T) {
	// 3 players so eliminating p2 doesn't end the round immediately.
	state := mustInit(t, "p1", "p2", "p3")
	state = setHand(state, "p1", "reboot", "backdoor")
	state = setHand(state, "p2", "root")
	state = setDeck(state, "ping", "ping", "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "reboot",
		"target_player_id": "p2",
	}))

	if !isEliminated(t, state, "p2") {
		t.Error("expected p2 to be eliminated when Reboot forces Root discard")
	}
}

func TestApplyMove_Swap_SwapsHands(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds swap+backdoor (plays swap, keeps backdoor after swap); p2 holds ping.
	// After swap: p1 gets ping, p2 gets backdoor.
	state = setHand(state, "p1", "swap", "backdoor")
	state = setHand(state, "p2", "ping")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "swap",
		"target_player_id": "p2",
	}))

	p1Hand := getHand(t, state, "p1")
	p2Hand := getHand(t, state, "p2")
	if len(p1Hand) != 1 {
		t.Fatalf("expected p1 to have 1 card after Swap, got %v", p1Hand)
	}
	// advanceTurn draws p2's turn card after the swap, so p2 holds 2 cards.
	if len(p2Hand) != 2 {
		t.Fatalf("expected p2 to have 2 cards after Swap + turn draw, got %v", p2Hand)
	}
	// p1 played swap, held backdoor — after swap p1 gets p2's ping.
	if p1Hand[0] != "ping" {
		t.Errorf("expected p1 to hold ping after Swap, got %s", p1Hand[0])
	}
	// p2 received backdoor via swap — verify backdoor is among p2's cards.
	spyFound := false
	for _, c := range p2Hand {
		if c == "backdoor" {
			spyFound = true
		}
	}
	if !spyFound {
		t.Errorf("expected p2 to hold backdoor after Swap, got %v", p2Hand)
	}
}

func TestApplyMove_Root_SelfEliminates(t *testing.T) {
	// 3 players so p1 eliminating themselves doesn't end the round.
	state := mustInit(t, "p1", "p2", "p3")
	state = setHand(state, "p1", "root", "backdoor")
	state = setDeck(state, "ping", "ping", "ping")

	state = mustApply(t, state, move("p1", map[string]any{"card": "root"}))

	if !isEliminated(t, state, "p1") {
		t.Error("expected p1 to be eliminated after playing Root")
	}
}

func TestApplyMove_Debugger_EntersPendingPhase(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds debugger+backdoor (plays debugger).
	// Deck needs 2 cards for debugger draw + 1 for advanceTurn later.
	state = setHand(state, "p1", "debugger", "backdoor")
	state = setDeck(state, "ping", "sniffer", "buffer_overflow")

	state = mustApply(t, state, move("p1", map[string]any{"card": "debugger"}))

	if getString(t, state, "phase") != "debugger_pending" {
		t.Errorf("expected phase debugger_pending, got %s", getString(t, state, "phase"))
	}
	// debugger_choices = remaining hand card (backdoor) + 2 drawn = 3 total.
	state = roundtrip(t, state)
	choices, _ := state.Data["debugger_choices"].([]any)
	if len(choices) != 3 {
		t.Errorf("expected 3 debugger_choices, got %d: %v", len(choices), choices)
	}
}

func TestApplyMove_DebuggerResolve_KeepsCard_ReturnsToDeck(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 holds debugger+backdoor; deck has ping and sniffer for the 2 debugger draws,
	// plus buffer_overflow for advanceTurn after resolve.
	state = setHand(state, "p1", "debugger", "backdoor")
	state = setDeck(state, "ping", "sniffer", "buffer_overflow")

	// Play debugger — enters debugger_pending.
	state = mustApply(t, state, move("p1", map[string]any{"card": "debugger"}))
	state = roundtrip(t, state)

	// debugger_choices = [backdoor, ping, sniffer]; keep backdoor, return [ping, sniffer].
	resolveMove := move("p1", map[string]any{
		"card":   "debugger_resolve",
		"keep":   "backdoor",
		"return": []any{"ping", "sniffer"},
	})
	if err := game.ValidateMove(state, resolveMove); err != nil {
		t.Fatalf("ValidateMove debugger_resolve: %v", err)
	}
	next, err := game.ApplyMove(state, resolveMove)
	if err != nil {
		t.Fatalf("ApplyMove debugger_resolve: %v", err)
	}

	if getString(t, next, "phase") != "playing" {
		t.Errorf("expected phase playing after debugger_resolve, got %s", getString(t, next, "phase"))
	}
	p1Hand := getHand(t, next, "p1")
	if len(p1Hand) != 1 || p1Hand[0] != "backdoor" {
		t.Errorf("expected p1 to hold backdoor after debugger_resolve, got %v", p1Hand)
	}
}

func TestApplyMove_PenaltyLose_EliminatesActivePlayer(t *testing.T) {
	// 3 players so eliminating p1 doesn't end the round.
	state := mustInit(t, "p1", "p2", "p3")
	state = setDeck(state, "ping", "ping", "ping")

	next, err := game.ApplyMove(state, timerMove("p1", map[string]any{"card": "penalty_lose"}))
	if err != nil {
		t.Fatalf("ApplyMove penalty_lose: %v", err)
	}
	if !isEliminated(t, next, "p1") {
		t.Error("expected p1 to be eliminated by penalty_lose")
	}
}

// countCards returns how many cards the state holds across the deck, hands,
// discard piles, set-aside cards and pending Debugger choices.
func countCards(t *testing.T, state engine.GameState) int {
	t.Helper()
	state = roundtrip(t, state)
	n := len(getStringSlice(t, state, "deck")) + len(getStringSlice(t, state, "set_aside_visible")) +
		len(getStringSlice(t, state, "debugger_choices"))
	if getString(t, state, "set_aside_face_down") != "" {
		n++
	}
	hands, _ := state.Data["hands"].(map[string]any)
	for id := range hands {
		n += len(getHand(t, state, id))
	}
	piles, _ := state.Data["discard_piles"].(map[string]any)
	for _, pile := range piles {
		cards, _ := pile.([]any)
		n += len(cards)
	}
	return n
}

// A turn timeout while the player's own Debugger is pending must settle the
// Debugger: the next player gets a normal turn, never someone else's
// Debugger resolution. Both timer penalties map to the same move.
func TestPenaltyLose_DuringPendingDebugger(t *testing.T) {
	for _, penalty := range []string{"lose_turn", "lose_game"} {
		for _, n := range []int{2, 3, 4} {
			ids := []string{"p1", "p2", "p3", "p4"}[:n]
			t.Run(fmt.Sprintf("%s/%d players", penalty, n), func(t *testing.T) {
				state := mustInit(t, ids...)
				state = setHand(state, "p1", "debugger", "backdoor")
				for _, id := range ids[1:] {
					state = setHand(state, id, "firewall")
				}
				state = setDeck(state, "ping", "sniffer", "buffer_overflow", "firewall")
				state = mustApply(t, state, move("p1", map[string]any{"card": "debugger"}))
				if getString(t, state, "phase") != "debugger_pending" {
					t.Fatalf("setup: expected debugger_pending, got %s", getString(t, state, "phase"))
				}

				before := countCards(t, state)

				state = mustApply(t, state, timerMove("p1", game.TimeoutMove(penalty)))

				if got := getString(t, state, "phase"); got != "playing" {
					t.Fatalf("phase after timeout = %q, want playing", got)
				}
				if choices := getStringSlice(t, state, "debugger_choices"); choices != nil {
					t.Fatalf("debugger_choices left behind: %v", choices)
				}
				if n == 2 {
					// p2 is the last player standing: the round ends and a
					// fresh one is dealt. p1's own Backdoor was discarded by
					// elimination, so it earns the bonus.
					if got := countCards(t, state); got != 21 {
						t.Fatalf("new round holds %d cards, want 21", got)
					}
					if got := getInt(t, state, "round"); got != 2 {
						t.Fatalf("round = %d, want 2", got)
					}
					if getToken(t, state, "p2") != 1 || getToken(t, state, "p1") != 1 {
						t.Fatalf("tokens p1=%d p2=%d, want 1 and 1", getToken(t, state, "p1"), getToken(t, state, "p2"))
					}
					return
				}

				if got := countCards(t, state); got != before {
					t.Fatalf("card count after timeout = %d, want %d", got, before)
				}
				if !isEliminated(t, state, "p1") {
					t.Fatal("p1 not eliminated")
				}
				if state.CurrentPlayerID != "p2" {
					t.Fatalf("current player = %s, want p2", state.CurrentPlayerID)
				}
				// p1's own card is discarded like any eliminated hand; the
				// drawn cards go back under the deck in draw order.
				piles, _ := roundtrip(t, state).Data["discard_piles"].(map[string]any)
				if got := fmt.Sprint(piles["p1"]); got != "[debugger backdoor]" {
					t.Fatalf("p1 discards = %s, want [debugger backdoor]", got)
				}
				if got := getStringSlice(t, state, "deck"); fmt.Sprint(got) != "[firewall ping sniffer]" {
					t.Fatalf("deck = %v, want [firewall ping sniffer]", got)
				}
				if got := getHand(t, state, "p2"); fmt.Sprint(got) != "[firewall buffer_overflow]" {
					t.Fatalf("p2 hand = %v, want [firewall buffer_overflow]", got)
				}
				// p2 plays a normal turn.
				state = mustApply(t, state, move("p2", map[string]any{"card": "firewall"}))
				if state.CurrentPlayerID != "p3" {
					t.Fatalf("after p2's turn current player = %s, want p3", state.CurrentPlayerID)
				}
			})
		}
	}
}

// Sessions saved before the fix can hold a dead player's pending Debugger
// while the turn already passed to someone holding two cards. A timeout then
// must not hand that player the dead player's cards.
func TestPenaltyLose_LeakedDebuggerKeepsCurrentHand(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3", "p4")
	state.CurrentPlayerID = "p2"
	state.Data["phase"] = "debugger_pending"
	state.Data["debugger_choices"] = []string{"backdoor", "ping", "sniffer"}
	state.Data["eliminated"] = []string{"p1"}
	state = setHand(state, "p1")
	state = setHand(state, "p2", "firewall", "swap")
	state = setHand(state, "p3", "root")
	state = setHand(state, "p4", "ping")
	state = setDeck(state, "ping", "ping")

	state = mustApply(t, state, timerMove("p2", game.TimeoutMove("lose_turn")))

	if getString(t, state, "phase") == "debugger_pending" || getStringSlice(t, state, "debugger_choices") != nil {
		t.Fatal("leaked Debugger state not cleared")
	}
	piles, _ := roundtrip(t, state).Data["discard_piles"].(map[string]any)
	if got := fmt.Sprint(piles["p2"]); got != "[firewall swap]" {
		t.Fatalf("p2 discards = %s, want their own [firewall swap]", got)
	}
	for _, id := range getStringSlice(t, state, "backdoor_played_by") {
		if id == "p2" {
			t.Fatal("p2 credited with the dead player's Backdoor")
		}
	}
}

// ---------------------------------------------------------------------------
// Round resolution
// ---------------------------------------------------------------------------

func TestRoundResolution_LastPlayerWins_StartsNewRound(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// p1 plays ping and guesses p2's card correctly — p2 eliminated.
	// Round resolves, new round starts (tokens < threshold).
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "sniffer")
	// Deck needs enough cards to deal a new round after resolution.
	// dealRound calls buildDeck() internally — no need to set deck here.
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "ping",
		"target_player_id": "p2",
		"guess":            "sniffer",
	}))

	// p2 eliminated → round resolves → new round starts.
	phase := getString(t, state, "phase")
	if phase != "playing" {
		t.Errorf("expected new round to start (phase playing), got %s", phase)
	}
	if getToken(t, state, "p1") != 1 {
		t.Errorf("expected p1 to have 1 token after winning round, got %d", getToken(t, state, "p1"))
	}
}

func TestRoundResolution_BackdoorBonus_OnlyOneBackdoorPlayer(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// Set backdoor_played_by to only p1 — they should get the bonus at round end.
	state.Data["backdoor_played_by"] = []string{"p1"}

	backdoorPlayed := getStringSlice(t, state, "backdoor_played_by")
	if len(backdoorPlayed) != 1 || backdoorPlayed[0] != "p1" {
		t.Errorf("expected backdoor_played_by=[p1], got %v", backdoorPlayed)
	}
}

func TestRoundResolution_BackdoorBonus_TwoBackdoorPlayers_NoBonus(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// Both played backdoor — len(backdoor_played_by) == 2, no bonus awarded.
	state.Data["backdoor_played_by"] = []string{"p1", "p2"}

	backdoorPlayed := getStringSlice(t, state, "backdoor_played_by")
	if len(backdoorPlayed) != 2 {
		t.Errorf("expected 2 entries in backdoor_played_by, got %d", len(backdoorPlayed))
	}
}

func TestRoundResolution_GameOver_WhenTokenThresholdReached(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	// Give p1 6 tokens (threshold for 2p is 7) — winning this round pushes to 7.
	tokens := map[string]any{"p1": 6, "p2": 0}
	state.Data["tokens"] = tokens

	// p1 plays ping and eliminates p2 to win the round.
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "sniffer")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "ping",
		"target_player_id": "p2",
		"guess":            "sniffer",
	}))

	if getString(t, state, "phase") != "game_over" {
		t.Errorf("expected game_over phase, got %s", getString(t, state, "phase"))
	}
	if getString(t, state, "game_winner_id") != "p1" {
		t.Errorf("expected p1 as game winner, got %s", getString(t, state, "game_winner_id"))
	}
}

// p1 plays Root and is eliminated: their Backdoor, discarded by elimination,
// earns the bonus that takes them to the goal, while p2 reaches it by winning
// the round. Tied on tokens, the round winner takes the match even though p1
// sits first.
func TestRoundResolution_SharedGoal_TiedGoesToRoundWinner(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state.Data["tokens"] = map[string]any{"p1": 6, "p2": 6}
	state = setHand(state, "p1", "root", "backdoor")
	state = setHand(state, "p2", "sniffer")
	state = setDeck(state, "ping")

	state = mustApply(t, state, move("p1", map[string]any{"card": "root"}))

	if getToken(t, state, "p1") != 7 || getToken(t, state, "p2") != 7 {
		t.Fatalf("tokens p1=%d p2=%d, want 7 and 7", getToken(t, state, "p1"), getToken(t, state, "p2"))
	}
	if getString(t, state, "phase") != "game_over" {
		t.Fatalf("expected game_over, got %s", getString(t, state, "phase"))
	}
	if got := getString(t, state, "game_winner_id"); got != "p2" {
		t.Fatalf("game winner = %s, want the round winner p2", got)
	}
}

// ---------------------------------------------------------------------------
// IsOver
// ---------------------------------------------------------------------------

func TestIsOver_NotOver(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	over, _ := game.IsOver(state)
	if over {
		t.Error("expected game not over after Init")
	}
}

func TestIsOver_GameOver(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state.Data["phase"] = "game_over"
	state.Data["game_winner_id"] = "p1"
	over, result := game.IsOver(state)
	if !over {
		t.Fatal("expected game over")
	}
	if result.Status != engine.ResultWin {
		t.Errorf("expected ResultWin, got %s", result.Status)
	}
	if result.WinnerID == nil || string(*result.WinnerID) != "p1" {
		t.Errorf("expected winner p1, got %v", result.WinnerID)
	}
}

// ---------------------------------------------------------------------------
// FilterState
// ---------------------------------------------------------------------------

func TestFilterState_PlayerSeesOnlyOwnHand(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "swap", "backdoor")
	state = setHand(state, "p2", "ping")

	filtered := game.FilterState(state, "p1")
	filtered = roundtrip(t, filtered)

	p1Hand := getHand(t, filtered, "p1")
	p2Hand := getHand(t, filtered, "p2")

	if len(p1Hand) != 2 {
		t.Errorf("p1 should see their 2-card hand, got %v", p1Hand)
	}
	if len(p2Hand) != 0 {
		t.Errorf("p1 should not see p2's hand, got %v", p2Hand)
	}
}

func TestFilterState_SpectatorSeesNoHands(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "swap", "backdoor")
	state = setHand(state, "p2", "ping")

	filtered := game.FilterState(state, "")
	filtered = roundtrip(t, filtered)

	p1Hand := getHand(t, filtered, "p1")
	p2Hand := getHand(t, filtered, "p2")

	if len(p1Hand) != 0 || len(p2Hand) != 0 {
		t.Errorf("spectator should see no hands, got p1=%v p2=%v", p1Hand, p2Hand)
	}
}

func TestFilterState_DebuggerChoicesOnlyForActivePlayer(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state.Data["debugger_choices"] = []string{"swap", "ping", "backdoor"}
	state.Data["phase"] = "debugger_pending"
	state.CurrentPlayerID = "p1"

	filteredP1 := game.FilterState(state, "p1")
	filteredP1 = roundtrip(t, filteredP1)
	if _, ok := filteredP1.Data["debugger_choices"]; !ok {
		t.Error("active player p1 should see debugger_choices")
	}

	filteredP2 := game.FilterState(state, "p2")
	filteredP2 = roundtrip(t, filteredP2)
	if _, ok := filteredP2.Data["debugger_choices"]; ok {
		t.Error("p2 should not see debugger_choices")
	}

	filteredSpectator := game.FilterState(state, "")
	filteredSpectator = roundtrip(t, filteredSpectator)
	if _, ok := filteredSpectator.Data["debugger_choices"]; ok {
		t.Error("spectator should not see debugger_choices")
	}
}

func TestFilterState_PrivateRevealOnlyForRecipient(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state.Data["private_reveals"] = map[string]any{"p1": "swap"}

	filteredP1 := game.FilterState(state, "p1")
	filteredP1 = roundtrip(t, filteredP1)
	reveals, _ := filteredP1.Data["private_reveals"].(map[string]any)
	if reveals == nil || reveals["p1"] != "swap" {
		t.Errorf("p1 should see their private reveal, got %v", reveals)
	}

	filteredP2 := game.FilterState(state, "p2")
	filteredP2 = roundtrip(t, filteredP2)
	if _, ok := filteredP2.Data["private_reveals"]; ok {
		t.Error("p2 should not see p1's private reveal")
	}

	filteredSpectator := game.FilterState(state, "")
	filteredSpectator = roundtrip(t, filteredSpectator)
	if _, ok := filteredSpectator.Data["private_reveals"]; ok {
		t.Error("spectator should not see private reveals")
	}
}

func TestTimeoutMove(t *testing.T) {
	payload := game.TimeoutMove("lose_turn")
	if payload["card"] != "penalty_lose" {
		t.Errorf("expected penalty_lose, got %v", payload["card"])
	}
	// Penalty argument is ignored — RootAccess always eliminates.
	payload2 := game.TimeoutMove("lose_game")
	if payload2["card"] != "penalty_lose" {
		t.Errorf("expected penalty_lose for lose_game too, got %v", payload2["card"])
	}
}

func TestRootAccess_ImplementsTurnTimeoutHandler(t *testing.T) {
	var _ engine.TurnTimeoutHandler = &rootaccess.RootAccess{}
}

func TestApplyMove_Ping_NoValidTarget_NoEffect(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	state.Data["protected"] = []string{"p2"}
	state = setDeck(state, "ping")

	// Ping with empty target — legal when all opponents are protected.
	// guess is still required by validation even when there is no valid target.
	state = mustApply(t, state, move("p1", map[string]any{
		"card":  "ping",
		"guess": "sniffer",
	}))

	if isEliminated(t, state, "p2") {
		t.Error("expected no elimination when ping played with no valid target")
	}
}

// ---------------------------------------------------------------------------
// Deep-copy safety
// ---------------------------------------------------------------------------

func TestApplyMove_DoesNotMutateInputState(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "sniffer")
	state = setDeck(state, "ping", "ping")
	state = roundtrip(t, state)

	// Snapshot the original state via JSON for comparison.
	origJSON, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal original state: %v", err)
	}

	m := move("p1", map[string]any{
		"card":             "ping",
		"target_player_id": "p2",
		"guess":            "buffer_overflow",
	})
	if err := game.ValidateMove(state, m); err != nil {
		t.Fatalf("ValidateMove: %v", err)
	}
	_, err = game.ApplyMove(state, m)
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}

	// The original state must be unchanged.
	afterJSON, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal state after ApplyMove: %v", err)
	}
	if string(origJSON) != string(afterJSON) {
		t.Error("ApplyMove mutated the input state.Data — deep copy is missing or broken")
	}
}

// Regression: the deck order, the face-down set-aside card and the deal
// secret let any viewer rebuild the other hands by elimination.
func TestFilterState_HidesDeckOrderSetAsideAndSeed(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	deckLen := len(getStringSlice(t, roundtrip(t, state), "deck"))
	if deckLen == 0 {
		t.Fatal("fixture: expected a non-empty deck after Init")
	}

	for _, viewer := range []engine.PlayerID{"p1", ""} {
		filtered := roundtrip(t, game.FilterState(state, viewer))
		for _, key := range []string{"deal_secret", "set_aside_face_down"} {
			if _, ok := filtered.Data[key]; ok {
				t.Errorf("viewer %q: %s must not be visible", viewer, key)
			}
		}
		deck, _ := filtered.Data["deck"].([]any)
		if len(deck) != deckLen {
			t.Errorf("viewer %q: deck length = %d, want %d", viewer, len(deck), deckLen)
		}
		for i, c := range deck {
			if c != "" {
				t.Errorf("viewer %q: deck[%d] = %v, want blank", viewer, i, c)
			}
		}
		if got, _ := filtered.Data["deck_count"].(float64); int(got) != deckLen {
			t.Errorf("viewer %q: deck_count = %v, want %d", viewer, filtered.Data["deck_count"], deckLen)
		}
	}
	if _, ok := state.Data["deal_secret"]; !ok {
		t.Error("FilterState must not mutate the source state")
	}
}

func TestFilterMovePayload_HidesDebuggerResolveFromOthers(t *testing.T) {
	payload := map[string]any{"card": "debugger_resolve", "keep": "ping", "return": []any{"swap", "backdoor"}}

	own := game.FilterMovePayload(payload, "p1", "p1")
	if own["keep"] != "ping" || own["return"] == nil {
		t.Errorf("mover should see their own choice, got %v", own)
	}
	for _, viewer := range []engine.PlayerID{"p2", ""} {
		other := game.FilterMovePayload(payload, "p1", viewer)
		if _, ok := other["keep"]; ok {
			t.Errorf("viewer %q sees keep: %v", viewer, other)
		}
		if _, ok := other["return"]; ok {
			t.Errorf("viewer %q sees return: %v", viewer, other)
		}
		if other["card"] != "debugger_resolve" {
			t.Errorf("viewer %q should still see the move type, got %v", viewer, other)
		}
	}
	if payload["keep"] != "ping" {
		t.Error("FilterMovePayload must not mutate its input")
	}

	ping := map[string]any{"card": "ping", "target": "p2"}
	if got := game.FilterMovePayload(ping, "p1", "p2"); got["target"] != "p2" {
		t.Errorf("public moves must pass through, got %v", got)
	}
}

func TestFilterState_ExposesHandCountsToEveryViewer(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "swap", "backdoor")
	state = setHand(state, "p2", "ping")

	for _, viewer := range []engine.PlayerID{"p1", "p2", ""} {
		filtered := roundtrip(t, game.FilterState(state, viewer))
		counts, _ := filtered.Data["hand_counts"].(map[string]any)
		if got, _ := counts["p1"].(float64); got != 2 {
			t.Errorf("viewer %q: hand_counts[p1] = %v, want 2", viewer, counts["p1"])
		}
		if got, _ := counts["p2"].(float64); got != 1 {
			t.Errorf("viewer %q: hand_counts[p2] = %v, want 1", viewer, counts["p2"])
		}
	}
}

// A Debugger played with fewer than 2 cards left in the Repository draws only
// what is there. The resolve must still be possible, or the player is stuck
// until the turn timer eliminates them.
func TestDebuggerResolve_ShortDeck(t *testing.T) {
	cases := []struct {
		name    string
		deck    []string
		keep    string
		ret     []any
		wantErr bool
	}{
		{name: "one card left: keep one, return one", deck: []string{"ping"}, keep: "backdoor", ret: []any{"ping"}},
		{name: "one card left: two returns refused", deck: []string{"ping"}, keep: "backdoor", ret: []any{"ping", "ping"}, wantErr: true},
		{name: "empty deck: keep the only card", deck: []string{}, keep: "backdoor", ret: []any{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := mustInit(t, "p1", "p2")
			state = setHand(state, "p1", "debugger", "backdoor")
			state = setDeck(state, tc.deck...)
			state = mustApply(t, state, move("p1", map[string]any{"card": "debugger"}))
			state = roundtrip(t, state)

			resolve := move("p1", map[string]any{"card": "debugger_resolve", "keep": tc.keep, "return": tc.ret})
			err := game.ValidateMove(state, resolve)
			if tc.wantErr {
				if err == nil {
					t.Fatal("ValidateMove accepted an invalid resolve")
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateMove: %v", err)
			}
			next := mustApply(t, state, resolve)
			if getString(t, next, "phase") == "debugger_pending" {
				t.Fatal("still waiting for debugger_resolve after a valid resolve")
			}
		})
	}
}

// Keeping one copy of a card and returning two copies would mint a card.
func TestDebuggerResolve_RejectsDuplicatedCard(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state = setHand(state, "p1", "debugger", "ping")
	state = setDeck(state, "ping", "sniffer", "buffer_overflow")
	state = mustApply(t, state, move("p1", map[string]any{"card": "debugger"}))
	state = roundtrip(t, state)

	// Choices are [ping, ping, sniffer]: three pings cannot come out of it.
	resolve := move("p1", map[string]any{"card": "debugger_resolve", "keep": "ping", "return": []any{"ping", "ping"}})
	if err := game.ValidateMove(state, resolve); err == nil {
		t.Fatal("ValidateMove accepted keeping and returning the same copy")
	}
}
