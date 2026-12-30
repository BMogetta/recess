package containmentprotocol

import (
	"errors"
	"fmt"
)

// Knowledge is what the table publicly knows about one card from the clues
// it received (section 5.1). It belongs to the card and moves with it.
type Knowledge struct {
	// Colors and Values still possible given every clue so far.
	Colors colorMask
	Values valueMask
	// ColorClues are the colors named by clues that pointed at this card;
	// ValueClue is the value named by a clue that pointed at it (0 if none).
	ColorClues colorMask
	ValueClue  int8
	// Touched is set once any clue pointed at the card.
	Touched bool
}

// HandCard is a card in a hand with its clue knowledge.
type HandCard struct {
	Card
	Know Knowledge
}

// Clue kinds.
const (
	clueColor = "color"
	clueValue = "value"
)

// ClueRecord is the public record of one clue. Besides the clue itself it
// keeps what the bot conventions need to read it later: the cards it pointed
// at for the first time, the target's oldest untouched card before the clue
// and the stack heights when it was given.
type ClueRecord struct {
	Turn   int
	Giver  int
	Target int
	Kind   string
	Color  Color
	Value  int8
	// Touched lists the IDs of every card the clue pointed at; Newly the ones
	// no earlier clue had touched. Chop is the target's oldest untouched card
	// before the clue (-1 if every card was touched).
	Touched []int
	Newly   []int
	Chop    int
	Stacks  [numColors]int8
}

// action kinds.
const (
	actClue = iota
	actPlay
	actDiscard
	actTimeout
)

type action struct {
	Kind    int
	Target  int // seat, for clues
	Color   Color
	Value   int8
	CardID  int
	Penalty string
}

// Outcomes and end reasons stored in state.
const (
	outcomeVictory   = "victory"
	outcomeDefeat    = "defeat"
	outcomeCompleted = "completed"

	reasonAllStacks  = "all_stacks_complete"
	reasonThirdFault = "third_fault"
	reasonDeckOut    = "deck_exhausted"
	reasonAbandoned  = "abandoned"
)

// lastAction describes the latest action for the UI.
type lastAction struct {
	Seat      int
	Kind      int
	Penalty   string
	Target    int
	Color     Color
	Value     int8
	Touched   []int
	Card      Card
	Success   bool
	Fault     bool
	BonusClue bool
	Drew      bool
}

// table is the typed game state. The engine and the bot both work on it.
type table struct {
	NumColors int
	Hands     [][]HandCard
	Deck      []Card
	// DeckCount equals len(Deck) on the server. Views built for a player
	// have no Deck and keep only the count.
	DeckCount int
	Stacks    [numColors]int8
	Discard   []Card
	Clues     int
	Faults    int
	Current   int
	Turn      int
	// FinalTurnsLeft is -1 until the deck runs out, then the number of turns
	// left in the final round (section 4).
	FinalTurnsLeft int
	Over           bool
	Outcome        string
	EndReason      string
	Log            []ClueRecord
	Last           *lastAction
}

func newTable(players, colors int, deck []Card) *table {
	t := &table{
		NumColors:      colors,
		Hands:          make([][]HandCard, players),
		Clues:          maxClues,
		FinalTurnsLeft: -1,
	}
	size := handSize(players)
	for p := 0; p < players; p++ {
		t.Hands[p] = make([]HandCard, 0, size)
		for k := 0; k < size; k++ {
			t.Hands[p] = append(t.Hands[p], HandCard{Card: deck[0], Know: t.freshKnowledge()})
			deck = deck[1:]
		}
	}
	t.Deck = deck
	t.DeckCount = len(deck)
	return t
}

func (t *table) freshKnowledge() Knowledge {
	return Knowledge{Colors: allColors(t.NumColors), Values: allValues}
}

func (t *table) players() int { return len(t.Hands) }

func (t *table) maxScore() int { return t.NumColors * maxValue }

func (t *table) score() int {
	if t.Outcome == outcomeDefeat {
		return 0
	}
	return t.stackTotal()
}

func (t *table) stackTotal() int {
	s := 0
	for c := 0; c < t.NumColors; c++ {
		s += int(t.Stacks[c])
	}
	return s
}

