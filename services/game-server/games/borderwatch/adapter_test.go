package borderwatch

import (
	"context"
	"encoding/json"
	"github.com/recess/game-server/internal/bot/arena"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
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

// midGameStates plays random legal moves and returns every state on the way.
func midGameStates(t *testing.T, mode string, seed int64, plies int) []engine.GameState {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	st := mustNewGame(t, mode, seed)
	out := []engine.GameState{st}
	for i := 0; i < plies; i++ {
		if over, _ := game.IsOver(st); over {
			break
		}
		tb := tableOf(t, st)
		ms := allLegalMoves(&tb, int(tb.current))
		payload, _ := ms[rng.Intn(len(ms))].Payload()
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

func TestAdapter_MoveTablesRoundTrip(t *testing.T) {
	for m, act := range moves().index {
		payload, err := m.Payload()
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		parsed, err := parseAction(payload)
		if err != nil || parsed != act {
			t.Fatalf("%s: indexed action differs from parsed", m)
		}
	}
}

func TestAdapter_ValidMovesAreLegalUniqueAndViewIndependent(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 1)
	seeds := int64(8)
	if arena.Light() {
		seeds = 4
	}
	for seed := int64(0); seed < seeds; seed++ {
		mode := []string{ModeBase, ModeOrders}[seed%2]
		for _, st := range midGameStates(t, mode, seed, 120) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			full := a.ValidMoves(toBotState(st))
			if len(full) == 0 {
				t.Fatal("no moves in a live state")
			}
			seen := map[bot.BotMove]bool{}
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
			}
			if w := wireOf(t, st); w.Phase == "claim" && len(full) > maxPlays {
				t.Fatalf("%d plays, cap is %d", len(full), maxPlays)
			}
			// The bot-runner sees the filtered state: same moves.
			filtered := roundtrip(t, game.FilterState(st, st.CurrentPlayerID))
			if got := a.ValidMoves(toBotState(filtered)); !reflect.DeepEqual(got, full) {
				t.Fatalf("filtered view gives different moves:\n%v\n%v", got, full)
			}
		}
	}
}

func TestAdapter_ClaimIsOfferedAlone(t *testing.T) {
	tb := emptyTable(false)
	put(&tb, 0, 3, tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7))
	put(&tb, 1, 3, tc("SAPPHIRE", 2), tc("SAPPHIRE", 3))
	give(&tb, 0, tc("AMBER", 1))
	fillDeck(&tb)
	ms := newSeededAdapter(zeroProfile, 1).ValidMoves(toBotState(stateOf(t, tb)))
	if len(ms) != 1 || ms[0] != moves().claim[3] {
		t.Fatalf("moves %v, want only the claim", ms)
	}
}

func TestAdapter_PassWhenNothingElse(t *testing.T) {
	tb := emptyTable(false)
	ms := newSeededAdapter(zeroProfile, 1).ValidMoves(toBotState(stateOf(t, tb)))
	if len(ms) != 1 || ms[0] != moves().pass {
		t.Fatalf("moves %v, want pass", ms)
	}
}

func TestAdapter_PruningCoversOrderTargets(t *testing.T) {
	tb := emptyTable(true)
	put(&tb, 1, 2, tc("SLATE", 7), tc("SLATE", 8), tc("SLATE", 9))
	put(&tb, 0, 2, tc("AMBER", 1))
	give(&tb, 0, OrdAmbush, OrdDefector, tc("CRIMSON", 4))
	fillDeck(&tb)
	full := allLegalMoves(&tb, 0)
	ambush, defector := 0, 0
	for _, m := range full {
		switch {
		case strings.Contains(string(m), "ORD_AMBUSH"):
			ambush++
		case strings.Contains(string(m), "ORD_DEFECTOR"):
			defector++
		}
	}
	// 3 Ambush targets; Defector: 3 troops x 8 destinations.
	if ambush != 3 || defector != 24 {
		t.Fatalf("full enumeration: ambush %d defector %d", ambush, defector)
	}
	pruned := newSeededAdapter(zeroProfile, 1).ValidMoves(toBotState(stateOf(t, tb)))
	if len(pruned) > maxPlays {
		t.Fatalf("%d pruned moves", len(pruned))
	}
	perCard := map[string]int{}
	for _, m := range pruned {
		act, _ := parseMove(m)
		perCard[act.card.String()]++
	}
	for c, n := range perCard {
		if n > maxPerCard {
			t.Fatalf("%s has %d variants, cap %d", c, n, maxPerCard)
		}
	}
	if perCard["ORD_AMBUSH"] == 0 || perCard["ORD_DEFECTOR"] == 0 {
		t.Fatalf("order cards pruned away entirely: %v", pruned)
	}
}

