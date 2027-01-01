package bureaucracy

import (
	"maps"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// playOut plays a bot-only game from st and returns the final state and the
// number of moves.
func playOut(t *testing.T, st engine.GameState, seed int64) (engine.GameState, int) {
	t.Helper()
	bots := map[engine.PlayerID]*Adapter{}
	w := wireOf(t, st)
	for i, id := range w.Players {
		p := bot.PersonalityProfile{Aggressiveness: float64(i%3) / 2, RiskAversion: float64((i+1)%3) / 2}
		bots[engine.PlayerID(id)] = newSeededAdapter(p, seed+int64(i))
	}
	for moves := 0; moves < 2000; moves++ {
		if over, _ := game.IsOver(st); over {
			return st, moves
		}
		a := bots[st.CurrentPlayerID]
		m, err := a.Decide(bot.NewBotState(st), st.CurrentPlayerID)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(a.ValidMoves(bot.NewBotState(st)), m) {
			t.Fatalf("decided %s, which ValidMoves does not list", m)
		}
		payload, _ := m.Payload()
		st = mustApply(t, st, st.CurrentPlayerID, payload)
	}
	t.Fatal("the game did not end in 2000 moves")
	return st, 0
}

// TestDeterminize_ClampsOutOfRangeCounts feeds a view whose counts the game
// cannot produce: every sample stays within the cards left to deal.
func TestDeterminize_ClampsOutOfRangeCounts(t *testing.T) {
	a := newSeededAdapter(bot.PersonalityProfile{}, 1)
	for _, n := range []int{-1, 1 << 40} {
		st := table([][]int{{0, 1}, {8}, {16}}, nil, 0)
		st.Data["hand_counts"].(map[string]any)[string(pid(1))] = float64(n)
		st.Data["removed_count"] = float64(n)
		d := wireOf(t, a.Determinize(bot.NewBotState(st), pid(0)).EngineState())
		if len(d.Hands[string(pid(1))]) > deckSize || len(d.Removed) > deckSize {
			t.Fatalf("count %d: sampled %d and %d cards", n, len(d.Hands[string(pid(1))]), len(d.Removed))
		}
	}
}

func TestBots_PlayEveryTableSizeToTheEnd(t *testing.T) {
	games := arena.Sized(20, 4)
	for n := 2; n <= 6; n++ {
		reasons := map[string]int{}
		for s := 0; s < games; s++ {
			st, err := newSeededGame(players(n), int64(100*n+s))
			if err != nil {
				t.Fatal(err)
			}
			end, _ := playOut(t, st, int64(s))
			w := wireOf(t, end)
			if w.LoserID == "" || !slices.Contains(w.Players, w.LoserID) {
				t.Fatalf("%d players: game ended without a seated loser: %+v", n, w)
			}
			reasons[w.EndReason]++
			over, res := game.IsOver(end)
			if !over || res.LoserID == nil || (n == 2) != (res.WinnerID != nil) {
				t.Errorf("%d players: IsOver = %v %+v", n, over, res)
			}
		}
		t.Logf("%d players: end reasons %v", n, reasons)
	}
}

// The bot decides on its filtered view: handing it the full state or the
// view gives the same move for the same random stream.
func TestBots_NeverUseHiddenCards(t *testing.T) {
	for n := 2; n <= 6; n += 2 {
		st, _ := newSeededGame(players(n), int64(n))
		driver := newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.5, RiskAversion: 0.5}, 9)
		for step := 0; step < 60; step++ {
			if over, _ := game.IsOver(st); over {
				break
			}
			p := st.CurrentPlayerID
			full, _ := newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.5, RiskAversion: 0.5}, int64(step)).Decide(bot.NewBotState(st), p)
			view, _ := newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.5, RiskAversion: 0.5}, int64(step)).Decide(bot.NewBotState(game.FilterState(st, p)), p)
			if full != view {
				t.Fatalf("step %d: %s on the full state, %s on the view", step, full, view)
			}
			m, _ := driver.Decide(bot.NewBotState(st), p)
			payload, _ := m.Payload()
			st = mustApply(t, st, p, payload)
		}
	}
}

