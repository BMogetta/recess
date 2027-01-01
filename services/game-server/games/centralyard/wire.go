package centralyard

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// The wire types mirror state Data as stored in Postgres and sent to clients
// (shared/schemas/defs/centralyard_state.json). Every key is always
// present so clients see one stable shape; FilterState only blanks values.

type wireGoodsToken struct {
	Good  string `json:"good"`
	Value int    `json:"value"`
}

// wireBonusToken carries a nil Value while the token is still face-down.
type wireBonusToken struct {
	Tier  string `json:"tier"`
	Value *int   `json:"value"`
}

type wireEarned struct {
	Goods []wireGoodsToken `json:"goods"`
	Bonus []wireBonusToken `json:"bonus"`
}

type wireScore struct {
	Goods       int `json:"goods"`
	Bonus       int `json:"bonus"`
	YardControl int `json:"yard_control"`
	Total       int `json:"total"`
	GoodsTokens int `json:"goods_tokens"`
	BonusTokens int `json:"bonus_tokens"`
	Favors      int `json:"favors"`
}

// wireRound is the public summary of a finished round. Bonus values are
// revealed here (section 7 step 2).
type wireRound struct {
	Round             int                   `json:"round"`
	WinnerID          string                `json:"winner_id"`
	DecidedBy         string                `json:"decided_by"`
	Reason            string                `json:"reason"`
	YardControlHolder string                `json:"yard_control_holder"`
	Scores            map[string]wireScore  `json:"scores"`
	Earned            map[string]wireEarned `json:"earned"`
	Seals             map[string]int        `json:"seals"`
}

// Round end reasons.
const (
	reasonStacksEmpty   = "stacks_empty"
	reasonDeckExhausted = "deck_exhausted"
	reasonNoProgress    = "no_progress"
)

type wireLastAction struct {
	PlayerID  string   `json:"player_id"`
	Action    string   `json:"action"`
	Slots     []int    `json:"slots,omitempty"`
	Taken     []string `json:"taken,omitempty"`
	Given     []string `json:"given,omitempty"`
	Good      string   `json:"good,omitempty"`
	Count     int      `json:"count,omitempty"`
	Tokens    []int    `json:"tokens,omitempty"`
	BonusTier string   `json:"bonus_tier,omitempty"`
	Refilled  []int    `json:"refilled,omitempty"`
	Penalty   string   `json:"penalty,omitempty"`
}

type wireState struct {
	Players      []string              `json:"players"`
	Mode         string                `json:"mode"`
	SealsToWin   int                   `json:"seals_to_win"`
	Seals        map[string]int        `json:"seals"`
	Round        int                   `json:"round"`
	Phase        string                `json:"phase"`
	DealSecret   string                `json:"deal_secret"`
	RoundStarter string                `json:"round_starter"`
	RoundTurns   int                   `json:"round_turns"`
	NoProgress   int                   `json:"no_progress_turns"` // table.Idle
	Hands        map[string][]string   `json:"hands"`
	HandCounts   map[string]int        `json:"hand_counts"`
	Favors       map[string]int        `json:"favors"`
	Market       []string              `json:"market"`
	Deck         []string              `json:"deck"`
	DeckCount    int                   `json:"deck_count"`
	Discard      []string              `json:"discard"`
	GoodsTokens  map[string][]int      `json:"goods_tokens"`
	BonusStacks  map[string][]int      `json:"bonus_stacks"`
	BonusCounts  map[string]int        `json:"bonus_counts"`
	Earned       map[string]wireEarned `json:"earned"`
	KnownCards   map[string][]string   `json:"known_cards"`
	LastAction   *wireLastAction       `json:"last_action"`
	LastRound    *wireRound            `json:"last_round"`
	Rounds       []wireRound           `json:"rounds"`
	WinnerID     string                `json:"winner_id"`
	Forfeit      string                `json:"forfeit"`
}

func decodeWire(data map[string]any) (wireState, error) {
	var w wireState
	raw, err := json.Marshal(data)
	if err != nil {
		return w, fmt.Errorf("centralyard: encode state: %w", err)
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return w, fmt.Errorf("centralyard: decode state: %w", err)
	}
	if len(w.Players) != 2 {
		return w, errors.New("centralyard: state has no players")
	}
	return w, nil
}

func encodeWire(w *wireState) map[string]any {
	raw, err := json.Marshal(w)
	if err != nil {
		// Unreachable: wireState only holds JSON-safe types.
		panic(fmt.Sprintf("centralyard: encode state: %v", err))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("centralyard: decode state: %v", err))
	}
	return out
}

func cardList(cs []Card) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.String()
	}
	return out
}

// handList expands goods counts into a sorted list of card names.
func handList(counts [numGoods]int8) []string {
	out := []string{}
	for g := Card(0); g < numGoods; g++ {
		for i := 0; i < int(counts[g]); i++ {
			out = append(out, g.String())
		}
	}
	return out
}

func handCounts(list []string) ([numGoods]int8, error) {
	var out [numGoods]int8
	for _, s := range list {
		c, ok := parseCard(s)
		if !ok || !c.isGood() {
			return out, fmt.Errorf("centralyard: invalid hand card %q", s)
		}
		out[c]++
	}
	return out, nil
}

