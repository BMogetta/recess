package centralyard

import (
	"reflect"
	"slices"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// ---------------------------------------------------------------------------
// Components and setup (sections 2 and 3)
// ---------------------------------------------------------------------------

func TestComponents_MatchTheRulesDocument(t *testing.T) {
	total := 0
	for _, n := range deckComposition {
		total += n
	}
	if total != 55 {
		t.Errorf("deck has %d cards, want 55", total)
	}
	expensive := deckComposition[GoodPhone] + deckComposition[GoodPills] + deckComposition[GoodShiv]
	basic := deckComposition[GoodClothes] + deckComposition[GoodTea] + deckComposition[GoodCigs]
	if expensive != 18 || basic != 26 || deckComposition[Guard] != 11 {
		t.Errorf("expensive=%d basic=%d guards=%d, want 18/26/11", expensive, basic, deckComposition[Guard])
	}
	tokens := 0
	for g := 0; g < numGoods; g++ {
		vals := goodsTokenValues[g]
		tokens += len(vals)
		if !slices.IsSortedFunc(vals, func(a, b int8) int { return int(b) - int(a) }) {
			t.Errorf("%s stack is not descending: %v", Card(g), vals)
		}
	}
	if tokens != 38 {
		t.Errorf("goods tokens = %d, want 38", tokens)
	}
	bonus := 0
	for _, vals := range bonusTokenValues {
		bonus += len(vals)
	}
	if bonus != 18 {
		t.Errorf("bonus tokens = %d, want 18", bonus)
	}
}

func TestInit_RequiresTwoDistinctPlayers(t *testing.T) {
	if _, err := game.Init(twoPlayers()[:1]); err == nil {
		t.Error("Init with 1 player succeeded")
	}
	three := append(twoPlayers(), engine.Player{ID: "carol"})
	if _, err := game.Init(three); err == nil {
		t.Error("Init with 3 players succeeded")
	}
	same := []engine.Player{{ID: alice}, {ID: alice}}
	if _, err := game.Init(same); err == nil {
		t.Error("Init with duplicate players succeeded")
	}
	if game.MinPlayers() != 2 || game.MaxPlayers() != 2 {
		t.Errorf("players %d-%d, want 2-2", game.MinPlayers(), game.MaxPlayers())
	}
}

func TestInit_Setup(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		st := mustNewMatch(t, ModeStandard, seed)
		w := wireOf(t, st)
		tb := tableOf(t, st)

		if st.CurrentPlayerID != alice || w.RoundStarter != alice {
			t.Fatalf("seed %d: first player %s/%s, want alice", seed, st.CurrentPlayerID, w.RoundStarter)
		}
		for i := 0; i < setupGuards; i++ {
			if tb.Market[i] != Guard {
				t.Fatalf("seed %d: slot %d = %s, want UTIL_GUARD", seed, i, tb.Market[i])
			}
		}
		for p := 0; p < 2; p++ {
			if got := tb.handSize(p) + int(tb.Favors[p]); got != startingHand {
				t.Fatalf("seed %d: seat %d hand+favors = %d, want 5", seed, p, got)
			}
			if tb.Known[p] != ([numGoods]int8{}) {
				t.Fatalf("seed %d: dealt cards must not be known", seed)
			}
		}
		if len(tb.Deck) != 55-setupGuards-2*startingHand-2 {
			t.Fatalf("seed %d: deck has %d cards, want 40", seed, len(tb.Deck))
		}
		assertConservation(t, &tb)
		for g := 0; g < numGoods; g++ {
			if int(tb.GoodsLeft[g]) != len(goodsTokenValues[g]) {
				t.Fatalf("seed %d: %s stack not full", seed, Card(g))
			}
		}
		for i := 0; i < numTiers; i++ {
			if len(tb.Bonus[i]) != len(bonusTokenValues[i]) {
				t.Fatalf("seed %d: tier %d has %d tokens", seed, i, len(tb.Bonus[i]))
			}
		}
		if w.Mode != ModeStandard || w.SealsToWin != 2 || w.Round != 1 || w.Phase != phasePlaying {
			t.Fatalf("seed %d: mode=%s seals_to_win=%d round=%d phase=%s", seed, w.Mode, w.SealsToWin, w.Round, w.Phase)
		}
	}
}

func TestInit_GuardsInStartingHandMoveToFavors(t *testing.T) {
	found := false
	for seed := int64(0); seed < 200 && !found; seed++ {
		w := wireOf(t, mustNewMatch(t, ModeStandard, seed))
		for _, id := range w.Players {
			if w.Favors[id] > 0 {
				found = true
				if slices.Contains(w.Hands[id], Guard.String()) {
					t.Fatalf("seed %d: a Guard stayed in %s's hand", seed, id)
				}
				if got := len(w.Hands[id]) + w.Favors[id]; got != 5 {
					t.Fatalf("seed %d: %s hand %d + favors %d != 5", seed, id, len(w.Hands[id]), w.Favors[id])
				}
			}
		}
	}
	if !found {
		t.Fatal("no seed dealt a Guard into a starting hand")
	}
}

func TestInit_IsDeterministicForASeed(t *testing.T) {
	a := mustNewMatch(t, ModeStandard, 7)
	b := mustNewMatch(t, ModeStandard, 7)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different states")
	}
	c := mustNewMatch(t, ModeStandard, 8)
	if reflect.DeepEqual(wireOf(t, a).Deck, wireOf(t, c).Deck) {
		t.Fatal("different seeds produced the same deck")
	}
}

