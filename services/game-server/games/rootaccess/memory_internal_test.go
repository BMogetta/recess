package rootaccess

import (
	"math/rand"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// playedState deals seed and plays random legal moves until some card has
// been discarded, so there is history to forget.
func playedState(t *testing.T, seed int64) engine.GameState {
	t.Helper()
	g := &RootAccess{}
	st, err := g.Init([]engine.Player{{ID: "p1"}, {ID: "p2"}})
	if err != nil {
		t.Fatal(err)
	}
	st.Data["game_seed"] = int(seed)
	st = dealRound(st, getStringSlice(st.Data, "players"), "p1")
	walker := New()
	rng := rand.New(rand.NewSource(seed))
	discards := func() int {
		n := 0
		for _, pile := range getDiscardPiles(st.Data) {
			n += len(pile)
		}
		return n
	}
	for i := 0; i < 20 && discards() < 2; i++ {
		moves := walker.ValidMoves(bot.NewBotState(st))
		if len(moves) == 0 {
			break
		}
		p, err := moves[rng.Intn(len(moves))].Payload()
		if err != nil {
			t.Fatal(err)
		}
		if st, err = g.ApplyMove(st, engine.Move{PlayerID: st.CurrentPlayerID, Payload: p}); err != nil {
			t.Fatal(err)
		}
	}
	n := discards()
	if n == 0 || st.Data["phase"] != "playing" {
		t.Fatalf("seed %d: want a round in progress with discards, got phase %v and %d discards", seed, st.Data["phase"], n)
	}
	return st
}

// excess reports whether world holds more copies of some card than the deck
// has, counting hands, deck, set-aside cards and discard piles.
func excess(world engine.GameState) bool {
	limit := map[string]int{}
	for _, c := range deckComposition {
		limit[string(c)]++
	}
	got := map[string]int{}
	for _, h := range getHands(world.Data) {
		for _, c := range h {
			got[c]++
		}
	}
	for _, pile := range getDiscardPiles(world.Data) {
		for _, c := range pile {
			got[c]++
		}
	}
	for _, c := range getStringSlice(world.Data, "deck") {
		got[c]++
	}
	for _, c := range getStringSlice(world.Data, "set_aside_visible") {
		got[c]++
	}
	if c, _ := world.Data["set_aside_face_down"].(string); c != "" {
		got[c]++
	}
	for c, n := range got {
		if n > limit[c] {
			return true
		}
	}
	return false
}

// Full memory never lets a discarded card back into a hand or the deck;
// full forgetting does, and keeps every hidden zone at its real size.
func TestDeterminize_ForgettingTreatsDiscardsAsUnseen(t *testing.T) {
	st := playedState(t, 3)
	opp := engine.PlayerID("p2")
	if st.CurrentPlayerID == opp {
		opp = "p1"
	}
	wantDeck := len(getStringSlice(st.Data, "deck"))
	wantOpp := len(getHands(st.Data)[string(opp)])
	for _, c := range []struct {
		forgetting float64
		wantExcess bool
	}{{0, false}, {1, true}} {
		a := newSeeded(bot.PersonalityProfile{Forgetting: c.forgetting}, 1)
		sawExcess := false
		for i := 0; i < 200; i++ {
			w := a.Determinize(bot.NewBotState(st), st.CurrentPlayerID).EngineState()
			if got := len(getStringSlice(w.Data, "deck")); got != wantDeck {
				t.Fatalf("forgetting %v: deck has %d cards, want %d", c.forgetting, got, wantDeck)
			}
			if got := len(getHands(w.Data)[string(opp)]); got != wantOpp {
				t.Fatalf("forgetting %v: opponent holds %d cards, want %d", c.forgetting, got, wantOpp)
			}
			sawExcess = sawExcess || excess(w)
		}
		if sawExcess != c.wantExcess {
			t.Errorf("forgetting %v: a discarded card came back in some world = %v, want %v", c.forgetting, sawExcess, c.wantExcess)
		}
	}
}
