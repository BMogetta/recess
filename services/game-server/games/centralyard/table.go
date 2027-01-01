package centralyard

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/recess/shared/platform/randutil"
)

// goodsToken is a Goods Token a player has earned this round.
type goodsToken struct {
	Good  Card
	Value int8
}

// bonusToken is a Bonus Token a player has earned this round.
type bonusToken struct {
	Tier  int8
	Value int8
}

// table is the state of one round, indexed by seat (0 or 1). It is the rules
// core shared by the engine (which converts it to and from state Data) and
// the bot adapter (which clones it thousands of times per decision), so it
// uses fixed-size arrays wherever the rules allow.
type table struct {
	// Hands holds goods counts per type. Hands never contain Guards: they
	// go straight to the Favors zone.
	Hands  [2][numGoods]int8
	Favors [2]int8
	Market [marketSize]Card
	// Deck is the Supply Deck, top card first.
	Deck    []Card
	Discard []Card
	// GoodsLeft is how many tokens remain in each goods stack. The top
	// token's value is goodsTokenValues[g][len-left].
	GoodsLeft [numGoods]int8
	// Bonus holds the remaining face-down values of each tier, top first.
	Bonus       [numTiers][]int8
	EarnedGoods [2][]goodsToken
	EarnedBonus [2][]bonusToken
	// Known counts the cards of each type that a player is publicly known
	// to hold: taken from the Market and not yet sold or given back.
	// It is always a subset of the real hand.
	Known [2][numGoods]int8
	// Idle counts the consecutive turns, by either player, that drew no
	// card from the Supply Deck and sold nothing (section 8).
	Idle int8
}

// clone returns a deep copy of t.
func (t *table) clone() table {
	c := *t
	c.Deck = append([]Card(nil), t.Deck...)
	c.Discard = append([]Card(nil), t.Discard...)
	for i := range t.Bonus {
		c.Bonus[i] = append([]int8(nil), t.Bonus[i]...)
	}
	for p := 0; p < 2; p++ {
		c.EarnedGoods[p] = append([]goodsToken(nil), t.EarnedGoods[p]...)
		c.EarnedBonus[p] = append([]bonusToken(nil), t.EarnedBonus[p]...)
	}
	return c
}

// newRoundTable runs the setup of section 3 (steps 1 to 8) with rng.
func newRoundTable(rng *rand.Rand) table {
	var t table

	// Step 1: three Guards face-up in slots 1 to 3.
	for i := 0; i < setupGuards; i++ {
		t.Market[i] = Guard
	}

	// Step 2: shuffle the remaining 52 cards.
	deck := make([]Card, 0, 55-setupGuards)
	for c := Card(0); c <= Guard; c++ {
		n := deckComposition[c]
		if c == Guard {
			n -= setupGuards
		}
		for i := 0; i < n; i++ {
			deck = append(deck, c)
		}
	}
	deck = randutil.ShuffleWith(deck, rng.IntN)

	// Step 3 and 5: deal five cards each, Guards go to the Favors zone.
	for p := 0; p < 2; p++ {
		for i := 0; i < startingHand; i++ {
			c := deck[0]
			deck = deck[1:]
			if c == Guard {
				t.Favors[p]++
			} else {
				t.Hands[p][c]++
			}
		}
	}

	// Step 4: two more cards face-up in slots 4 and 5.
	for i := setupGuards; i < marketSize; i++ {
		t.Market[i] = deck[0]
		deck = deck[1:]
	}
	t.Deck = deck

	// Step 6: goods stacks in descending order.
	for g := 0; g < numGoods; g++ {
		t.GoodsLeft[g] = int8(len(goodsTokenValues[g]))
	}

	// Step 7: shuffle each bonus tier separately.
	for i := 0; i < numTiers; i++ {
		t.Bonus[i] = randutil.ShuffleWith(append([]int8(nil), bonusTokenValues[i]...), rng.IntN)
	}
	return t
}

func (t *table) handSize(p int) int {
	n := 0
	for _, c := range t.Hands[p] {
		n += int(c)
	}
	return n
}

func (t *table) topGoodsValue(g Card) int8 {
	left := int(t.GoodsLeft[g])
	if left == 0 {
		return 0
	}
	vals := goodsTokenValues[g]
	return vals[len(vals)-left]
}

func (t *table) emptyStacks() int {
	n := 0
	for _, left := range t.GoodsLeft {
		if left == 0 {
			n++
		}
	}
	return n
}

func (t *table) marketGuards() int {
	n := 0
	for _, c := range t.Market {
		if c == Guard {
			n++
		}
	}
	return n
}