func TestInitWithSettings_Modes(t *testing.T) {
	st, err := game.InitWithSettings(twoPlayers(), map[string]string{SettingMatchMode: ModeQuick})
	if err != nil {
		t.Fatalf("InitWithSettings quick: %v", err)
	}
	if w := wireOf(t, st); w.Mode != ModeQuick || w.SealsToWin != 1 {
		t.Errorf("quick: mode=%s seals_to_win=%d", w.Mode, w.SealsToWin)
	}
	st, err = game.Init(twoPlayers())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if w := wireOf(t, st); w.Mode != ModeStandard || w.SealsToWin != 2 {
		t.Errorf("default: mode=%s seals_to_win=%d", w.Mode, w.SealsToWin)
	}
	if _, err := game.InitWithSettings(twoPlayers(), map[string]string{SettingMatchMode: "marathon"}); err == nil {
		t.Error("unknown mode accepted")
	}
}

func TestLobbySettings_ExposeMatchMode(t *testing.T) {
	var found *engine.LobbySetting
	settings := game.LobbySettings()
	for i := range settings {
		if settings[i].Key == SettingMatchMode {
			found = &settings[i]
		}
	}
	if found == nil {
		t.Fatal("match_mode setting missing")
	}
	if found.Default != ModeStandard || found.Type != engine.SettingTypeSelect || len(found.Options) != 2 {
		t.Errorf("match_mode = %+v", *found)
	}
	if !slices.ContainsFunc(settings, func(s engine.LobbySetting) bool { return s.Key == "room_visibility" }) {
		t.Error("platform default settings missing")
	}
}

// ---------------------------------------------------------------------------
// Action 1: take 1 Goods card
// ---------------------------------------------------------------------------

func TestTakeGood_MovesCardAndRefillsFromDeckTop(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, GoodPhone, GoodCigs, GoodShiv)
	tb.Deck = []Card{GoodPills, GoodClothes}
	st := stateWith(t, tb, scenario{})

	st = mustApply(t, st, alice, takeGood(2))
	got := tableOf(t, st)
	if got.Hands[0][GoodPhone] != 1 || got.Known[0][GoodPhone] != 1 {
		t.Errorf("phone not in hand/known: hand=%v known=%v", got.Hands[0], got.Known[0])
	}
	if got.Market[2] != GoodPills || len(got.Deck) != 1 {
		t.Errorf("slot 2 = %s deck=%v, want refill with GOOD_PILLS", got.Market[2], got.Deck)
	}
	if st.CurrentPlayerID != bob {
		t.Errorf("turn did not pass to bob")
	}
	la := wireOf(t, st).LastAction
	if la == nil || la.Action != ActionTakeGood || !reflect.DeepEqual(la.Taken, []string{"GOOD_PHONE"}) || !reflect.DeepEqual(la.Refilled, []int{2}) {
		t.Errorf("last_action = %+v", la)
	}
}

func TestTakeGood_Restrictions(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, GoodPhone, GoodCigs, GoodShiv)
	tb.Deck = []Card{GoodPills}
	tb.Hands[0] = hand(repeat(GoodTea, 7)...)
	tb.Favors[0] = 4
	st := stateWith(t, tb, scenario{})
	expectInvalid(t, st, alice, takeGood(1), "hand is full")

	tb.Hands[0] = hand(repeat(GoodTea, 6)...)
	st = stateWith(t, tb, scenario{})
	// Guards in the Favors zone do not count toward the limit of 7.
	mustApply(t, st, alice, takeGood(1))
	expectInvalid(t, st, alice, takeGood(0), "does not hold a Goods card")
	expectInvalid(t, st, alice, takeGood(5), "out of range")
	expectInvalid(t, st, alice, map[string]any{"action": ActionTakeGood}, "integer 'slot'")
}

// ---------------------------------------------------------------------------
// Action 2: exchange (multi-swap)
// ---------------------------------------------------------------------------

func TestExchange_SwapsSimultaneouslyWithoutRefill(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(GoodPhone, GoodPhone, Guard, GoodTea, GoodCigs)
	tb.Deck = []Card{GoodShiv}
	tb.Hands[0] = hand(GoodCigs, GoodClothes)
	tb.Favors[0] = 2
	tb.Known[0] = hand(GoodCigs)
	st := stateWith(t, tb, scenario{})

	st = mustApply(t, st, alice, exchange([]int{0, 1, 3}, Guard, GoodClothes, Guard))
	got := tableOf(t, st)
	if got.Hands[0] != hand(GoodCigs, GoodPhone, GoodPhone, GoodTea) {
		t.Errorf("hand = %v", got.Hands[0])
	}
	if got.Known[0] != hand(GoodCigs, GoodPhone, GoodPhone, GoodTea) {
		t.Errorf("known = %v", got.Known[0])
	}
	if got.Favors[0] != 0 {
		t.Errorf("favors = %d, want 0", got.Favors[0])
	}
	if got.Market != marketOf(Guard, GoodClothes, Guard, Guard, GoodCigs) {
		t.Errorf("market = %v", got.Market)
	}
	if len(got.Deck) != 1 {
		t.Errorf("an exchange must not draw from the deck")
	}
	la := wireOf(t, st).LastAction
	if la.Action != ActionExchange || len(la.Taken) != 3 || len(la.Given) != 3 {
		t.Errorf("last_action = %+v", la)
	}
}

