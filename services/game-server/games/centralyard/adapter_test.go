package centralyard

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

var zeroProfile = bot.PersonalityProfile{}

func toBotState(st engine.GameState) bot.BotGameState { return bot.NewBotState(st) }

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// midGameStates plays random legal moves and returns a state per turn.
func midGameStates(t *testing.T, seed int64, turns int) []engine.GameState {
	t.Helper()
	a := newSeededAdapter(zeroProfile, seed)
	st := mustNewMatch(t, ModeStandard, seed)
	out := []engine.GameState{st}
	for i := 0; i < turns; i++ {
		if over, _ := game.IsOver(st); over {
			break
		}
		moves := a.ValidMoves(toBotState(st))
		payload, _ := moves[a.intn(len(moves))].Payload()
		st = mustApply(t, st, string(st.CurrentPlayerID), payload)
		out = append(out, st)
	}
	return out
}

func TestAdapter_Registered(t *testing.T) {
	if _, err := botadapter.New(gameID); err != nil {
		t.Fatalf("New: %v", err)
	}
	ad, err := botadapter.NewWithProfile(gameID, bot.Profiles["hard"])
	if err != nil {
		t.Fatalf("NewWithProfile: %v", err)
	}
	if ad.(*Adapter).personality.Name != "hard" {
		t.Error("profile not passed through")
	}
}

func TestAdapter_ValidMovesAreLegalUniqueAndViewIndependent(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 1)
	for seed := int64(0); seed < 8; seed++ {
		for _, st := range midGameStates(t, seed, 60) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			full := a.ValidMoves(toBotState(st))
			if len(full) == 0 {
				t.Fatalf("no moves in a live state")
			}
			seen := map[bot.BotMove]bool{}
			exchanges := 0
			for _, m := range full {
				if seen[m] {
					t.Fatalf("duplicate move %s", m)
				}
				seen[m] = true
				payload, err := m.Payload()
				if err != nil {
					t.Fatalf("move %s is not JSON: %v", m, err)
				}
				if err := game.ValidateMove(st, mv(string(st.CurrentPlayerID), payload)); err != nil {
					t.Fatalf("illegal move %s: %v", m, err)
				}
				if strings.Contains(string(m), ActionExchange) {
					exchanges++
				}
			}
			if exchanges > maxExchanges {
				t.Fatalf("%d exchanges, cap is %d", exchanges, maxExchanges)
			}
			// The bot-runner sees the filtered state: same moves.
			filtered := game.FilterState(st, st.CurrentPlayerID)
			if got := a.ValidMoves(toBotState(roundtrip(t, filtered))); !reflect.DeepEqual(got, full) {
				t.Fatalf("filtered view gives different moves:\n%v\n%v", got, full)
			}
		}
	}
}

func TestAdapter_ValidMovesCoverTakesSellsAndGuards(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, GoodTea, GoodPhone, GoodCigs)
	tb.Hands[0] = hand(GoodPhone, GoodPhone, GoodPhone, GoodCigs, GoodClothes)
	tb.Favors[0] = 2
	st := stateWith(t, tb, scenario{})
	moves := newSeededAdapter(zeroProfile, 1).ValidMoves(toBotState(st))
	want := []bot.BotMove{
		`{"action":"take_guards"}`,
		`{"action":"take_good","slot":1}`, // one representative for the two teas
		`{"action":"take_good","slot":3}`,
		`{"action":"take_good","slot":4}`,
		sellMove(GoodPhone, 2), sellMove(GoodPhone, 3),
		sellMove(GoodClothes, 1), sellMove(GoodCigs, 1),
	}
	for i, w := range want {
		if moves[i] != w {
			t.Fatalf("move %d = %s, want %s (all: %v)", i, moves[i], w, moves)
		}
	}
	for _, m := range moves[len(want):] {
		if !strings.Contains(string(m), ActionExchange) {
			t.Fatalf("unexpected extra move %s", m)
		}
	}
	if len(moves) == len(want) {
		t.Fatal("no exchanges offered")
	}
}

func TestAdapter_ExchangePruningKeepsSetBuildingSwaps(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(GoodPhone, GoodPhone, GoodPills, GoodTea, GoodCigs)
	tb.Hands[0] = hand(GoodPhone, GoodCigs, GoodClothes, GoodTea)
	tb.Favors[0] = 3
	cands := exchangeCandidates(&tb, 0)
	if len(cands) == 0 || len(cands) > maxExchanges {
		t.Fatalf("%d candidates", len(cands))
	}
	// The best swap takes both phones (we already hold one) and pays with
	// Guards rather than with goods that build a set.
	best := string(cands[0].move)
	if !strings.Contains(best, `"take_slots":[0,1`) || !strings.Contains(best, "UTIL_GUARD") {
		t.Errorf("best exchange = %s", best)
	}
	for _, c := range cands {
		if strings.Contains(string(c.move), `"GOOD_PHONE"`) && strings.Contains(string(c.move), `"take_slots":[0`) {
			t.Errorf("candidate gives a phone while taking one: %s", c.move)
		}
	}
	for i := 1; i < len(cands); i++ {
		if cands[i].gain > cands[i-1].gain {
			t.Fatal("candidates not sorted by gain")
		}
	}
}