// The policy should lose clearly less than half of its two-player games
// against a player that picks uniformly among the legal moves.
func TestBots_BeatRandomPlay(t *testing.T) {
	games := arena.Sized(200, 60)
	policy := newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.5, RiskAversion: 0.5}, 1)
	rng := rand.New(rand.NewSource(2))
	losses := 0
	for g := 0; g < games; g++ {
		st, _ := newSeededGame(players(2), int64(g))
		smart := pid(g % 2)
		for {
			if over, _ := game.IsOver(st); over {
				break
			}
			var m bot.BotMove
			if st.CurrentPlayerID == smart {
				m, _ = policy.Decide(bot.NewBotState(st), smart)
			} else {
				moves := policy.ValidMoves(bot.NewBotState(st))
				m = moves[rng.Intn(len(moves))]
			}
			payload, _ := m.Payload()
			st = mustApply(t, st, st.CurrentPlayerID, payload)
		}
		if wireOf(t, st).LoserID == string(smart) {
			losses++
		}
	}
	t.Logf("policy lost %d of %d games against random play", losses, games)
	if float64(losses) > 0.4*float64(games) {
		t.Errorf("policy lost %d of %d games against random play", losses, games)
	}
}

func TestPolicy_JudgesFalseWhenNoCopyCanBeLeft(t *testing.T) {
	// Every Subpoena is in a tray or in p1's hand: a Subpoena declaration
	// must be false.
	st := table(
		[][]int{{cid(tax, 0), cid(tax, 1)}, {cid(subpoena, 6), cid(subpoena, 7)}, {cid(noise, 0)}},
		[][]int{{cid(subpoena, 0), cid(subpoena, 1)}, nil, {cid(subpoena, 2), cid(subpoena, 3), cid(subpoena, 4), cid(subpoena, 5)}},
		0)
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), subpoena))
	for seed := int64(0); seed < 20; seed++ {
		m, err := newSeededAdapter(bot.PersonalityProfile{RiskAversion: 1}, seed).Decide(bot.NewBotState(st), pid(1))
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := m.Payload()
		if payload["action"] != ActionJudge || payload["verdict"] != verdictFalse {
			t.Fatalf("seed %d: %v, want a false verdict", seed, payload)
		}
	}
}

func TestPolicy_TargetsTheTrayClosestToASanction(t *testing.T) {
	st := table(
		[][]int{{cid(permit, 0)}, {cid(tax, 0)}, {cid(noise, 0)}},
		[][]int{nil, nil, {cid(permit, 1), cid(permit, 2), cid(permit, 3)}},
		0)
	for seed := int64(0); seed < 20; seed++ {
		m, _ := newSeededAdapter(bot.PersonalityProfile{}, seed).Decide(bot.NewBotState(st), pid(0))
		payload, _ := m.Payload()
		if payload["to"] != "p2" {
			t.Fatalf("seed %d: offered to %v, want p2", seed, payload["to"])
		}
	}
}

func TestPolicy_PersonalityMovesTheBluffRate(t *testing.T) {
	bluffs := func(aggr float64) int {
		n := 0
		rng := rand.New(rand.NewSource(1))
		st := styleFor(aggr, 0.5)
		for i := 0; i < 2000; i++ {
			if declaration(tax, [numTypes]int{8, 8, 8, 8, 8, 8, 8, 8}, st, rng) != "tax_audit" {
				n++
			}
		}
		return n
	}
	if calm, bold := bluffs(0), bluffs(1); calm >= bold {
		t.Errorf("bluffs: %d at aggressiveness 0, %d at 1", calm, bold)
	}
}