func TestExchange_Restrictions(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(GoodPhone, GoodTea, Guard, GoodTea, GoodCigs)
	tb.Deck = []Card{GoodShiv}
	tb.Hands[0] = hand(GoodTea, GoodClothes, GoodClothes)
	tb.Favors[0] = 1
	st := stateWith(t, tb, scenario{})

	expectInvalid(t, st, alice, exchange([]int{0}, GoodClothes), "at least 2")
	expectInvalid(t, st, alice, exchange([]int{0, 2}, GoodClothes, GoodClothes), "cannot be taken")
	expectInvalid(t, st, alice, exchange([]int{0, 1}, GoodTea, GoodClothes), "cannot give and take GOOD_TEA")
	expectInvalid(t, st, alice, exchange([]int{0, 4}, GoodClothes), "exactly as many")
	expectInvalid(t, st, alice, exchange([]int{0, 0}, GoodClothes, GoodClothes), "listed twice")
	expectInvalid(t, st, alice, exchange([]int{0, 4}, Guard, Guard), "bribed guards")
	expectInvalid(t, st, alice, exchange([]int{0, 4}, GoodPills, GoodClothes), "do not hold")
	expectInvalid(t, st, alice, exchange([]int{0, 7}, GoodClothes, GoodClothes), "out of range")
	// Same type on both sides is only banned for the same type: giving
	// clothes for a phone and a cigs is fine.
	mustApply(t, st, alice, exchange([]int{0, 4}, GoodClothes, Guard))
}

// FAQ 2: exchanging 2 Guards for 2 Goods with 6 Goods in hand is illegal.
func TestFAQ2_ExchangeGuardsOverHandLimit(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(GoodPhone, GoodPills, Guard, GoodTea, GoodCigs)
	tb.Hands[0] = hand(repeat(GoodClothes, 6)...)
	tb.Favors[0] = 2
	st := stateWith(t, tb, scenario{})
	expectInvalid(t, st, alice, exchange([]int{0, 1}, Guard, Guard), "more than 7")

	// One Guard and one Goods card keeps the hand at 7: legal.
	mustApply(t, st, alice, exchange([]int{0, 1}, Guard, GoodClothes))
}

// ---------------------------------------------------------------------------
// Action 3: take all bribed guards
// ---------------------------------------------------------------------------

// FAQ 4: action 3 always takes every Guard in the Market.
func TestFAQ4_TakeGuardsTakesAll(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, Guard, GoodCigs, Guard)
	tb.Deck = []Card{GoodShiv, GoodPills, GoodPhone, GoodTea}
	tb.Hands[0] = hand(repeat(GoodTea, 7)...)
	st := stateWith(t, tb, scenario{})

	// Legal even with a full hand: Guards never enter the hand.
	st = mustApply(t, st, alice, takeGuards())
	got := tableOf(t, st)
	if got.Favors[0] != 3 {
		t.Errorf("favors = %d, want 3", got.Favors[0])
	}
	if got.Market != marketOf(GoodShiv, GoodTea, GoodPills, GoodCigs, GoodPhone) {
		t.Errorf("market = %v, want vacated slots refilled in order", got.Market)
	}
	if len(got.Deck) != 1 {
		t.Errorf("deck = %v", got.Deck)
	}
	la := wireOf(t, st).LastAction
	if la.Action != ActionTakeGuards || len(la.Taken) != 3 || !reflect.DeepEqual(la.Refilled, []int{0, 2, 4}) {
		t.Errorf("last_action = %+v", la)
	}
}

func TestTakeGuards_RequiresAGuard(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(GoodTea, GoodTea, GoodTea, GoodCigs, GoodCigs)
	expectInvalid(t, stateWith(t, tb, scenario{}), alice, takeGuards(), "no bribed guards")
}

// ---------------------------------------------------------------------------
// Action 4: sell
// ---------------------------------------------------------------------------

func TestSell_MinimumSizes(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodCigs)
	tb.Hands[0] = hand(GoodPhone, GoodPills, GoodPills, GoodShiv, GoodClothes, GoodCigs)
	st := stateWith(t, tb, scenario{})

	expectInvalid(t, st, alice, sell(GoodPhone, 1), "at least 2")
	expectInvalid(t, st, alice, sell(GoodShiv, 1), "at least 2")
	expectInvalid(t, st, alice, sell(GoodPills, 3), "do not hold 3")
	expectInvalid(t, st, alice, sell(Guard, 1), "only Goods")
	expectInvalid(t, st, alice, sell(GoodTea, 1), "do not hold 1")
	expectInvalid(t, st, alice, sell(GoodTea, 0), "at least 1")
	mustApply(t, st, alice, sell(GoodPills, 2))
	mustApply(t, st, alice, sell(GoodClothes, 1))
	mustApply(t, st, alice, sell(GoodCigs, 1))
}

func TestSell_TakesTopTokensDiscardsAndUpdatesKnown(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodCigs)
	tb.Deck = []Card{GoodTea}
	tb.Hands[0] = hand(GoodPhone, GoodPhone, GoodTea)
	tb.Known[0] = hand(GoodPhone)
	st := stateWith(t, tb, scenario{})

	st = mustApply(t, st, alice, sell(GoodPhone, 2))
	got := tableOf(t, st)
	want := []goodsToken{{GoodPhone, 7}, {GoodPhone, 7}}
	if !reflect.DeepEqual(got.EarnedGoods[0], want) {
		t.Errorf("earned = %v, want %v", got.EarnedGoods[0], want)
	}
	if got.GoodsLeft[GoodPhone] != 3 || got.topGoodsValue(GoodPhone) != 5 {
		t.Errorf("phone stack left=%d top=%d", got.GoodsLeft[GoodPhone], got.topGoodsValue(GoodPhone))
	}
	if !reflect.DeepEqual(got.Discard, []Card{GoodPhone, GoodPhone}) {
		t.Errorf("discard = %v", got.Discard)
	}
	if got.Known[0][GoodPhone] != 0 || got.Hands[0] != hand(GoodTea) {
		t.Errorf("hand=%v known=%v", got.Hands[0], got.Known[0])
	}
	if len(got.EarnedBonus[0]) != 0 {
		t.Errorf("a 2-card sale must not earn a bonus")
	}
	// Selling does not touch the Market or the deck.
	if got.Market != tb.Market || len(got.Deck) != 1 {
		t.Errorf("sell changed the market: market=%v deck=%v", got.Market, got.Deck)
	}
	la := wireOf(t, st).LastAction
	if la.Action != ActionSell || la.Good != "GOOD_PHONE" || la.Count != 2 || !reflect.DeepEqual(la.Tokens, []int{7, 7}) || la.BonusTier != "" {
		t.Errorf("last_action = %+v", la)
	}
}