func (t *table) clone() *table {
	c := *t
	c.Hands = make([][]HandCard, len(t.Hands))
	for p, h := range t.Hands {
		c.Hands[p] = append([]HandCard(nil), h...)
	}
	c.Deck = append([]Card(nil), t.Deck...)
	c.Discard = append([]Card(nil), t.Discard...)
	c.Log = append([]ClueRecord(nil), t.Log...)
	if t.Last != nil {
		l := *t.Last
		c.Last = &l
	}
	return &c
}

// cardIndex returns the position of card id in seat p's hand, or -1.
func (t *table) cardIndex(p, id int) int {
	for i, hc := range t.Hands[p] {
		if hc.ID == id {
			return i
		}
	}
	return -1
}

// chop returns the index of seat p's oldest card no clue has touched, or -1.
func (t *table) chop(p int) int {
	for i, hc := range t.Hands[p] {
		if !hc.Know.Touched {
			return i
		}
	}
	return -1
}

// clueMatches reports whether a clue points at card c. In Advanced Mode a
// multicolor card matches every color clue (section 6).
func clueMatches(kind string, color Color, value int8, c Card) bool {
	if kind == clueValue {
		return c.Value == value
	}
	return c.Color == color || c.Color == Multi
}

// validate checks that seat p may take action a now (section 5).
func (t *table) validate(p int, a action) error {
	if t.Over {
		return errors.New("the game is over")
	}
	switch a.Kind {
	case actClue:
		if t.Clues <= 0 {
			return errors.New("no scan tokens left to give a clue")
		}
		if a.Target == p {
			return errors.New("you cannot give a clue to yourself")
		}
		if a.Target < 0 || a.Target >= t.players() {
			return errors.New("the clue target is not in this game")
		}
		if a.Value == 0 {
			// A color clue names one of the 5 standard colors. Multicolor
			// cannot be named (section 6, strict rule).
			if a.Color < 0 || a.Color >= White+1 || int(a.Color) >= t.NumColors {
				return fmt.Errorf("%q cannot be named in a clue", a.Color.String())
			}
		} else if a.Value < 1 || a.Value > maxValue {
			return errors.New("a value clue names a value from 1 to 5")
		}
		kind, color, value := a.clue()
		for _, hc := range t.Hands[a.Target] {
			if hc.hidden() {
				// Views without the target's cards cannot check the
				// clue; only the server-side table validates moves.
				return nil
			}
			if clueMatches(kind, color, value, hc.Card) {
				return nil
			}
		}
		return errors.New("a clue must point out at least one card")
	case actDiscard:
		if t.Clues >= maxClues {
			return errors.New("you cannot discard while all 8 scan tokens are in the supply")
		}
		fallthrough
	case actPlay:
		if t.cardIndex(p, a.CardID) < 0 {
			return errors.New("that card is not in your hand")
		}
		return nil
	case actTimeout:
		return nil
	}
	return errors.New("unknown action")
}

func (a action) clue() (kind string, color Color, value int8) {
	if a.Value != 0 {
		return clueValue, noColor, a.Value
	}
	return clueColor, a.Color, 0
}

// apply performs a validated action for seat p, then advances the turn and
// checks the end conditions (sections 4, 5 and 8).
func (t *table) apply(p int, a action) {
	finalBefore := t.FinalTurnsLeft > 0
	t.Last = &lastAction{Seat: p, Kind: a.Kind, Penalty: a.Penalty, Target: -1, Color: noColor}
	switch a.Kind {
	case actClue:
		t.giveClue(p, a)
	case actPlay:
		t.playCard(p, a.CardID)
	case actDiscard:
		t.discardCard(p, a.CardID)
	case actTimeout:
		if a.Penalty != penaltyLoseGame {
			t.apply(p, t.timeoutAction(p))
			t.Last.Penalty = penaltyLoseTurn
			return
		}
		t.finish(outcomeDefeat, reasonAbandoned)
	}
	t.Turn++
	if t.Over {
		return
	}
	if t.Faults >= maxFaults {
		t.finish(outcomeDefeat, reasonThirdFault)
		return
	}
	if t.stackTotal() == t.maxScore() {
		t.finish(outcomeVictory, reasonAllStacks)
		return
	}
	if finalBefore {
		t.FinalTurnsLeft--
		if t.FinalTurnsLeft == 0 {
			t.finish(outcomeCompleted, reasonDeckOut)
			return
		}
	} else if t.FinalTurnsLeft < 0 && t.DeckCount == 0 {
		t.FinalTurnsLeft = t.players()
	}
	t.Current = (p + 1) % t.players()
}