func TestAdapter_ScoutReturnPruning(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3), tc("SLATE", 9), OrdChampion)
	fillDeck(&tb)
	st := mustApply(t, stateOf(t, tb), alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	for tableP(t, st).phase == phaseScoutDraw {
		st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "troop"})
	}
	ms := newSeededAdapter(zeroProfile, 1).ValidMoves(toBotState(st))
	if len(ms) == 0 || len(ms) > maxReturns {
		t.Fatalf("%d return moves", len(ms))
	}
	for _, m := range ms {
		payload, _ := m.Payload()
		if err := game.ValidateMove(st, mv(alice, payload)); err != nil {
			t.Fatalf("illegal return %s: %v", m, err)
		}
	}
}

func TestAdapter_DeterminizeKeepsObserverViewAndConservesCards(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 5)
	for seed := int64(0); seed < 6; seed++ {
		mode := []string{ModeBase, ModeOrders}[seed%2]
		for _, st := range midGameStates(t, mode, seed, 100) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			obs := st.CurrentPlayerID
			o := seatOf([]string{alice, bob}, string(obs))
			truth := tableOf(t, st)
			d := a.Determinize(toBotState(st), obs).(*simState).t
			if d.hands[o] != truth.hands[o] || d.posts != truth.posts || !reflect.DeepEqual(d.discard, truth.discard) {
				t.Fatal("determinization changed public or observer information")
			}
			if d.hands[1-o].n != truth.hands[1-o].n || d.hands[1-o].orders() != truth.hands[1-o].orders() {
				t.Fatal("opponent hand size or order count changed")
			}
			for dk := 0; dk < 2; dk++ {
				if len(d.decks[dk]) != len(truth.decks[dk]) {
					t.Fatalf("deck %d size %d, want %d", dk, len(d.decks[dk]), len(truth.decks[dk]))
				}
				// Cards the observer put back stay on top, in order.
				for i, c := range truth.known[o][dk] {
					if d.decks[dk][i] != c {
						t.Fatal("known top cards moved")
					}
				}
			}
			assertConservation(t, &d)
		}
	}
}

// After a Scout Report the observer knows the deck tops; determinizations
// must keep them.
func TestAdapter_DeterminizeRespectsScoutKnowledge(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1), tc("CRIMSON", 2))
	give(&tb, 1, tc("SLATE", 1))
	fillDeck(&tb)
	st := mustApply(t, stateOf(t, tb), alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	for tableP(t, st).phase == phaseScoutDraw {
		st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "order"})
	}
	st = mustApply(t, st, alice, scoutReturn(tc("CRIMSON", 1), tableP(t, st).scoutDrawn[0]))
	a := newSeededAdapter(zeroProfile, 3)
	view := roundtrip(t, game.FilterState(st, alice))
	for i := 0; i < 20; i++ {
		d := a.Determinize(toBotState(view), alice).(*simState).t
		if d.decks[deckTroop][0] != tc("CRIMSON", 1) {
			t.Fatal("the returned troop card must stay on top")
		}
		assertConservation(t, &d)
	}
}