func TestSell_BonusTiers(t *testing.T) {
	cases := []struct {
		count    int
		wantTier int
	}{
		{1, -1}, {2, -1}, {3, 0}, {4, 1}, {5, 2}, {6, 2}, {8, 2},
	}
	for _, tc := range cases {
		tb := baseTable()
		tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodTea)
		tb.Hands[0] = hand(repeat(GoodCigs, tc.count)...)
		st := mustApply(t, stateWith(t, tb, scenario{}), alice, sell(GoodCigs, tc.count))
		got := tableOf(t, st)
		if tc.wantTier < 0 {
			if len(got.EarnedBonus[0]) != 0 {
				t.Errorf("sell %d: got bonus %v", tc.count, got.EarnedBonus[0])
			}
			continue
		}
		want := []bonusToken{{Tier: int8(tc.wantTier), Value: bonusTokenValues[tc.wantTier][0]}}
		if !reflect.DeepEqual(got.EarnedBonus[0], want) {
			t.Errorf("sell %d: bonus = %v, want %v", tc.count, got.EarnedBonus[0], want)
		}
		if len(got.Bonus[tc.wantTier]) != len(bonusTokenValues[tc.wantTier])-1 {
			t.Errorf("sell %d: tier stack not reduced", tc.count)
		}
		if la := wireOf(t, st).LastAction; la.BonusTier != tierNames[tc.wantTier] {
			t.Errorf("sell %d: last_action bonus tier %q", tc.count, la.BonusTier)
		}
	}
}

// FAQ 1: selling 4 cigs with only 2 tokens left takes both and still earns
// a BON_4 token.
func TestFAQ1_SellMoreCardsThanTokensLeft(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodTea)
	tb.GoodsLeft[GoodCigs] = 2
	tb.Hands[0] = hand(repeat(GoodCigs, 4)...)
	st := mustApply(t, stateWith(t, tb, scenario{}), alice, sell(GoodCigs, 4))
	got := tableOf(t, st)
	if !reflect.DeepEqual(got.EarnedGoods[0], []goodsToken{{GoodCigs, 1}, {GoodCigs, 1}}) {
		t.Errorf("earned goods = %v", got.EarnedGoods[0])
	}
	if got.GoodsLeft[GoodCigs] != 0 || len(got.Discard) != 4 {
		t.Errorf("left=%d discard=%d", got.GoodsLeft[GoodCigs], len(got.Discard))
	}
	if len(got.EarnedBonus[0]) != 1 || got.EarnedBonus[0][0].Tier != 1 {
		t.Errorf("bonus = %v, want one BON_4", got.EarnedBonus[0])
	}
}

func TestSell_FromAnEmptyStackStillAllowed(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodTea)
	tb.GoodsLeft[GoodShiv] = 0
	tb.Hands[0] = hand(GoodShiv, GoodShiv, GoodShiv)
	st := mustApply(t, stateWith(t, tb, scenario{}), alice, sell(GoodShiv, 3))
	got := tableOf(t, st)
	if len(got.EarnedGoods[0]) != 0 || len(got.EarnedBonus[0]) != 1 {
		t.Errorf("goods=%v bonus=%v, want no goods tokens and one BON_3", got.EarnedGoods[0], got.EarnedBonus[0])
	}
}

func TestSell_EmptyBonusTierGivesNoBonus(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodTea)
	tb.Bonus[1] = nil
	tb.Hands[0] = hand(repeat(GoodClothes, 4)...)
	st := mustApply(t, stateWith(t, tb, scenario{}), alice, sell(GoodClothes, 4))
	if got := tableOf(t, st); len(got.EarnedBonus[0]) != 0 || len(got.EarnedGoods[0]) != 4 {
		t.Errorf("goods=%v bonus=%v", got.EarnedGoods[0], got.EarnedBonus[0])
	}
}

// ---------------------------------------------------------------------------
// Turn flow, validation and timeouts
// ---------------------------------------------------------------------------

func TestValidate_TurnAndPayload(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 1)
	expectInvalid(t, st, bob, takeGuards(), "not your turn")
	expectInvalid(t, st, alice, map[string]any{"action": "steal"}, "unknown action")
	expectInvalid(t, st, alice, map[string]any{}, "unknown action")
	expectInvalid(t, st, alice, map[string]any{"action": ActionSell, "good": "GOOD_GOLD", "count": 1}, "unknown good")
	expectInvalid(t, st, alice, map[string]any{"action": ActionExchange, "take_slots": []any{3, 4}, "give": []any{"X", "Y"}}, "unknown card")
	expectInvalid(t, st, alice, map[string]any{"action": ActionTakeGood, "slot": 1.5}, "integer")
}

func TestValidate_RejectsMovesAfterGameOver(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 1)
	st = mustApply(t, st, alice, game.TimeoutMove(penaltyLoseGame))
	expectInvalid(t, st, bob, takeGuards(), "match is over")
}