func parseCards(list []string) ([]Card, error) {
	out := make([]Card, len(list))
	for i, s := range list {
		c, ok := parseCard(s)
		if !ok {
			return nil, fmt.Errorf("centralyard: invalid card %q", s)
		}
		out[i] = c
	}
	return out, nil
}

func earnedToWire(t *table, p int, reveal bool) wireEarned {
	e := wireEarned{Goods: []wireGoodsToken{}, Bonus: []wireBonusToken{}}
	for _, tok := range t.EarnedGoods[p] {
		e.Goods = append(e.Goods, wireGoodsToken{Good: tok.Good.String(), Value: int(tok.Value)})
	}
	for _, tok := range t.EarnedBonus[p] {
		b := wireBonusToken{Tier: tierNames[tok.Tier]}
		if reveal {
			v := int(tok.Value)
			b.Value = &v
		}
		e.Bonus = append(e.Bonus, b)
	}
	return e
}

// writeTable stores the round state t into w. The full (unfiltered) state
// keeps every hidden value; FilterState removes them per viewer.
func writeTable(w *wireState, t *table) {
	w.Hands = map[string][]string{}
	w.HandCounts = map[string]int{}
	w.Favors = map[string]int{}
	w.Earned = map[string]wireEarned{}
	w.KnownCards = map[string][]string{}
	for p, id := range w.Players {
		w.Hands[id] = handList(t.Hands[p])
		w.HandCounts[id] = t.handSize(p)
		w.Favors[id] = int(t.Favors[p])
		w.Earned[id] = earnedToWire(t, p, true)
		w.KnownCards[id] = handList(t.Known[p])
	}
	w.Market = cardList(t.Market[:])
	w.Deck = cardList(t.Deck)
	w.DeckCount = len(t.Deck)
	w.Discard = cardList(t.Discard)
	w.NoProgress = int(t.Idle)
	w.GoodsTokens = map[string][]int{}
	for g := Card(0); g < numGoods; g++ {
		vals := goodsTokenValues[g]
		left := vals[len(vals)-int(t.GoodsLeft[g]):]
		stack := make([]int, len(left))
		for i, v := range left {
			stack[i] = int(v)
		}
		w.GoodsTokens[g.String()] = stack
	}
	w.BonusStacks = map[string][]int{}
	w.BonusCounts = map[string]int{}
	for i := 0; i < numTiers; i++ {
		stack := make([]int, len(t.Bonus[i]))
		for j, v := range t.Bonus[i] {
			stack[j] = int(v)
		}
		w.BonusStacks[tierNames[i]] = stack
		w.BonusCounts[tierNames[i]] = len(t.Bonus[i])
	}
}

// tableFromWire rebuilds the round state from a full (unfiltered) state.
func tableFromWire(w *wireState) (table, error) {
	var t table
	for p, id := range w.Players {
		h, err := handCounts(w.Hands[id])
		if err != nil {
			return t, err
		}
		t.Hands[p] = h
		k, err := handCounts(w.KnownCards[id])
		if err != nil {
			return t, err
		}
		t.Known[p] = k
		t.Favors[p] = int8(w.Favors[id])
		for _, tok := range w.Earned[id].Goods {
			c, ok := parseCard(tok.Good)
			if !ok || !c.isGood() {
				return t, fmt.Errorf("centralyard: invalid goods token %q", tok.Good)
			}
			t.EarnedGoods[p] = append(t.EarnedGoods[p], goodsToken{Good: c, Value: int8(tok.Value)})
		}
		for _, tok := range w.Earned[id].Bonus {
			tier, ok := parseTier(tok.Tier)
			if !ok {
				return t, fmt.Errorf("centralyard: invalid bonus tier %q", tok.Tier)
			}
			v := 0
			if tok.Value != nil {
				v = *tok.Value
			}
			t.EarnedBonus[p] = append(t.EarnedBonus[p], bonusToken{Tier: int8(tier), Value: int8(v)})
		}
	}
	if len(w.Market) != marketSize {
		return t, errors.New("centralyard: market must have 5 slots")
	}
	for i, s := range w.Market {
		if s == "" {
			t.Market[i] = cardNone
			continue
		}
		c, ok := parseCard(s)
		if !ok {
			return t, fmt.Errorf("centralyard: invalid market card %q", s)
		}
		t.Market[i] = c
	}
	var err error
	if t.Deck, err = parseCards(w.Deck); err != nil {
		return t, err
	}
	if t.Discard, err = parseCards(w.Discard); err != nil {
		return t, err
	}
	if w.NoProgress < 0 || w.NoProgress > noProgressLimit {
		return t, fmt.Errorf("centralyard: no_progress_turns %d is out of range", w.NoProgress)
	}
	// noProgressLimit itself only appears in the final state of a match
	// that a no-progress round ended (no next round resets it).
	t.Idle = int8(w.NoProgress)
	for g := Card(0); g < numGoods; g++ {
		left := len(w.GoodsTokens[g.String()])
		if left > len(goodsTokenValues[g]) {
			return t, fmt.Errorf("centralyard: %s stack is too tall", g)
		}
		t.GoodsLeft[g] = int8(left)
	}
	for i := 0; i < numTiers; i++ {
		for _, v := range w.BonusStacks[tierNames[i]] {
			t.Bonus[i] = append(t.Bonus[i], int8(v))
		}
	}
	return t, nil
}

func seatOf(players []string, id string) int {
	return slices.Index(players, id)
}