func TestAdapter_DeterminizeHidesAndKeepsSizes(t *testing.T) {
	st, _ := newSeededGame(players(2), 4)
	st = mustApply(t, st, pid(0), offer(wireOf(t, st).Hands["p0"][0].ID, pid(1), tax))
	a := newSeededAdapter(bot.PersonalityProfile{}, 3)
	real := wireOf(t, st)
	for i := 0; i < 5; i++ {
		d := wireOf(t, a.Determinize(bot.NewBotState(st), pid(1)).EngineState())
		if !reflect.DeepEqual(d.Hands["p1"], real.Hands["p1"]) {
			t.Fatal("the observer's own hand changed")
		}
		if len(d.Hands["p0"]) != len(real.Hands["p0"]) || len(d.Removed) != len(real.Removed) || d.Round.Card == nil {
			t.Fatalf("zone sizes changed: hand %d removed %d card %v", len(d.Hands["p0"]), len(d.Removed), d.Round.Card)
		}
		seen := map[int]bool{}
		for _, zone := range [][]wireCard{d.Hands["p0"], d.Hands["p1"], d.Removed, {*d.Round.Card}} {
			for _, c := range zone {
				if seen[c.ID] {
					t.Fatalf("card %d dealt twice", c.ID)
				}
				seen[c.ID] = true
			}
		}
		if len(seen) != deckSize {
			t.Fatalf("%d cards in the sampled world, want %d", len(seen), deckSize)
		}
	}
	// The sender saw the card: its world keeps it.
	d := wireOf(t, a.Determinize(bot.NewBotState(st), pid(0)).EngineState())
	if d.Round.Card.ID != real.Round.Card.ID {
		t.Error("the sender's world lost the card it chose")
	}
}

func TestAdapter_ResultAndMoves(t *testing.T) {
	a := NewAdapter()
	st := table([][]int{{cid(tax, 0), cid(zoning, 0)}, {cid(noise, 0)}, {cid(health, 0)}}, nil, 0)
	moves := a.ValidMoves(bot.NewBotState(st))
	// 2 distinct types x 2 opponents x 8 declarations.
	if len(moves) != 32 {
		t.Errorf("%d offers, want 32", len(moves))
	}
	st = mustApply(t, st, pid(0), offer(cid(tax, 0), pid(1), tax))
	if got := len(a.ValidMoves(bot.NewBotState(st))); got != 3 {
		t.Errorf("%d responses, want judge true, judge false and look", got)
	}
	end := table([][]int{{cid(tax, 0)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
	w := wireOf(t, end)
	w.end("p1", endSanction)
	es := bot.NewBotState(engine.GameState{CurrentPlayerID: "p1", Data: encodeWire(&w)})
	if !a.IsTerminal(es) || a.Result(es, pid(1)) != 0 || a.Result(es, pid(0)) != 1 || a.Result(es, pid(2)) != 1 {
		t.Error("the loser should score 0 and everyone else 1")
	}
}

func TestCountMove(t *testing.T) {
	st := table([][]int{{cid(tax, 0), cid(tax, 1)}, {cid(zoning, 0)}, {cid(noise, 0)}}, nil, 0)
	ev := func(before engine.GameState, payload map[string]any) (arena.MoveEvent, engine.GameState) {
		after := mustApply(t, before, before.CurrentPlayerID, payload)
		return arena.MoveEvent{Before: before, After: after, Move: engine.Move{Payload: payload}}, after
	}
	e1, st := ev(st, offer(cid(tax, 0), pid(1), zoning))
	e2, st := ev(st, look())
	e3, st := ev(st, passOn(pid(2), tax))
	e4, _ := ev(st, judge(verdictTrue))
	for i, c := range []struct {
		ev   arena.MoveEvent
		want map[string]float64
	}{
		{e1, map[string]float64{"offers": 1, "declarations": 1, "bluffs": 1}},
		{e2, map[string]float64{"responses": 1, "looks": 1}},
		{e3, map[string]float64{"declarations": 1}},
		{e4, map[string]float64{"responses": 1, "judgements": 1, "correct": 1}},
	} {
		if got := countMove(c.ev).Mover; !maps.Equal(got, c.want) {
			t.Errorf("event %d: got %v, want %v", i+1, got, c.want)
		}
	}
}