func TestTimeout_LoseTurnPassesTheTurn(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 3)
	before := tableOf(t, st)
	st = mustApply(t, st, alice, game.TimeoutMove(penaltyLoseTurn))
	if st.CurrentPlayerID != bob {
		t.Fatalf("turn did not pass")
	}
	after := tableOf(t, st)
	if after.Idle != before.Idle+1 {
		t.Errorf("lose_turn left the no-progress count at %d, want %d", after.Idle, before.Idle+1)
	}
	after.Idle = before.Idle
	if !reflect.DeepEqual(after, before) {
		t.Errorf("lose_turn changed the table")
	}
	if over, _ := game.IsOver(st); over {
		t.Errorf("lose_turn ended the game")
	}
	if got := game.TimeoutMove("something_else"); got["penalty"] != penaltyLoseTurn {
		t.Errorf("unknown penalty mapped to %v", got["penalty"])
	}
}

func TestTimeout_RejectedWhenSentByAClient(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 3)
	for _, penalty := range []string{penaltyLoseTurn, penaltyLoseGame} {
		m := mv(alice, game.TimeoutMove(penalty))
		if err := game.ValidateMove(st, m); err == nil {
			t.Errorf("client %s timeout accepted by ValidateMove", penalty)
		}
		if _, err := game.ApplyMove(st, m); err == nil {
			t.Errorf("client %s timeout accepted by ApplyMove", penalty)
		}
	}
}

func TestRoundTurns_CountsTurnsAndResetsEachRound(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 3)
	if wireOf(t, st).RoundTurns != 0 {
		t.Fatal("new match does not start at turn 0")
	}
	st = mustApply(t, st, alice, takeGuards())
	st = mustApply(t, st, bob, game.TimeoutMove(penaltyLoseTurn))
	if got := wireOf(t, st).RoundTurns; got != 2 {
		t.Fatalf("round_turns = %d, want 2", got)
	}
	next := mustApply(t, endRoundState(t, scenario{}, false, false), alice, sell(GoodCigs, 1))
	if w := wireOf(t, next); w.Round != 2 || w.RoundTurns != 0 {
		t.Fatalf("round %d round_turns %d, want a fresh round at 0", w.Round, w.RoundTurns)
	}
}

func TestFilterState_ToleratesMissingMaps(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 3)
	data := roundtrip(t, st).Data
	delete(data, "hands")
	delete(data, "earned")
	f := game.FilterState(engine.GameState{CurrentPlayerID: st.CurrentPlayerID, Data: data}, alice)
	if _, ok := f.Data["hands"]; !ok {
		t.Fatal("filtered state lost hands")
	}
}

func TestTimeout_LoseGameForfeitsTheMatch(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 3)
	st = mustApply(t, st, alice, game.TimeoutMove(penaltyLoseGame))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultWin || res.WinnerID == nil || *res.WinnerID != bob {
		t.Fatalf("IsOver = %v %+v, want bob wins", over, res)
	}
	if wireOf(t, st).Forfeit != alice {
		t.Errorf("forfeit not recorded")
	}
}

func TestApplyMove_IsPureAndDeterministic(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 11)
	snapshot := roundtrip(t, st)
	m := mv(alice, takeGuards())
	a, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatal(err)
	}
	b, err := game.ApplyMove(st, m)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roundtrip(t, st), snapshot) {
		t.Error("ApplyMove mutated its input")
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("same state and move produced different results")
	}
}

func TestApplyMove_RejectsIllegalMoveDefensively(t *testing.T) {
	st := mustNewMatch(t, ModeStandard, 11)
	if _, err := game.ApplyMove(st, mv(alice, sell(GoodPhone, 1))); err == nil {
		t.Error("ApplyMove accepted an illegal sale")
	}
}

// ---------------------------------------------------------------------------
// Round end (section 8)
// ---------------------------------------------------------------------------

func TestRoundEnd_ThreeEmptyStacks(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodTea)
	tb.Deck = repeat(GoodTea, 10)
	tb.GoodsLeft[GoodPhone] = 0
	tb.GoodsLeft[GoodPills] = 0
	tb.GoodsLeft[GoodCigs] = 1
	tb.Hands[0] = hand(GoodCigs, GoodClothes)
	tb.Hands[1] = hand(GoodTea)
	st := stateWith(t, tb, scenario{})

	// Two empty stacks: play continues.
	st2 := mustApply(t, st, alice, sell(GoodClothes, 1))
	if w := wireOf(t, st2); w.Round != 1 || w.LastRound != nil {
		t.Fatalf("round ended with only two empty stacks")
	}
	// Third stack empties: round ends at once.
	st3 := mustApply(t, st, alice, sell(GoodCigs, 1))
	w := wireOf(t, st3)
	if w.LastRound == nil || w.LastRound.Reason != reasonStacksEmpty {
		t.Fatalf("round did not end on 3 empty stacks: %+v", w.LastRound)
	}
}

// FAQ 3: if the deck runs out during the refill after taking a card, the
// round ends immediately.
func TestFAQ3_DeckRunsOutDuringRefill(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, GoodTea, GoodCigs, GoodCigs)
	tb.Deck = nil
	st := stateWith(t, tb, scenario{})
	st = mustApply(t, st, alice, takeGood(1))
	w := wireOf(t, st)
	if w.LastRound == nil || w.LastRound.Reason != reasonDeckExhausted {
		t.Fatalf("round did not end on deck exhaustion: %+v", w.LastRound)
	}

	// Take-all-Guards that cannot refill every vacated slot also ends it.
	tb.Market = marketOf(Guard, Guard, GoodTea, GoodCigs, GoodCigs)
	tb.Deck = []Card{GoodTea}
	st = mustApply(t, stateWith(t, tb, scenario{}), alice, takeGuards())
	if w := wireOf(t, st); w.LastRound == nil || w.LastRound.Reason != reasonDeckExhausted {
		t.Fatalf("partial refill did not end the round")
	}
}

