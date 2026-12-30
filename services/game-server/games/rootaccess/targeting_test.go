package rootaccess

import (
	"math/rand"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

func targetingState(t *testing.T, card string, protected []string) engine.GameState {
	t.Helper()
	g := &RootAccess{}
	st, err := g.Init([]engine.Player{{ID: "p1"}, {ID: "p2"}, {ID: "p3"}})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	st.Data["hands"] = map[string]any{"p1": []string{card, "backdoor"}, "p2": []string{"root"}, "p3": []string{"encrypted_key"}}
	st.Data["deck"] = []string{"ping", "ping", "ping"}
	st.Data["protected"] = protected
	return st
}

// A targeted card must name an opponent while one can be targeted.
func TestValidateMove_UntargetedRejectedWhenTargetExists(t *testing.T) {
	g := &RootAccess{}
	for _, card := range []string{"ping", "sniffer", "buffer_overflow", "swap"} {
		// p3 is protected, p2 is still a valid target.
		st := targetingState(t, card, []string{"p3"})
		err := g.ValidateMove(st, engine.Move{PlayerID: "p1", Payload: map[string]any{"card": card}})
		if err == nil {
			t.Errorf("%s with no target accepted while p2 is targetable", card)
		}
	}
}

// With every opponent protected or eliminated, the card is played with no
// target and changes nothing but the discard pile.
func TestApplyMove_UntargetedAllowedWhenNoTarget(t *testing.T) {
	g := &RootAccess{}
	for _, card := range []string{"ping", "sniffer", "buffer_overflow", "swap"} {
		st := targetingState(t, card, []string{"p3"})
		st.Data["eliminated"] = []string{"p2"}
		m := engine.Move{PlayerID: "p1", Payload: map[string]any{"card": card}}
		if err := g.ValidateMove(st, m); err != nil {
			t.Fatalf("%s with no valid target rejected: %v", card, err)
		}
		next, err := g.ApplyMove(st, m)
		if err != nil {
			t.Fatalf("ApplyMove %s: %v", card, err)
		}
		hands := getHands(next.Data)
		if got := hands["p1"]; len(got) != 1 || got[0] != "backdoor" {
			t.Errorf("%s: p1 hand = %v, want [backdoor]", card, got)
		}
		if got := hands["p3"]; len(got) != 2 || got[0] != "encrypted_key" {
			t.Errorf("%s: p3 hand = %v, want encrypted_key plus the turn draw", card, got)
		}
		if _, ok := next.Data["private_reveals"]; ok {
			t.Errorf("%s: a no-target play revealed a card", card)
		}
		if elim := getStringSlice(next.Data, "eliminated"); len(elim) != 1 {
			t.Errorf("%s: eliminated = %v, want only p2", card, elim)
		}
	}
}

// Every move the bot adapter proposes passes the engine's validation,
// across random games with Firewalls and eliminations in play.
func TestValidMoves_AreAllLegal(t *testing.T) {
	g := &RootAccess{}
	a := New()
	rng := rand.New(rand.NewSource(7))
	for _, n := range []int{2, 3, 4, 5} {
		pl := make([]engine.Player, n)
		for i := range pl {
			pl[i] = engine.Player{ID: engine.PlayerID(string(rune('a' + i)))}
		}
		st, err := g.Init(pl)
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		for step := 0; step < 600; step++ {
			if over, _ := g.IsOver(st); over {
				break
			}
			// The bot sees the filtered state, like a player.
			moves := a.ValidMoves(bot.NewBotState(g.FilterState(st, st.CurrentPlayerID)))
			if len(moves) == 0 {
				t.Fatalf("no moves at step %d", step)
			}
			for _, m := range moves {
				p, err := a.payload(m)
				if err != nil {
					t.Fatalf("decode %s: %v", m, err)
				}
				if err := g.ValidateMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: p}); err != nil {
					t.Fatalf("bot proposed illegal move %s: %v", m, err)
				}
			}
			p, _ := a.payload(moves[rng.Intn(len(moves))])
			st, err = g.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: p})
			if err != nil {
				t.Fatalf("ApplyMove: %v", err)
			}
		}
	}
}
