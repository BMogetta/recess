package rootaccess_test

import (
	"encoding/json"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
)

// lastPlay reads last_play from the state as a viewer would get it.
func lastPlay(t *testing.T, state engine.GameState, viewer engine.PlayerID) map[string]any {
	t.Helper()
	b, err := json.Marshal(game.FilterState(state, viewer).Data["last_play"])
	if err != nil {
		t.Fatalf("marshal last_play: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal last_play: %v", err)
	}
	return out
}

func TestApplyMove_RecordsLastPlay(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state.CurrentPlayerID = "p1"
	state = setHand(state, "p1", "sniffer", "backdoor")
	state = setHand(state, "p2", "swap")
	state = setHand(state, "p3", "ping")
	state = setDeck(state, "firewall", "reboot", "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "sniffer",
		"target_player_id": "p2",
	}))

	// The play is public: every viewer, spectators included, gets it.
	for _, viewer := range []engine.PlayerID{"", "p1", "p2", "p3"} {
		play := lastPlay(t, state, viewer)
		if play["player_id"] != "p1" || play["card"] != "sniffer" ||
			play["target_player_id"] != "p2" || play["index"] != float64(0) ||
			play["round"] != float64(1) {
			t.Fatalf("viewer %q: last_play after Sniffer = %v", viewer, play)
		}
	}

	// A card that takes no target records none, even when the payload has one.
	state = setHand(state, "p2", "firewall", "swap")
	state = mustApply(t, state, move("p2", map[string]any{
		"card":             "firewall",
		"target_player_id": "p1",
	}))
	play := lastPlay(t, state, "p3")
	if _, ok := play["target_player_id"]; ok {
		t.Errorf("Firewall recorded a target: %v", play)
	}
	if play["index"] != float64(1) || play["player_id"] != "p2" {
		t.Errorf("last_play after Firewall = %v, want index 1 by p2", play)
	}
}

func TestApplyMove_PingGuessIsPublic(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state.CurrentPlayerID = "p1"
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "swap")
	state = setHand(state, "p3", "root")
	state = setDeck(state, "firewall", "reboot", "ping")

	state = mustApply(t, state, move("p1", map[string]any{
		"card":             "ping",
		"target_player_id": "p2",
		"guess":            "firewall",
	}))
	for _, viewer := range []engine.PlayerID{"", "p1", "p2", "p3"} {
		if got := lastPlay(t, state, viewer)["guess"]; got != "firewall" {
			t.Errorf("viewer %q: guess = %v, want firewall", viewer, got)
		}
	}
}

func TestApplyMove_PingWithoutTargetNamesNoCard(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state.CurrentPlayerID = "p1"
	state = setHand(state, "p1", "ping", "backdoor")
	state = setHand(state, "p2", "swap")
	state = setDeck(state, "firewall", "reboot")
	state.Data["protected"] = []string{"p2"}

	state = mustApply(t, state, move("p1", map[string]any{"card": "ping", "guess": "swap"}))
	if got, ok := lastPlay(t, state, "p2")["guess"]; ok {
		t.Errorf("a Ping with no target recorded guess %v", got)
	}
}

func TestApplyMove_RebootRecordsSelfTarget(t *testing.T) {
	state := mustInit(t, "p1", "p2")
	state.CurrentPlayerID = "p1"
	state = setHand(state, "p1", "reboot", "backdoor")
	state = setHand(state, "p2", "swap")
	state = setDeck(state, "ping", "firewall")

	state = mustApply(t, state, move("p1", map[string]any{"card": "reboot"}))
	if got := lastPlay(t, state, "p2")["target_player_id"]; got != "p1" {
		t.Errorf("Reboot with no target should record the player, got %v", got)
	}
}