func TestRoundEnd_EmptyDeckWithFullMarketContinues(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, GoodTea, GoodCigs, GoodCigs)
	tb.Deck = []Card{GoodShiv}
	st := stateWith(t, tb, scenario{})

	// The last deck card refills the slot: the deck is empty but the
	// Market is back to 5, so the round goes on.
	st = mustApply(t, st, alice, takeGood(1))
	w := wireOf(t, st)
	if w.LastRound != nil || w.DeckCount != 0 {
		t.Fatalf("round ended early: last_round=%+v deck=%d", w.LastRound, w.DeckCount)
	}
	// Exchanges and sales need no refill and keep the round alive.
	tb2 := tableOf(t, st)
	tb2.Hands[1] = hand(GoodClothes, GoodClothes)
	st = stateWith(t, tb2, scenario{current: 1})
	st = mustApply(t, st, bob, exchange([]int{3, 4}, GoodClothes, GoodClothes))
	if wireOf(t, st).LastRound != nil {
		t.Fatal("an exchange with an empty deck ended the round")
	}
	// The next take cannot refill: the round ends.
	st = mustApply(t, st, alice, takeGood(2))
	if w := wireOf(t, st); w.LastRound == nil || w.LastRound.Reason != reasonDeckExhausted {
		t.Fatal("take with an empty deck did not end the round")
	}
}

// ---------------------------------------------------------------------------
// Scoring and tie-breakers (section 7)
// ---------------------------------------------------------------------------

func TestScores_YardControlRequiresStrictlyMoreGuards(t *testing.T) {
	tb := baseTable()
	tb.Favors = [2]int8{3, 2}
	s, yard := tb.scores()
	if yard != 0 || s[0].YardControl != yardControlPoints || s[1].YardControl != 0 {
		t.Errorf("yard=%d scores=%+v", yard, s)
	}
	tb.Favors = [2]int8{2, 2}
	if _, yard := tb.scores(); yard != -1 {
		t.Errorf("tied favors gave yard to seat %d", yard)
	}
	tb.Favors = [2]int8{0, 1}
	if _, yard := tb.scores(); yard != 1 {
		t.Errorf("yard = %d, want 1", yard)
	}
}

func TestScores_TotalAndTieBreakers(t *testing.T) {
	mk := func(goods0, goods1 []int8, bonus0, bonus1 []int8, favors [2]int8) table {
		tb := baseTable()
		for _, v := range goods0 {
			tb.EarnedGoods[0] = append(tb.EarnedGoods[0], goodsToken{GoodTea, v})
		}
		for _, v := range goods1 {
			tb.EarnedGoods[1] = append(tb.EarnedGoods[1], goodsToken{GoodTea, v})
		}
		for _, v := range bonus0 {
			tb.EarnedBonus[0] = append(tb.EarnedBonus[0], bonusToken{0, v})
		}
		for _, v := range bonus1 {
			tb.EarnedBonus[1] = append(tb.EarnedBonus[1], bonusToken{0, v})
		}
		tb.Favors = favors
		return tb
	}
	cases := []struct {
		name      string
		tb        table
		winner    int
		decidedBy string
		total0    int
	}{
		{"points", mk([]int8{5, 3}, []int8{4}, []int8{2}, nil, [2]int8{0, 1}), 0, decidedByPoints, 10},
		{"yard swings it", mk([]int8{5}, []int8{4}, nil, nil, [2]int8{0, 1}), 1, decidedByPoints, 5},
		{"more bonus tokens", mk([]int8{1, 1, 1, 1}, []int8{3}, []int8{1}, []int8{1, 1}, [2]int8{}), 1, decidedByBonusTokens, 5},
		{"more goods tokens", mk([]int8{1, 1, 1}, []int8{3}, []int8{2}, []int8{2}, [2]int8{}), 0, decidedByGoodsTokens, 5},
		{"full tie", mk([]int8{3}, []int8{3}, []int8{2}, []int8{2}, [2]int8{1, 1}), -1, decidedTie, 5},
	}
	for _, tc := range cases {
		s, _ := tc.tb.scores()
		w, by := roundWinner(s)
		if w != tc.winner || by != tc.decidedBy || s[0].Total != tc.total0 {
			t.Errorf("%s: winner=%d by=%s total0=%d, want %d %s %d", tc.name, w, by, s[0].Total, tc.winner, tc.decidedBy, tc.total0)
		}
	}
}

// endRoundState returns a state where alice's next move (sell 1 cigs) ends
// round 1 by emptying the third stack. Alice wins it unless bobLead is set.
func endRoundState(t *testing.T, sc scenario, bobLead bool, tie bool) engine.GameState {
	tb := baseTable()
	tb.Market = marketOf(Guard, Guard, Guard, GoodTea, GoodTea)
	tb.Deck = repeat(GoodTea, 10)
	tb.GoodsLeft[GoodPhone] = 0
	tb.GoodsLeft[GoodPills] = 0
	tb.GoodsLeft[GoodCigs] = 1 // last cigs token is worth 1
	tb.Hands[0] = hand(GoodCigs)
	tb.EarnedGoods[0] = []goodsToken{{GoodPhone, 7}}
	tb.EarnedGoods[1] = []goodsToken{{GoodPills, 6}, {GoodPills, 1}}
	tb.EarnedBonus[0] = []bonusToken{{0, 2}}
	tb.EarnedBonus[1] = []bonusToken{{0, 3}}
	switch {
	case tie:
		// alice 7+1+2 = 10, 2 goods tokens, 1 bonus; bob 6+1+3 = 10, same counts.
	case bobLead:
		tb.Favors[1] = 1 // +5 yard control for bob
	default:
		tb.Favors[0] = 1
	}
	return stateWith(t, tb, sc)
}