// The determinization must not peek: the full state and the observer's
// filtered state must give identical samples for the same RNG seed.
func TestAdapter_DeterminizeIgnoresHiddenInformation(t *testing.T) {
	for _, mode := range []string{ModeBase, ModeOrders} {
		for _, st := range midGameStates(t, mode, 3, 80)[1:] {
			obs := st.CurrentPlayerID
			fromFull := newSeededAdapter(zeroProfile, 77).Determinize(toBotState(st), obs)
			filtered := roundtrip(t, game.FilterState(st, obs))
			fromFiltered := newSeededAdapter(zeroProfile, 77).Determinize(toBotState(filtered), obs)
			if !reflect.DeepEqual(fromFull, fromFiltered) {
				t.Fatal("determinization differs between full and filtered state")
			}
		}
	}
}

func TestAdapter_DoesNotMutateInput(t *testing.T) {
	a := newSeededAdapter(bot.Profiles["medium"], 9)
	for _, mode := range []string{ModeBase, ModeOrders} {
		for _, st := range midGameStates(t, mode, 4, 60) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			bs := toBotState(st)
			before := jsonOf(t, bs.EngineState())
			ms := a.ValidMoves(bs)
			a.ApplyMove(bs, ms[0])
			det := a.Determinize(bs, st.CurrentPlayerID)
			a.RolloutPolicy(bs, ms)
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
			a.Result(det, engine.PlayerID(alice))
			if !reflect.DeepEqual(normalize(ss.t), normalize(snap.t)) || ss.plies != snap.plies || ss.players != snap.players {
				t.Fatal("simulation input mutated")
			}
		}
	}
}

// The adapter's fast path must agree with the engine for every move.
func TestAdapter_ApplyMoveMatchesEngine(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 2)
	for _, mode := range []string{ModeBase, ModeOrders} {
		for _, st := range midGameStates(t, mode, 6, 150) {
			if over, _ := game.IsOver(st); over {
				continue
			}
			v, _ := readView(st)
			ss := v.sim
			for _, m := range a.ValidMoves(&ss) {
				payload, _ := m.Payload()
				engineNext, err := game.ApplyMove(st, mv(string(st.CurrentPlayerID), payload))
				if err != nil {
					t.Fatalf("engine rejected %s: %v", m, err)
				}
				simNext := a.ApplyMove(&ss, m).(*simState)
				want := tableOf(t, roundtrip(t, engineNext))
				if !reflect.DeepEqual(normalize(simNext.t), normalize(want)) {
					t.Fatalf("move %s: simulation and engine diverge", m)
				}
				if string(engineNext.CurrentPlayerID) != simNext.players[simNext.t.current] {
					t.Fatalf("move %s: next player differs", m)
				}
			}
		}
	}
}

// normalize replaces nil slices with empty ones so DeepEqual compares content.
func normalize(t table) table {
	c := t.clone()
	for d := 0; d < 2; d++ {
		if c.decks[d] == nil {
			c.decks[d] = []Card{}
		}
		for p := 0; p < 2; p++ {
			if c.known[p][d] == nil {
				c.known[p][d] = []Card{}
			}
		}
	}
	if c.discard == nil {
		c.discard = []Card{}
	}
	if c.scoutDrawn == nil {
		c.scoutDrawn = []Card{}
	}
	return c
}