func (t *table) finish(outcome, reason string) {
	t.Over = true
	t.Outcome = outcome
	t.EndReason = reason
}

func (t *table) giveClue(p int, a action) {
	kind, color, value := a.clue()
	rec := ClueRecord{
		Turn: t.Turn, Giver: p, Target: a.Target, Kind: kind, Color: color, Value: value,
		Touched: []int{}, Newly: []int{}, Chop: -1, Stacks: t.Stacks,
	}
	if ci := t.chop(a.Target); ci >= 0 {
		rec.Chop = t.Hands[a.Target][ci].ID
	}
	hand := t.Hands[a.Target]
	for i := range hand {
		hc := &hand[i]
		match := clueMatches(kind, color, value, hc.Card)
		hc.Know.applyClue(kind, color, value, match, t.NumColors)
		if match {
			rec.Touched = append(rec.Touched, hc.ID)
			if !hc.Know.Touched {
				rec.Newly = append(rec.Newly, hc.ID)
			}
			hc.Know.Touched = true
		}
	}
	t.Clues--
	t.Log = append(t.Log, rec)
	t.Last.Target = a.Target
	t.Last.Color = color
	t.Last.Value = value
	t.Last.Touched = rec.Touched
}

// applyClue narrows a card's knowledge after a clue that matched it or not.
// A color clue also covers multicolor cards (section 6).
func (k *Knowledge) applyClue(kind string, color Color, value int8, match bool, colors int) {
	if kind == clueValue {
		if match {
			k.Values &= valueBit(value)
			k.ValueClue = value
		} else {
			k.Values &^= valueBit(value)
		}
		return
	}
	named := colorBit(color)
	if colors > int(Multi) {
		named |= colorBit(Multi)
	}
	if match {
		k.Colors &= named
		k.ColorClues |= colorBit(color)
	} else {
		k.Colors &^= named
	}
}

func (t *table) removeCard(p, id int) Card {
	i := t.cardIndex(p, id)
	c := t.Hands[p][i].Card
	t.Hands[p] = append(t.Hands[p][:i], t.Hands[p][i+1:]...)
	return c
}

// draw moves the top deck card to the newest end of seat p's hand.
func (t *table) draw(p int) {
	if t.DeckCount == 0 {
		return
	}
	var c Card
	if len(t.Deck) > 0 {
		c = t.Deck[0]
		t.Deck = t.Deck[1:]
	} else {
		// A view without the deck: the drawn card is unknown.
		c = Card{ID: -1, Color: noColor}
	}
	t.DeckCount--
	t.Hands[p] = append(t.Hands[p], HandCard{Card: c, Know: t.freshKnowledge()})
	t.Last.Drew = true
}

func (t *table) playable(c Card) bool {
	return t.Stacks[c.Color] == c.Value-1
}

func (t *table) playCard(p, id int) {
	c := t.removeCard(p, id)
	t.Last.Card = c
	if t.playable(c) {
		t.Stacks[c.Color] = c.Value
		t.Last.Success = true
		if c.Value == maxValue && t.Clues < maxClues {
			t.Clues++
			t.Last.BonusClue = true
		}
	} else {
		t.Discard = append(t.Discard, c)
		t.Faults++
		t.Last.Fault = true
	}
	t.draw(p)
}

func (t *table) discardCard(p, id int) {
	c := t.removeCard(p, id)
	t.Last.Card = c
	t.Discard = append(t.Discard, c)
	if t.Clues < maxClues {
		t.Clues++
	}
	t.draw(p)
}

// timeoutAction is the automatic action of a player who ran out of time
// under the lose_turn penalty: discard the oldest untouched card (the oldest
// card if all were touched), or, with all 8 scan tokens in the supply, tell
// the next player the value of their oldest card. Both are always legal.
func (t *table) timeoutAction(p int) action {
	if t.Clues < maxClues {
		i := t.chop(p)
		if i < 0 {
			i = 0
		}
		return action{Kind: actDiscard, CardID: t.Hands[p][i].ID}
	}
	next := (p + 1) % t.players()
	return action{Kind: actClue, Target: next, Value: t.Hands[next][0].Value}
}
