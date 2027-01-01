package borderwatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// The wire types mirror state Data as stored in Postgres and sent to clients
// (shared/schemas/defs/borderwatch_state.json). Every key is always present
// so clients see one stable shape; FilterState only blanks values.

// wireFormation describes a side for display: the best formation it can
// still reach from the public pool (its actual formation once full).
type wireFormation struct {
	Tier string `json:"tier"`
	Sum  int    `json:"sum"`
}

type wireSide struct {
	Cards     []string      `json:"cards"`
	FilledAt  int           `json:"filled_at"`
	Complete  bool          `json:"complete"`
	Formation wireFormation `json:"formation"`
}

type wirePost struct {
	Owner       string              `json:"owner"`
	Blizzard    bool                `json:"blizzard"`
	Trench      bool                `json:"trench"`
	Capacity    int                 `json:"capacity"`
	Sides       map[string]wireSide `json:"sides"`
	ClaimableBy string              `json:"claimable_by"`
}

type wireDecks struct {
	Troop []string `json:"troop"`
	Order []string `json:"order"`
}

type wireLastAction struct {
	PlayerID string   `json:"player_id"`
	Action   string   `json:"action"`
	Card     string   `json:"card,omitempty"`
	Post     *int     `json:"post,omitempty"`
	Target   string   `json:"target,omitempty"`
	ToPost   *int     `json:"to_post,omitempty"`
	Deck     string   `json:"deck,omitempty"`
	Decks    []string `json:"decks,omitempty"`
	Penalty  string   `json:"penalty,omitempty"`
}

type wireState struct {
	Players        []string             `json:"players"`
	Mode           string               `json:"mode"`
	HandLimit      int                  `json:"hand_limit"`
	Phase          string               `json:"phase"`
	DealSecret     string               `json:"deal_secret"`
	Turn           int                  `json:"turn"`
	Seq            int                  `json:"seq"`
	Posts          []wirePost           `json:"posts"`
	Hands          map[string][]string  `json:"hands"`
	HandCounts     map[string]int       `json:"hand_counts"`
	HandOrders     map[string]int       `json:"hand_orders"`
	Decks          wireDecks            `json:"decks"`
	TroopCount     int                  `json:"troop_count"`
	OrderCount     int                  `json:"order_count"`
	Discard        []string             `json:"discard"`
	OrdersPlayed   map[string]int       `json:"orders_played"`
	ChampionPlayed map[string]bool      `json:"champion_played"`
	ScoutLeft      int                  `json:"scout_left"`
	ScoutDrawn     []string             `json:"scout_drawn"`
	KnownTop       map[string]wireDecks `json:"known_top"`
	Passes         int                  `json:"passes"`
	LastAction     *wireLastAction      `json:"last_action"`
	WinnerID       string               `json:"winner_id"`
	WinReason      string               `json:"win_reason"`
}

func decodeWire(data map[string]any) (wireState, error) {
	var w wireState
	raw, err := json.Marshal(data)
	if err != nil {
		return w, fmt.Errorf("borderwatch: encode state: %w", err)
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return w, fmt.Errorf("borderwatch: decode state: %w", err)
	}
	if len(w.Players) != 2 {
		return w, errors.New("borderwatch: state has no players")
	}
	return w, nil
}