func TestRound_SummaryRevealsBonusAndScores(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{}, false, false), alice, sell(GoodCigs, 1))
	w := wireOf(t, st)
	lr := w.LastRound
	if lr == nil || lr.Round != 1 || lr.WinnerID != alice || lr.DecidedBy != decidedByPoints || lr.YardControlHolder != alice {
		t.Fatalf("last_round = %+v", lr)
	}
	if got := lr.Scores[alice]; got.Total != 7+1+2+5 || got.YardControl != 5 || got.Goods != 8 || got.Bonus != 2 || got.GoodsTokens != 2 || got.BonusTokens != 1 || got.Favors != 1 {
		t.Errorf("alice score = %+v", got)
	}
	if v := lr.Earned[bob].Bonus[0].Value; v == nil || *v != 3 {
		t.Errorf("bob's bonus not revealed in summary: %+v", lr.Earned[bob].Bonus)
	}
	if lr.Seals[alice] != 1 || w.Seals[alice] != 1 || w.Seals[bob] != 0 {
		t.Errorf("seals = %v / %v", lr.Seals, w.Seals)
	}
	if len(w.Rounds) != 1 {
		t.Errorf("rounds = %d", len(w.Rounds))
	}
}

func TestStandard_LoserStartsNextRoundWithFreshDeal(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{}, false, false), alice, sell(GoodCigs, 1))
	w := wireOf(t, st)
	if w.Round != 2 || w.Phase != phasePlaying {
		t.Fatalf("round=%d phase=%s", w.Round, w.Phase)
	}
	if st.CurrentPlayerID != bob || w.RoundStarter != bob {
		t.Errorf("round 2 starter = %s/%s, want loser bob", st.CurrentPlayerID, w.RoundStarter)
	}
	tb := tableOf(t, st)
	assertConservation(t, &tb)
	for p := 0; p < 2; p++ {
		if len(tb.EarnedGoods[p])+len(tb.EarnedBonus[p]) != 0 {
			t.Errorf("seat %d kept tokens into round 2", p)
		}
		if tb.handSize(p)+int(tb.Favors[p]) != startingHand {
			t.Errorf("seat %d not re-dealt", p)
		}
	}
	if over, _ := game.IsOver(st); over {
		t.Error("match ended after one round of a Standard Match")
	}
}

func TestStandard_SecondSealWinsTheMatch(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{seals: [2]int{1, 1}, round: 3}, true, false), alice, sell(GoodCigs, 1))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultWin || *res.WinnerID != bob {
		t.Fatalf("IsOver = %v %+v, want bob wins", over, res)
	}
	w := wireOf(t, st)
	if w.Phase != phaseGameOver || w.WinnerID != bob || w.Seals[bob] != 2 || w.Round != 3 {
		t.Errorf("phase=%s winner=%s seals=%v round=%d", w.Phase, w.WinnerID, w.Seals, w.Round)
	}
}

func TestStandard_FullTieAwardsNoSealAndAlternatesStarter(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{starter: 0}, false, true), alice, sell(GoodCigs, 1))
	w := wireOf(t, st)
	if w.LastRound.WinnerID != "" || w.LastRound.DecidedBy != decidedTie {
		t.Fatalf("last_round = %+v", w.LastRound)
	}
	if w.Seals[alice] != 0 || w.Seals[bob] != 0 || w.Round != 2 {
		t.Errorf("seals=%v round=%d", w.Seals, w.Round)
	}
	if w.RoundStarter != bob || st.CurrentPlayerID != bob {
		t.Errorf("starter after a tie = %s, want bob (alternates)", w.RoundStarter)
	}
}

func TestQuick_SingleRoundDecidesTheMatch(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{mode: ModeQuick}, false, false), alice, sell(GoodCigs, 1))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultWin || *res.WinnerID != alice {
		t.Fatalf("IsOver = %v %+v", over, res)
	}
}

func TestQuick_FullTieIsADraw(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{mode: ModeQuick}, false, true), alice, sell(GoodCigs, 1))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultDraw || res.WinnerID != nil {
		t.Fatalf("IsOver = %v %+v, want draw", over, res)
	}
}

// ---------------------------------------------------------------------------
// FilterState (section 1 hidden information)
// ---------------------------------------------------------------------------