func TestAdapter_TerminalAndResult(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 1)
	tb := winningTable(2, 3, 4)
	fillDeck(&tb)
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, claim(2))
	st = mustApply(t, st, alice, claim(3))
	v, _ := readView(st)
	ss := v.sim
	if a.IsTerminal(&ss) {
		t.Fatal("live game reported terminal")
	}
	if r := a.Result(&ss, alice); r <= 0.5 {
		t.Errorf("two posts and a claimable third should favour alice, got %v", r)
	}
	end := a.ApplyMove(&ss, moves().claim[4])
	if !a.IsTerminal(end) || a.Result(end, alice) != 1 || a.Result(end, bob) != 0 {
		t.Fatal("won game not scored")
	}
	over, err := game.ApplyMove(st, timeoutMove(st, "lose_game"))
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsTerminal(toBotState(over)) || a.Result(toBotState(over), bob) != 1 || a.ValidMoves(toBotState(over)) != nil {
		t.Error("engine game over not handled")
	}
	// The rollout depth cap makes a state terminal without ending the game.
	deep := ss
	deep.plies = maxRolloutPlies
	if !a.IsTerminal(&deep) {
		t.Fatal("depth cap not terminal")
	}
}

func TestAdapter_IllegalTreeMoveFallsBackToALegalMove(t *testing.T) {
	a := newSeededAdapter(zeroProfile, 1)
	st := mustNewGame(t, ModeBase, 2)
	det := a.Determinize(toBotState(st), alice)
	next := a.ApplyMove(det, moves().claim[0]).(*simState)
	if next.plies != 1 || next.t.hands[0].n != handBase || next.t.current != 1 {
		t.Fatalf("fallback did not advance the simulation: plies %d current %d", next.plies, next.t.current)
	}
}

func TestAdapter_SearchReturnsLegalMove(t *testing.T) {
	iterations := 50
	if arena.Light() {
		iterations = 15
	}
	for _, mode := range []string{ModeBase, ModeOrders} {
		st := midGameStates(t, mode, 12, 30)[30]
		cur := st.CurrentPlayerID
		filtered := roundtrip(t, game.FilterState(st, cur))
		for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
			profile := bot.Profiles[name]
			cfg := bot.BotConfig{Iterations: iterations, ExplorationC: profile.ExplorationC, Personality: profile}
			m, err := mcts.Search(context.Background(), toBotState(filtered), cur, NewAdapterWithProfile(profile), cfg)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			payload, _ := m.Payload()
			if err := game.ValidateMove(st, mv(string(cur), payload)); err != nil {
				t.Fatalf("%s chose an illegal move %s: %v", name, m, err)
			}
		}
	}
}

// searchPosition is a mid-game Orders Mode position at the start of a turn,
// the costliest kind of decision.
func searchPosition(t *testing.T) engine.GameState {
	for _, st := range midGameStates(t, ModeOrders, 21, 60)[24:] {
		if wireOf(t, st).Phase == "claim" {
			return roundtrip(t, game.FilterState(st, st.CurrentPlayerID))
		}
	}
	t.Fatal("no start-of-turn position")
	return engine.GameState{}
}