// refill draws from the Supply Deck into every empty Market slot, in slot
// order. It returns false when the deck ran out before all slots were filled.
func (t *table) refill(rec *outcome) bool {
	for i := range t.Market {
		if t.Market[i] != cardNone {
			continue
		}
		if len(t.Deck) == 0 {
			return false
		}
		t.Market[i] = t.Deck[0]
		t.Deck = t.Deck[1:]
		if rec != nil {
			rec.Refilled = append(rec.Refilled, i)
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

type actionKind uint8

const (
	actTakeGood actionKind = iota + 1
	actExchange
	actTakeGuards
	actSell
	actTimeout
)

// Action names on the wire.
const (
	ActionTakeGood   = "take_good"
	ActionExchange   = "exchange"
	ActionTakeGuards = "take_guards"
	ActionSell       = "sell"
	ActionTimeout    = "timeout"
)

// action is a parsed move payload.
type action struct {
	Kind      actionKind
	Slot      int
	TakeSlots []int
	Give      []Card
	Good      Card
	Count     int
	Penalty   string
}

// outcome records what an action did, for last_action and the UI. The bot
// passes a nil outcome to skip the bookkeeping.
type outcome struct {
	Taken    []Card
	Given    []Card
	Tokens   []int8
	Tier     int
	Refilled []int
}

// validate checks a non-timeout action for seat p against section 5.
func (t *table) validate(p int, a action) error {
	switch a.Kind {
	case actTakeGood:
		if a.Slot < 0 || a.Slot >= marketSize {
			return fmt.Errorf("slot %d is out of range", a.Slot)
		}
		if !t.Market[a.Slot].isGood() {
			return errors.New("that market slot does not hold a Goods card")
		}
		if t.handSize(p) >= handLimit {
			return errors.New("your hand is full (7 cards)")
		}
		return nil

	case actExchange:
		return t.validateExchange(p, a)

	case actTakeGuards:
		if t.marketGuards() == 0 {
			return errors.New("there are no bribed guards in the market")
		}
		return nil

	case actSell:
		if !a.Good.isGood() {
			return errors.New("only Goods cards can be sold")
		}
		if a.Count < a.Good.minSale() {
			return fmt.Errorf("%s must be sold in sets of at least %d", a.Good, a.Good.minSale())
		}
		if int(t.Hands[p][a.Good]) < a.Count {
			return fmt.Errorf("you do not hold %d %s", a.Count, a.Good)
		}
		return nil
	}
	return errors.New("unknown action")
}

func (t *table) validateExchange(p int, a action) error {
	n := len(a.TakeSlots)
	if n < 2 {
		return errors.New("an exchange takes at least 2 cards")
	}
	if len(a.Give) != n {
		return errors.New("an exchange must give exactly as many cards as it takes")
	}
	var takenTypes [numGoods]bool
	seen := [marketSize]bool{}
	for _, s := range a.TakeSlots {
		if s < 0 || s >= marketSize {
			return fmt.Errorf("slot %d is out of range", s)
		}
		if seen[s] {
			return fmt.Errorf("slot %d is listed twice", s)
		}
		seen[s] = true
		c := t.Market[s]
		if c == Guard {
			return errors.New("bribed guards cannot be taken with an exchange")
		}
		if !c.isGood() {
			return fmt.Errorf("slot %d is empty", s)
		}
		takenTypes[c] = true
	}
	var giveCounts [numGoods + 1]int
	givenGoods := 0
	for _, c := range a.Give {
		if c < 0 || c > Guard {
			return errors.New("unknown card in give")
		}
		giveCounts[c]++
		if c.isGood() {
			givenGoods++
			if takenTypes[c] {
				return fmt.Errorf("cannot give and take %s in the same exchange", c)
			}
		}
	}
	for g := Card(0); g < numGoods; g++ {
		if giveCounts[g] > int(t.Hands[p][g]) {
			return fmt.Errorf("you do not hold %d %s", giveCounts[g], g)
		}
	}
	if giveCounts[Guard] > int(t.Favors[p]) {
		return fmt.Errorf("you do not have %d bribed guards", giveCounts[Guard])
	}
	if t.handSize(p)-givenGoods+n > handLimit {
		return errors.New("the exchange would leave more than 7 Goods cards in your hand")
	}
	return nil
}

// apply performs a validated non-timeout action for seat p, including the
// Market refill of section 4, and reports whether a round end condition
// of section 8 is now met.
func (t *table) apply(p int, a action, rec *outcome) (roundOver bool) {
	deckBefore := len(t.Deck)
	refilled := true
	switch a.Kind {
	case actTakeGood:
		c := t.Market[a.Slot]
		t.Market[a.Slot] = cardNone
		t.Hands[p][c]++
		t.Known[p][c]++
		if rec != nil {
			rec.Taken = append(rec.Taken, c)
		}
		refilled = t.refill(rec)

	case actExchange:
		// Given cards leave the hand first; taken and given types never
		// overlap, so the order does not change the result.
		for _, c := range a.Give {
			if c == Guard {
				t.Favors[p]--
				continue
			}
			t.Hands[p][c]--
			if t.Known[p][c] > 0 {
				t.Known[p][c]--
			}
		}
		for i, s := range a.TakeSlots {
			c := t.Market[s]
			t.Hands[p][c]++
			t.Known[p][c]++
			t.Market[s] = a.Give[i]
			if rec != nil {
				rec.Taken = append(rec.Taken, c)
			}
		}
		if rec != nil {
			rec.Given = append(rec.Given, a.Give...)
		}

	case actTakeGuards:
		for i, c := range t.Market {
			if c == Guard {
				t.Market[i] = cardNone
				t.Favors[p]++
				if rec != nil {
					rec.Taken = append(rec.Taken, Guard)
				}
			}
		}
		refilled = t.refill(rec)

	case actSell:
		g := a.Good
		t.Hands[p][g] -= int8(a.Count)
		t.Known[p][g] -= int8(min(int(t.Known[p][g]), a.Count))
		for i := 0; i < a.Count; i++ {
			t.Discard = append(t.Discard, g)
		}
		take := min(a.Count, int(t.GoodsLeft[g]))
		for i := 0; i < take; i++ {
			v := t.topGoodsValue(g)
			t.GoodsLeft[g]--
			t.EarnedGoods[p] = append(t.EarnedGoods[p], goodsToken{Good: g, Value: v})
			if rec != nil {
				rec.Tokens = append(rec.Tokens, v)
			}
		}
		if tier := tierForSale(a.Count); tier >= 0 && len(t.Bonus[tier]) > 0 {
			v := t.Bonus[tier][0]
			t.Bonus[tier] = t.Bonus[tier][1:]
			t.EarnedBonus[p] = append(t.EarnedBonus[p], bonusToken{Tier: int8(tier), Value: v})
			if rec != nil {
				rec.Tier = tier
			}
		}
	}
	if a.Kind == actSell || len(t.Deck) != deckBefore {
		t.Idle = 0
	} else {
		t.Idle++
	}
	return !refilled || t.emptyStacks() >= emptyStacksEnd || t.Idle >= noProgressLimit
}

// pass records a turn that took no action (a lose_turn timeout) and reports
// whether it ended the round under the no-progress rule.
func (t *table) pass() (roundOver bool) {
	t.Idle++
	return t.Idle >= noProgressLimit
}

// endReason names the round end condition that holds. Call it only once the
// round is over: stacks first, then a Market the deck could not refill, and
// otherwise the no-progress rule.
func (t *table) endReason() string {
	switch {
	case t.emptyStacks() >= emptyStacksEnd:
		return reasonStacksEmpty
	case slices.Contains(t.Market[:], cardNone):
		return reasonDeckExhausted
	}
	return reasonNoProgress
}

// ---------------------------------------------------------------------------
// Scoring (section 7)
// ---------------------------------------------------------------------------

// score is one player's round total and its parts.
type score struct {
	Goods       int
	Bonus       int
	YardControl int
	Total       int
	GoodsTokens int
	BonusTokens int
	Favors      int
}

// Tie-break labels reported in the round summary.
const (
	decidedByPoints      = "points"
	decidedByBonusTokens = "bonus_tokens"
	decidedByGoodsTokens = "goods_tokens"
	decidedTie           = "tie"
)

// scores totals both players. yard is the seat holding yard control,
// or -1 when the Favors counts are tied.
func (t *table) scores() (s [2]score, yard int) {
	yard = -1
	switch {
	case t.Favors[0] > t.Favors[1]:
		yard = 0
	case t.Favors[1] > t.Favors[0]:
		yard = 1
	}
	for p := 0; p < 2; p++ {
		for _, tok := range t.EarnedGoods[p] {
			s[p].Goods += int(tok.Value)
		}
		for _, tok := range t.EarnedBonus[p] {
			s[p].Bonus += int(tok.Value)
		}
		if yard == p {
			s[p].YardControl = yardControlPoints
		}
		s[p].Total = s[p].Goods + s[p].Bonus + s[p].YardControl
		s[p].GoodsTokens = len(t.EarnedGoods[p])
		s[p].BonusTokens = len(t.EarnedBonus[p])
		s[p].Favors = int(t.Favors[p])
	}
	return s, yard
}

// roundWinner applies the totals and the two tie-breakers. It returns -1
// when every criterion is tied.
func roundWinner(s [2]score) (int, string) {
	switch {
	case s[0].Total != s[1].Total:
		return boolSeat(s[0].Total > s[1].Total), decidedByPoints
	case s[0].BonusTokens != s[1].BonusTokens:
		return boolSeat(s[0].BonusTokens > s[1].BonusTokens), decidedByBonusTokens
	case s[0].GoodsTokens != s[1].GoodsTokens:
		return boolSeat(s[0].GoodsTokens > s[1].GoodsTokens), decidedByGoodsTokens
	}
	return -1, decidedTie
}

// boolSeat returns 0 when seat 0 is ahead, 1 otherwise.
func boolSeat(seat0Ahead bool) int {
	if seat0Ahead {
		return 0
	}
	return 1
}