func TestFilterState_HidesWhatPlayersCannotSee(t *testing.T) {
	tb := baseTable()
	tb.Market = marketOf(Guard, GoodTea, GoodTea, GoodCigs, GoodCigs)
	tb.Deck = []Card{GoodPhone, GoodShiv}
	tb.Hands[0] = hand(GoodPhone, GoodTea)
	tb.Hands[1] = hand(GoodPills, GoodPills, GoodShiv)
	tb.Known[1] = hand(GoodShiv)
	tb.Favors = [2]int8{1, 2}
	tb.EarnedBonus[0] = []bonusToken{{1, 6}}
	tb.EarnedBonus[1] = []bonusToken{{2, 10}}
	tb.Bonus[1] = tb.Bonus[1][1:]
	tb.Bonus[2] = tb.Bonus[2][1:]
	st := stateWith(t, tb, scenario{})
	snapshot := roundtrip(t, st)

	f := wireOf(t, game.FilterState(st, alice))
	if len(f.Hands[alice]) != 2 || len(f.Hands[bob]) != 0 {
		t.Errorf("hands = %v", f.Hands)
	}
	if f.HandCounts[bob] != 3 || f.HandCounts[alice] != 2 {
		t.Errorf("hand_counts = %v", f.HandCounts)
	}
	if !reflect.DeepEqual(f.KnownCards[bob], []string{"GOOD_SHIV"}) {
		t.Errorf("known_cards = %v", f.KnownCards)
	}
	if len(f.Deck) != 0 || f.DeckCount != 2 {
		t.Errorf("deck=%v count=%d", f.Deck, f.DeckCount)
	}
	for tier, stack := range f.BonusStacks {
		if len(stack) != 0 {
			t.Errorf("bonus stack %s visible: %v", tier, stack)
		}
	}
	if f.BonusCounts["BON_4"] != 5 || f.BonusCounts["BON_5"] != 4 || f.BonusCounts["BON_3"] != 7 {
		t.Errorf("bonus_counts = %v", f.BonusCounts)
	}
	for _, id := range []string{alice, bob} {
		for _, b := range f.Earned[id].Bonus {
			if b.Value != nil {
				t.Errorf("%s's earned bonus value is visible: %+v", id, b)
			}
		}
		if len(f.Earned[id].Bonus) != 1 {
			t.Errorf("%s's earned bonus count hidden", id)
		}
	}
	filtered := game.FilterState(st, alice)
	if _, ok := filtered.Data[dealrand.StateKey]; ok {
		t.Error("deal secret leaked")
	}
	if !reflect.DeepEqual(roundtrip(t, st), snapshot) {
		t.Error("FilterState mutated its input")
	}
	if f.Favors[bob] != 2 || len(f.GoodsTokens["GOOD_PHONE"]) != 5 || len(f.Market) != 5 {
		t.Error("public information missing from the filtered state")
	}

	spec := wireOf(t, game.FilterState(st, ""))
	if len(spec.Hands[alice]) != 0 || len(spec.Hands[bob]) != 0 {
		t.Errorf("spectator sees hands: %v", spec.Hands)
	}

	b := wireOf(t, game.FilterState(st, bob))
	if len(b.Hands[bob]) != 3 || len(b.Hands[alice]) != 0 {
		t.Errorf("bob's view hands = %v", b.Hands)
	}
}

func TestFilterState_RevealsBonusAtGameOver(t *testing.T) {
	st := mustApply(t, endRoundState(t, scenario{mode: ModeQuick}, false, false), alice, sell(GoodCigs, 1))
	f := wireOf(t, game.FilterState(st, bob))
	if v := f.Earned[alice].Bonus[0].Value; v == nil || *v != 2 {
		t.Errorf("bonus not revealed at game over: %+v", f.Earned[alice].Bonus)
	}
	if v := f.LastRound.Earned[alice].Bonus[0].Value; v == nil {
		t.Error("summary bonus hidden")
	}
}

// ---------------------------------------------------------------------------
// Whole-match invariants
// ---------------------------------------------------------------------------

// assertConservation checks that all 55 cards are accounted for.
func assertConservation(t *testing.T, tb *table) {
	t.Helper()
	var counts [numGoods + 1]int
	for p := 0; p < 2; p++ {
		for g := 0; g < numGoods; g++ {
			counts[g] += int(tb.Hands[p][g])
			if tb.Known[p][g] > tb.Hands[p][g] {
				t.Fatalf("seat %d known %v exceeds hand %v", p, tb.Known[p], tb.Hands[p])
			}
		}
		counts[Guard] += int(tb.Favors[p])
	}
	for _, c := range tb.Market {
		if c != cardNone {
			counts[c]++
		}
	}
	for _, c := range tb.Deck {
		counts[c]++
	}
	for _, c := range tb.Discard {
		counts[c]++
	}
	if counts != deckComposition {
		t.Fatalf("card counts %v != composition %v", counts, deckComposition)
	}
}

// TestRandomMatches plays complete matches with random legal moves and
// checks the invariants after every move.
func TestRandomMatches(t *testing.T) {
	adapter := newSeededAdapter(zeroProfile, 99)
	seeds := int64(40)
	if arena.Light() {
		seeds = 4
	}
	for seed := int64(0); seed < seeds; seed++ {
		mode := ModeStandard
		if seed%3 == 0 {
			mode = ModeQuick
		}
		st := mustNewMatch(t, mode, seed)
		for turn := 0; ; turn++ {
			if over, _ := game.IsOver(st); over {
				break
			}
			if turn > 2000 {
				t.Fatalf("seed %d: match did not finish", seed)
			}
			moves := adapter.ValidMoves(toBotState(st))
			if len(moves) == 0 {
				t.Fatalf("seed %d turn %d: no legal moves", seed, turn)
			}
			payload, err := moves[adapter.intn(len(moves))].Payload()
			if err != nil {
				t.Fatal(err)
			}
			st = mustApply(t, st, string(st.CurrentPlayerID), payload)
			tb := tableOf(t, st)
			assertConservation(t, &tb)
			w := wireOf(t, st)
			goodsTokens := 0
			for g := Card(0); g < numGoods; g++ {
				goodsTokens += int(tb.GoodsLeft[g])
			}
			for p := 0; p < 2; p++ {
				goodsTokens += len(tb.EarnedGoods[p])
				if tb.handSize(p) > handLimit {
					t.Fatalf("seed %d: hand over the limit", seed)
				}
			}
			if goodsTokens != 38 {
				t.Fatalf("seed %d: goods tokens %d != 38", seed, goodsTokens)
			}
			if w.Seals[alice] > w.SealsToWin || w.Seals[bob] > w.SealsToWin {
				t.Fatalf("seed %d: seals %v", seed, w.Seals)
			}
		}
		w := wireOf(t, st)
		if mode == ModeQuick && len(w.Rounds) != 1 {
			t.Fatalf("seed %d: quick match played %d rounds", seed, len(w.Rounds))
		}
		if w.WinnerID != "" && w.Seals[w.WinnerID] != w.SealsToWin {
			t.Fatalf("seed %d: winner %s has %d seals", seed, w.WinnerID, w.Seals[w.WinnerID])
		}
	}
}