func TestAdapter_DeterminizeKeepsObserverViewAndConservesCards(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 5)
	for seed := int64(0); seed < 6; seed++ {
		for _, st := range midGameStates(t, seed, 50) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			obs := st.CurrentPlayerID
			o := seatOf([]string{alice, bob}, string(obs))
			truth := tableOf(t, st)
			det := a.Determinize(toBotState(st), obs).(*simState)
			d := det.t
			if d.Hands[o] != truth.Hands[o] || d.Market != truth.Market || d.Favors != truth.Favors || d.Known != truth.Known {
				t.Fatal("determinization changed public or observer information")
			}
			if !reflect.DeepEqual(d.Discard, truth.Discard) || d.GoodsLeft != truth.GoodsLeft {
				t.Fatal("determinization changed discard or stacks")
			}
			if d.handSize(1-o) != truth.handSize(1-o) || len(d.Deck) != len(truth.Deck) {
				t.Fatalf("opp hand %d/%d deck %d/%d", d.handSize(1-o), truth.handSize(1-o), len(d.Deck), len(truth.Deck))
			}
			for g := 0; g < numGoods; g++ {
				if d.Hands[1-o][g] < truth.Known[1-o][g] {
					t.Fatal("known opponent cards missing from the sampled hand")
				}
			}
			assertConservation(t, &d)
			for tier := 0; tier < numTiers; tier++ {
				var got []int8
				got = append(got, d.Bonus[tier]...)
				for p := 0; p < 2; p++ {
					for _, b := range d.EarnedBonus[p] {
						if int(b.Tier) == tier {
							got = append(got, b.Value)
						}
					}
				}
				if len(got) != len(bonusTokenValues[tier]) || sumInt8(got) != sumInt8(bonusTokenValues[tier]) {
					t.Fatalf("tier %d values %v do not come from the tier pool", tier, got)
				}
				if len(d.Bonus[tier]) != len(truth.Bonus[tier]) {
					t.Fatalf("tier %d stack size changed", tier)
				}
			}
		}
	}
}

// The determinization must not peek: the full state and the observer's
// filtered state must give identical samples for the same RNG seed.
func TestAdapter_DeterminizeIgnoresHiddenInformation(t *testing.T) {
	for _, st := range midGameStates(t, 3, 40)[1:] {
		obs := st.CurrentPlayerID
		fromFull := newSeededAdapter(zeroProfile, 77).Determinize(toBotState(st), obs)
		filtered := roundtrip(t, game.FilterState(st, obs))
		fromFiltered := newSeededAdapter(zeroProfile, 77).Determinize(toBotState(filtered), obs)
		if !reflect.DeepEqual(fromFull, fromFiltered) {
			t.Fatal("determinization differs between full and filtered state")
		}
	}
}

func TestAdapter_DoesNotMutateInput(t *testing.T) {
	a := newSeededAdapter(bot.Profiles["medium"], 9)
	for _, st := range midGameStates(t, 4, 30) {
		if over, _ := game.IsOver(st); over {
			continue
		}
		bs := toBotState(st)
		before := jsonOf(t, bs.EngineState())
		moves := a.ValidMoves(bs)
		a.ApplyMove(bs, moves[0])
		det := a.Determinize(bs, st.CurrentPlayerID)
		a.RolloutPolicy(bs, moves)
		if jsonOf(t, bs.EngineState()) != before {
			t.Fatal("engine-backed input mutated")
		}
		ss := det.(*simState)
		snap := ss.Clone().(*simState)
		dm := a.ValidMoves(det)
		for _, m := range dm {
			a.ApplyMove(det, m)
		}
		a.Determinize(det, st.CurrentPlayerID)
		a.RolloutPolicy(det, dm)
		if !reflect.DeepEqual(normalize(ss.t), normalize(snap.t)) || ss.current != snap.current || ss.plies != snap.plies || ss.over != snap.over {
			t.Fatal("simulation input mutated")
		}
	}
}