func encodeWire(w *wireState) map[string]any {
	raw, err := json.Marshal(w)
	if err != nil {
		// Unreachable: wireState only holds JSON-safe types.
		panic(fmt.Sprintf("borderwatch: encode state: %v", err))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("borderwatch: decode state: %v", err))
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

func parseCards(list []string) ([]Card, error) {
	out := make([]Card, len(list))
	for i, s := range list {
		c, ok := parseCard(s)
		if !ok {
			return nil, fmt.Errorf("borderwatch: invalid card %q", s)
		}
		out[i] = c
	}
	return out, nil
}

func formationWire(strength int) wireFormation {
	if strength == strengthNone {
		return wireFormation{}
	}
	return wireFormation{Tier: tierNames[strengthTier(strength)], Sum: strengthSum(strength)}
}

func seatName(players []string, seat int8) string {
	if seat < 0 {
		return ""
	}
	return players[seat]
}

// writeTable stores t into w, including the public derived fields
// (formations, claimable_by). The full state keeps every hidden value;
// FilterState removes them per viewer.
func writeTable(w *wireState, t *table) {
	if t.orders {
		w.Mode = ModeOrders
	} else {
		w.Mode = ModeBase
	}
	w.HandLimit = t.handLimit()
	w.Phase = phaseNames[t.phase]
	w.Turn = int(t.turn)
	w.Seq = int(t.seq)
	pool := t.publicPool()
	w.Posts = make([]wirePost, numPosts)
	for i := range t.posts {
		po := &t.posts[i]
		wp := wirePost{
			Owner:    seatName(w.Players, po.owner),
			Blizzard: po.blizzard,
			Trench:   po.trench,
			Capacity: po.capacity(),
			Sides:    map[string]wireSide{},
		}
		for s := 0; s < 2; s++ {
			sd := &po.sides[s]
			wp.Sides[w.Players[s]] = wireSide{
				Cards:     cardList(sd.list()),
				FilledAt:  int(sd.filledAt),
				Complete:  po.full(s),
				Formation: formationWire(t.potential(i, s, pool)),
			}
			if t.phase != phaseOver && t.claimable(s, i, pool) {
				wp.ClaimableBy = w.Players[s]
			}
		}
		w.Posts[i] = wp
	}
	w.Hands = map[string][]string{}
	w.HandCounts = map[string]int{}
	w.HandOrders = map[string]int{}
	w.OrdersPlayed = map[string]int{}
	w.ChampionPlayed = map[string]bool{}
	w.KnownTop = map[string]wireDecks{}
	for s, id := range w.Players {
		w.Hands[id] = cardList(t.hands[s].list())
		w.HandCounts[id] = int(t.hands[s].n)
		w.HandOrders[id] = t.hands[s].orders()
		w.OrdersPlayed[id] = int(t.ordersPlayed[s])
		w.ChampionPlayed[id] = t.championPlayed[s]
		w.KnownTop[id] = wireDecks{Troop: cardList(t.known[s][deckTroop]), Order: cardList(t.known[s][deckOrder])}
	}
	w.Decks = wireDecks{Troop: cardList(t.decks[deckTroop]), Order: cardList(t.decks[deckOrder])}
	w.TroopCount = len(t.decks[deckTroop])
	w.OrderCount = len(t.decks[deckOrder])
	w.Discard = cardList(t.discard)
	w.ScoutLeft = int(t.scoutLeft)
	w.ScoutDrawn = cardList(t.scoutDrawn)
	w.Passes = int(t.passes)
	w.WinnerID = seatName(w.Players, t.winner)
	w.WinReason = t.winReason
}

// tableFromWire rebuilds the rules core from a full (unfiltered) state and
// the current player.
func tableFromWire(w *wireState, current string) (table, error) {
	t := table{orders: w.Mode == ModeOrders, winner: noSeat}
	if len(w.Posts) != numPosts {
		return t, errors.New("borderwatch: state must have 9 posts")
	}
	seat := seatOf(w.Players, current)
	if seat < 0 {
		return t, errors.New("borderwatch: unknown current player")
	}
	t.current = int8(seat)
	ph := slices.Index(phaseNames[:], w.Phase)
	if ph < 0 {
		return t, fmt.Errorf("borderwatch: unknown phase %q", w.Phase)
	}
	t.phase = turnPhase(ph)
	t.turn = int32(w.Turn)
	t.seq = int32(w.Seq)
	for i, wp := range w.Posts {
		po := &t.posts[i]
		po.owner = int8(seatOf(w.Players, wp.Owner))
		po.blizzard = wp.Blizzard
		po.trench = wp.Trench
		for s, id := range w.Players {
			sd := &po.sides[s]
			for j := range sd.cards {
				sd.cards[j] = cardNone
			}
			cards, err := parseCards(wp.Sides[id].Cards)
			if err != nil {
				return t, err
			}
			if len(cards) > po.capacity() {
				return t, errors.New("borderwatch: side over capacity")
			}
			for j, c := range cards {
				if !c.placesOnSide() {
					return t, fmt.Errorf("borderwatch: %s cannot sit on a side", c)
				}
				sd.cards[j] = c
			}
			sd.n = int8(len(cards))
			sd.filledAt = int32(wp.Sides[id].FilledAt)
		}
	}
	for s, id := range w.Players {
		h := &t.hands[s]
		for j := range h.cards {
			h.cards[j] = cardNone
		}
		cards, err := parseCards(w.Hands[id])
		if err != nil {
			return t, err
		}
		if len(cards) > maxHand {
			return t, errors.New("borderwatch: hand too large")
		}
		for _, c := range cards {
			h.add(c)
		}
		t.ordersPlayed[s] = int8(w.OrdersPlayed[id])
		t.championPlayed[s] = w.ChampionPlayed[id]
		k := w.KnownTop[id]
		if t.known[s][deckTroop], err = parseCards(k.Troop); err != nil {
			return t, err
		}
		if t.known[s][deckOrder], err = parseCards(k.Order); err != nil {
			return t, err
		}
	}
	var err error
	if t.decks[deckTroop], err = parseCards(w.Decks.Troop); err != nil {
		return t, err
	}
	if t.decks[deckOrder], err = parseCards(w.Decks.Order); err != nil {
		return t, err
	}
	if t.discard, err = parseCards(w.Discard); err != nil {
		return t, err
	}
	if t.scoutDrawn, err = parseCards(w.ScoutDrawn); err != nil {
		return t, err
	}
	t.scoutLeft = int8(w.ScoutLeft)
	t.passes = int8(w.Passes)
	t.winner = int8(seatOf(w.Players, w.WinnerID))
	t.winReason = w.WinReason
	return t, nil
}

func seatOf(players []string, id string) int {
	return slices.Index(players, id)
}
