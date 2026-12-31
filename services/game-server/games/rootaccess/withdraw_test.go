package rootaccess_test

import (
	"slices"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
)

var _ engine.Withdrawer = game

func mustWithdraw(t *testing.T, state engine.GameState, playerID string) engine.GameState {
	t.Helper()
	next, err := game.Withdraw(roundtrip(t, state), engine.PlayerID(playerID))
	if err != nil {
		t.Fatalf("Withdraw(%s): %v", playerID, err)
	}
	return next
}

// A bystander leaves: the round goes on with the same player on the move,
// and the leaver is out of the seat order with their hand face-up.
func TestWithdraw_BystanderLeavesRoundGoesOn(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state = setHand(state, "p1", "firewall", "ping")
	state = setHand(state, "p2", "sniffer")
	state = setHand(state, "p3", "backdoor")

	state = mustWithdraw(t, state, "p2")

	if got := getStringSlice(t, state, "players"); !slices.Equal(got, []string{"p1", "p3"}) {
		t.Fatalf("players = %v, want [p1 p3]", got)
	}
	if state.CurrentPlayerID != "p1" {
		t.Errorf("current player = %s, want p1", state.CurrentPlayerID)
	}
	if hand := getHand(t, state, "p2"); len(hand) != 0 {
		t.Errorf("leaver hand = %v, want empty", hand)
	}
	piles, _ := roundtrip(t, state).Data["discard_piles"].(map[string]any)
	if pile, _ := piles["p2"].([]any); len(pile) != 1 || pile[0] != "sniffer" {
		t.Errorf("leaver discard pile = %v, want [sniffer]", piles["p2"])
	}
	if isEliminated(t, state, "p2") {
		t.Error("leaver still listed as eliminated in the round")
	}
	if over, _ := game.IsOver(state); over {
		t.Error("game over with two players left")
	}
}

// The player on the move leaves: the turn passes to the next seat, who
// draws their turn card.
func TestWithdraw_CurrentPlayerLeavesTurnPasses(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state = setHand(state, "p1", "firewall", "ping")
	state = setHand(state, "p2", "sniffer")
	state = setHand(state, "p3", "backdoor")
	state = setDeck(state, "swap", "root")

	state = mustWithdraw(t, state, "p1")

	if state.CurrentPlayerID != "p2" {
		t.Fatalf("current player = %s, want p2", state.CurrentPlayerID)
	}
	if hand := getHand(t, state, "p2"); !slices.Equal(hand, []string{"sniffer", "swap"}) {
		t.Errorf("p2 hand = %v, want [sniffer swap]", hand)
	}
}

// The leaver was the last opponent still in the round: the round resolves
// for the remaining active player, and the match goes on.
func TestWithdraw_LastOpponentInRoundResolvesRound(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state = setHand(state, "p1", "firewall", "ping")
	state = setHand(state, "p2", "sniffer")
	state.Data["eliminated"] = []string{"p3"}

	state = mustWithdraw(t, state, "p2")

	if got := getToken(t, state, "p1"); got != 1 {
		t.Errorf("p1 tokens = %d, want 1 (round won)", got)
	}
	if got := getInt(t, state, "round"); got != 2 {
		t.Errorf("round = %d, want 2", got)
	}
	if over, _ := game.IsOver(state); over {
		t.Error("game over with two players left in the match")
	}
}

// Down to one player: the match ends and they win it.
func TestWithdraw_LastPlayerLeftWins(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state = mustWithdraw(t, state, "p2")
	state = mustWithdraw(t, state, "p1")

	over, res := game.IsOver(state)
	if !over || res.Status != engine.ResultWin || res.WinnerID == nil || *res.WinnerID != "p3" {
		t.Fatalf("IsOver = %v %+v, want p3 to win", over, res)
	}
}

// A withdrawn player's Backdoor no longer cancels another player's bonus.
func TestWithdraw_LeaverDropsOutOfBackdoorBonus(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	state = setHand(state, "p2", "backdoor")
	state.Data["backdoor_played_by"] = []string{"p3"}

	state = mustWithdraw(t, state, "p2")

	if got := getStringSlice(t, state, "backdoor_played_by"); !slices.Equal(got, []string{"p3"}) {
		t.Errorf("backdoor_played_by = %v, want [p3]", got)
	}
}

func TestWithdraw_RejectsUnknownPlayerAndFinishedMatch(t *testing.T) {
	state := mustInit(t, "p1", "p2", "p3")
	if _, err := game.Withdraw(state, "nobody"); err == nil {
		t.Error("expected an error for a player not in the match")
	}
	state = mustWithdraw(t, state, "p2")
	if _, err := game.Withdraw(roundtrip(t, state), "p2"); err == nil {
		t.Error("expected an error for a player who already left")
	}
	state = mustWithdraw(t, state, "p3")
	if _, err := game.Withdraw(roundtrip(t, state), "p1"); err == nil {
		t.Error("expected an error once the match is over")
	}
}