// The adapter's fast path must agree with the engine for every move.
func TestAdapter_ApplyMoveMatchesEngine(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 2)
	for _, st := range midGameStates(t, 6, 80) {
		if over, _ := game.IsOver(st); over {
			continue
		}
		// Use the full state as the "determinization" so both sides agree.
		v, _ := readView(st)
		ss := v.sim
		ss.t = tableOf(t, st)
		for _, m := range a.ValidMoves(&ss) {
			payload, _ := m.Payload()
			engineNext, err := game.ApplyMove(st, mv(string(st.CurrentPlayerID), payload))
			if err != nil {
				t.Fatalf("engine rejected %s: %v", m, err)
			}
			simNext := a.ApplyMove(&ss, m).(*simState)
			if wireOf(t, engineNext).Round != wireOf(t, st).Round || wireOf(t, engineNext).Phase == phaseGameOver {
				if !simNext.over {
					t.Fatalf("engine ended the round on %s but the simulation did not", m)
				}
				continue
			}
			if simNext.over {
				t.Fatalf("simulation ended the round on %s but the engine did not", m)
			}
			got, want := simNext.t, tableOf(t, engineNext)
			if !reflect.DeepEqual(normalize(got), normalize(want)) {
				t.Fatalf("move %s: simulation and engine diverge", m)
			}
			if string(engineNext.CurrentPlayerID) != simNext.players[simNext.current] {
				t.Fatalf("move %s: next player differs", m)
			}
		}
	}
}

// normalize replaces nil slices with empty ones so DeepEqual compares content.
func normalize(t table) table {
	c := t.clone()
	if c.Deck == nil {
		c.Deck = []Card{}
	}
	if c.Discard == nil {
		c.Discard = []Card{}
	}
	for i := range c.Bonus {
		if c.Bonus[i] == nil {
			c.Bonus[i] = []int8{}
		}
	}
	for p := 0; p < 2; p++ {
		if c.EarnedGoods[p] == nil {
			c.EarnedGoods[p] = []goodsToken{}
		}
		if c.EarnedBonus[p] == nil {
			c.EarnedBonus[p] = []bonusToken{}
		}
	}
	return c
}

func TestAdapter_TerminalAndResult(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 1)
	st := endRoundState(t, scenario{}, false, false)
	v, _ := readView(st)
	ss := v.sim
	ss.t = tableOf(t, st)
	if a.IsTerminal(&ss) {
		t.Fatal("live round reported terminal")
	}
	end := a.ApplyMove(&ss, sellMove(GoodCigs, 1))
	if !a.IsTerminal(end) {
		t.Fatal("round end not terminal for the simulation")
	}
	if r := a.Result(end, alice); r < 0.9 {
		t.Errorf("winner result = %v", r)
	}
	if r := a.Result(end, bob); r > 0.1 {
		t.Errorf("loser result = %v", r)
	}

	over := mustApply(t, mustNewMatch(t, ModeStandard, 1), alice, game.TimeoutMove(penaltyLoseGame))
	if !a.IsTerminal(toBotState(over)) || a.Result(toBotState(over), bob) != 1 || a.Result(toBotState(over), alice) != 0 {
		t.Error("engine game over not handled")
	}
	if a.ValidMoves(toBotState(over)) != nil {
		t.Error("moves offered after game over")
	}
}

func TestAdapter_IllegalTreeMoveFallsBackToALegalMove(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 1)
	st := mustNewMatch(t, ModeStandard, 2)
	det := a.Determinize(toBotState(st), alice)
	next := a.ApplyMove(det, sellMove(GoodPhone, 5)).(*simState)
	if next.current != 1 || next.plies != 1 {
		t.Fatalf("fallback did not advance the simulation: %+v", next)
	}
}

func TestAdapter_SearchReturnsLegalMove(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 12)
	filtered := roundtrip(t, game.FilterState(st, alice))
	for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
		profile := bot.Profiles[name]
		cfg := bot.BotConfig{Iterations: 50, ExplorationC: profile.ExplorationC, Personality: profile}
		m, err := mcts.Search(context.Background(), toBotState(filtered), alice, NewAdapterWithProfile(profile), cfg)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		payload, _ := m.Payload()
		if err := game.ValidateMove(st, mv(alice, payload)); err != nil {
			t.Fatalf("%s chose an illegal move %s: %v", name, m, err)
		}
	}
}