// TestAdapter_SearchFitsTimeBudget runs each profile's full iteration count
// and checks it finishes within the default MaxThinkTime (2s), so the
// deadline never truncates the search in practice.
func TestAdapter_SearchFitsTimeBudget(t *testing.T) {
	if !arena.Full() {
		t.Skip("wall-clock check, depends on the machine: set " + arena.FullTestsEnv + "=1")
	}
	root := searchPosition(t)
	budget := bot.DefaultConfig().MaxThinkTime
	for _, name := range []string{"easy", "medium", "hard", "aggressive"} {
		profile := bot.Profiles[name]
		cfg := bot.BotConfig{Iterations: profile.Iterations, ExplorationC: profile.ExplorationC, Personality: profile}
		start := time.Now()
		if _, err := mcts.Search(context.Background(), toBotState(root), root.CurrentPlayerID, NewAdapterWithProfile(profile), cfg); err != nil {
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
	root := searchPosition(&testing.T{})
	profile := bot.Profiles[name]
	cfg := bot.BotConfig{Iterations: profile.Iterations, Determinizations: profile.Determinizations, ExplorationC: profile.ExplorationC, Personality: profile}
	a := NewAdapterWithProfile(profile)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mcts.Search(context.Background(), toBotState(root), root.CurrentPlayerID, a, cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearchEasy(b *testing.B)       { benchmarkSearch(b, "easy") }
func BenchmarkSearchMedium(b *testing.B)     { benchmarkSearch(b, "medium") }
func BenchmarkSearchHard(b *testing.B)       { benchmarkSearch(b, "hard") }
func BenchmarkSearchAggressive(b *testing.B) { benchmarkSearch(b, "aggressive") }

// TestAdapter_BotBeatsRandomPlayer plays games between an MCTS bot (easy
// profile iterations) and a uniformly random player over every legal move,
// alternating seats, with fixed seeds, in both modes. The bot must win the
// large majority in each mode.
func TestAdapter_BotBeatsRandomPlayer(t *testing.T) {
	perMode := 12
	profile := bot.Profiles["easy"]
	cfg := bot.BotConfig{Iterations: profile.Iterations, ExplorationC: profile.ExplorationC, Personality: profile}
	if arena.Light() {
		// The race detector slows the search tenfold; a lighter bot keeps
		// the check meaningful without dominating CI.
		perMode = 2
		cfg.Iterations = 15
	}
	for _, mode := range []string{ModeBase, ModeOrders} {
		botAdapter := newSeededAdapter(profile, 1234)
		rng := rand.New(rand.NewSource(4321))
		botWins := 0
		for g := 0; g < perMode; g++ {
			botID := []string{alice, bob}[g%2]
			st := mustNewGame(t, mode, int64(1000+g))
			for ply := 0; ; ply++ {
				if over, _ := game.IsOver(st); over {
					break
				}
				if ply > 1000 {
					t.Fatalf("%s game %d did not finish", mode, g)
				}
				cur := string(st.CurrentPlayerID)
				var m bot.BotMove
				if ms := allLegalMoves(tableP(t, st), int(tableP(t, st).current)); len(ms) == 1 {
					m = ms[0]
				} else if cur == botID {
					view := roundtrip(t, game.FilterState(st, st.CurrentPlayerID))
					var err error
					m, err = mcts.Search(context.Background(), toBotState(view), st.CurrentPlayerID, botAdapter, cfg)
					if err != nil {
						t.Fatal(err)
					}
				} else {
					tb := tableOf(t, st)
					ms := allLegalMoves(&tb, int(tb.current))
					m = ms[rng.Intn(len(ms))]
				}
				payload, _ := m.Payload()
				st = mustApply(t, st, cur, payload)
			}
			if _, res := game.IsOver(st); res.WinnerID != nil && string(*res.WinnerID) == botID {
				botWins++
			}
		}
		t.Logf("%s: bot won %d/%d", mode, botWins, perMode)
		if botWins*100 < perMode*80 {
			t.Errorf("%s: bot won %d/%d, want at least 80%%", mode, botWins, perMode)
		}
	}
}

func TestAdapter_EvaluateIsZeroSumOnDeadPosts(t *testing.T) {
	// Every troop gone: no open side can ever fill.
	tb := emptyTable(false)
	put(&tb, 0, 0, tc("CRIMSON", 1))
	put(&tb, 1, 0, tc("SLATE", 1))
	for c := Card(0); c < numTroops; c++ {
		if tb.publicPool().has(c) {
			tb.discard = append(tb.discard, c)
		}
	}
	a, b := evaluate(&tb, 0), evaluate(&tb, 1)
	if a < 0.45 || a > 0.55 || b < 0.45 || b > 0.55 {
		t.Fatalf("dead posts must be neutral: %v %v", a, b)
	}
}

func TestAdapter_DeterminizeUnseatedObserverKeepsState(t *testing.T) {
	st := roundtrip(t, game.FilterState(mustNewGame(t, ModeOrders, 1), ""))
	bs := toBotState(st)
	if got := newSeededAdapter(zeroProfile, 1).Determinize(bs, "spectator"); got != bs {
		t.Fatal("an unseated observer must get the input back, not placeholder decks")
	}
}