// TestAdapter_SearchFitsTimeBudget runs each profile's full iteration count
// on a mid-round position and checks it finishes within the default
// MaxThinkTime (2s), so the deadline never truncates the search in practice.
func TestAdapter_SearchFitsTimeBudget(t *testing.T) {
	if !arena.Full() {
		t.Skip("wall-clock check, depends on the machine: set " + arena.FullTestsEnv + "=1")
	}
	st := midGameStates(t, 21, 14)[14]
	filtered := roundtrip(t, game.FilterState(st, st.CurrentPlayerID))
	budget := bot.DefaultConfig().MaxThinkTime
	for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
		profile := bot.Profiles[name]
		cfg := bot.BotConfig{Iterations: profile.Iterations, ExplorationC: profile.ExplorationC, Personality: profile}
		start := time.Now()
		if _, err := mcts.Search(context.Background(), toBotState(filtered), st.CurrentPlayerID, NewAdapterWithProfile(profile), cfg); err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(start)
		t.Logf("%s: %d iterations in %v", name, profile.Iterations, elapsed)
		if elapsed > budget {
			t.Errorf("%s took %v, budget %v", name, elapsed, budget)
		}
	}
}

func benchmarkSearch(b *testing.B, name string) {
	t := &testing.T{}
	st := midGameStates(t, 21, 14)[14]
	filtered := game.FilterState(st, st.CurrentPlayerID)
	raw, _ := json.Marshal(filtered)
	var root engine.GameState
	_ = json.Unmarshal(raw, &root)
	profile := bot.Profiles[name]
	cfg := bot.BotConfig{Iterations: profile.Iterations, Determinizations: profile.Determinizations, ExplorationC: profile.ExplorationC, Personality: profile}
	a := NewAdapterWithProfile(profile)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mcts.Search(context.Background(), toBotState(root), st.CurrentPlayerID, a, cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearchEasy(b *testing.B)   { benchmarkSearch(b, "easy") }
func BenchmarkSearchMedium(b *testing.B) { benchmarkSearch(b, "medium") }
func BenchmarkSearchHard(b *testing.B)   { benchmarkSearch(b, "hard") }

// TestAdapter_BotBeatsRandomPlayer plays Quick Matches between an MCTS bot
// (easy profile iterations) and a uniformly random player, alternating
// seats, with fixed seeds. The bot must win the large majority.
func TestAdapter_BotBeatsRandomPlayer(t *testing.T) {
	games := 24
	profile := bot.Profiles["easy"]
	botAdapter := newSeededAdapter(profile, 1234)
	randomAdapter := newSeededAdapter(zeroProfile, 4321)
	cfg := bot.BotConfig{Iterations: profile.Iterations, ExplorationC: profile.ExplorationC, Personality: profile}
	if arena.Light() {
		// The race detector slows the search tenfold; a lighter bot keeps
		// the check meaningful without dominating CI.
		games, cfg.Iterations = 4, 20
	}

	botWins, draws := 0, 0
	for g := 0; g < games; g++ {
		botID := []string{alice, bob}[g%2]
		st := mustNewMatch(t, ModeQuick, int64(1000+g))
		for turn := 0; ; turn++ {
			if over, _ := game.IsOver(st); over {
				break
			}
			if turn > 500 {
				t.Fatalf("game %d did not finish", g)
			}
			cur := string(st.CurrentPlayerID)
			var m bot.BotMove
			if cur == botID {
				view := roundtrip(t, game.FilterState(st, st.CurrentPlayerID))
				var err error
				m, err = mcts.Search(context.Background(), toBotState(view), st.CurrentPlayerID, botAdapter, cfg)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				moves := randomAdapter.ValidMoves(toBotState(st))
				m = moves[randomAdapter.intn(len(moves))]
			}
			payload, _ := m.Payload()
			st = mustApply(t, st, cur, payload)
		}
		_, res := game.IsOver(st)
		switch {
		case res.Status == engine.ResultDraw:
			draws++
		case string(*res.WinnerID) == botID:
			botWins++
		}
	}
	t.Logf("bot won %d/%d (draws %d)", botWins, games, draws)
	if botWins*100 < games*80 {
		t.Errorf("bot won %d/%d, want at least 80%%", botWins, games)
	}
}

func sumInt8(vs []int8) int {
	n := 0
	for _, v := range vs {
		n += int(v)
	}
	return n
}

func TestAdapter_ParallelSearchesShareNothing(t *testing.T) {
	adapter := NewAdapterWithProfile(bot.Profiles["hard"])
	full := midGameStates(t, 7, 6)[5]
	cfg, n := bot.BotConfig{Iterations: 300, Determinizations: 10, ExplorationC: 1.0}, 8
	if arena.Light() {
		cfg.Iterations, n = 60, 4
	}
	t.Run("full state", func(t *testing.T) { arena.CheckParallelSearch(t, adapter, full, n, cfg) })
	filtered := game.FilterState(full, full.CurrentPlayerID)
	t.Run("filtered state", func(t *testing.T) { arena.CheckParallelSearch(t, adapter, filtered, n, cfg) })
}
