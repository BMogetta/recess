package containmentprotocol

import (
	"encoding/json"
	"errors"
	"fmt"
)

// The wire types mirror state Data as stored in Postgres and sent to clients
// (shared/schemas/defs/containmentprotocol_state.json). Every key is always
// present so clients see one stable shape; FilterState only blanks values.

type wireCard struct {
	ID int `json:"id"`
	// Color is "" and Value 0 when the viewer cannot see the card.
	Color string `json:"color"`
	Value int    `json:"value"`
}

type wireKnowledge struct {
	Colors     []string `json:"colors"`
	Values     []int    `json:"values"`
	ColorClues []string `json:"color_clues"`
	ValueClue  int      `json:"value_clue"`
	Touched    bool     `json:"touched"`
}

type wireHandCard struct {
	wireCard
	Knowledge wireKnowledge `json:"knowledge"`
}

type wireClue struct {
	Turn         int            `json:"turn"`
	Giver        string         `json:"giver"`
	Target       string         `json:"target"`
	Kind         string         `json:"kind"`
	Color        string         `json:"color"`
	Value        int            `json:"value"`
	Touched      []int          `json:"touched"`
	NewlyTouched []int          `json:"newly_touched"`
	Chop         int            `json:"chop"`
	Stacks       map[string]int `json:"stacks"`
}

type wireLastAction struct {
	PlayerID  string    `json:"player_id"`
	Action    string    `json:"action"`
	Penalty   string    `json:"penalty,omitempty"`
	Target    string    `json:"target,omitempty"`
	Color     string    `json:"color,omitempty"`
	Value     int       `json:"value,omitempty"`
	Touched   []int     `json:"touched,omitempty"`
	Card      *wireCard `json:"card,omitempty"`
	Success   bool      `json:"success"`
	Fault     bool      `json:"fault"`
	BonusClue bool      `json:"bonus_clue"`
	Drew      bool      `json:"drew"`
}

type wireState struct {
	Players        []string                  `json:"players"`
	Variant        string                    `json:"variant"`
	Colors         []string                  `json:"colors"`
	Hands          map[string][]wireHandCard `json:"hands"`
	Deck           []wireCard                `json:"deck"`
	DeckCount      int                       `json:"deck_count"`
	Stacks         map[string]int            `json:"stacks"`
	Discard        []wireCard                `json:"discard"`
	Clues          int                       `json:"clues"`
	MaxClues       int                       `json:"max_clues"`
	Faults         int                       `json:"faults"`
	MaxFaults      int                       `json:"max_faults"`
	Turn           int                       `json:"turn"`
	FinalRound     bool                      `json:"final_round"`
	FinalTurnsLeft int                       `json:"final_turns_left"`
	Phase          string                    `json:"phase"`
	Outcome        string                    `json:"outcome"`
	EndReason      string                    `json:"end_reason"`
	Score          int                       `json:"score"`
	MaxScore       int                       `json:"max_score"`
	ClueLog        []wireClue                `json:"clue_log"`
	LastAction     *wireLastAction           `json:"last_action"`
	DealSecret     string                    `json:"deal_secret"`
}

// Phases stored in state Data.
const (
	phasePlaying  = "playing"
	phaseGameOver = "game_over"
)

// Action names in payloads and last_action.
const (
	ActionClue    = "clue"
	ActionPlay    = "play"
	ActionDiscard = "discard"
	ActionTimeout = "timeout"
)

var actionNames = map[int]string{actClue: ActionClue, actPlay: ActionPlay, actDiscard: ActionDiscard, actTimeout: ActionTimeout}

func decodeWire(data map[string]any) (wireState, error) {
	var w wireState
	raw, err := json.Marshal(data)
	if err != nil {
		return w, fmt.Errorf("containmentprotocol: encode state: %w", err)
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return w, fmt.Errorf("containmentprotocol: decode state: %w", err)
	}
	if len(w.Players) < minPlayers {
		return w, errors.New("containmentprotocol: state has no players")
	}
	return w, nil
}

func encodeWire(w *wireState) map[string]any {
	raw, err := json.Marshal(w)
	if err != nil {
		// Unreachable: wireState only holds JSON-safe types.
		panic(fmt.Sprintf("containmentprotocol: encode state: %v", err))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("containmentprotocol: decode state: %v", err))
	}
	return out
}

func cardToWire(c Card) wireCard {
	if c.hidden() {
		return wireCard{ID: c.ID}
	}
	return wireCard{ID: c.ID, Color: c.Color.String(), Value: int(c.Value)}
}

func cardFromWire(w wireCard) (Card, error) {
	if w.Color == "" || w.Value == 0 {
		return Card{ID: w.ID, Color: noColor}, nil
	}
	c, ok := parseColor(w.Color)
	if !ok || w.Value < 1 || w.Value > maxValue {
		return Card{}, fmt.Errorf("containmentprotocol: invalid card %q %d", w.Color, w.Value)
	}
	return Card{ID: w.ID, Color: c, Value: int8(w.Value)}, nil
}

func knowledgeToWire(k Knowledge, colors int) wireKnowledge {
	out := wireKnowledge{Colors: []string{}, Values: []int{}, ColorClues: []string{}, ValueClue: int(k.ValueClue), Touched: k.Touched}
	for _, c := range k.Colors.list(colors) {
		out.Colors = append(out.Colors, c.String())
	}
	for _, v := range k.Values.list() {
		out.Values = append(out.Values, int(v))
	}
	for _, c := range k.ColorClues.list(colors) {
		out.ColorClues = append(out.ColorClues, c.String())
	}
	return out
}

func knowledgeFromWire(w wireKnowledge) (Knowledge, error) {
	k := Knowledge{ValueClue: int8(w.ValueClue), Touched: w.Touched}
	for _, s := range w.Colors {
		c, ok := parseColor(s)
		if !ok {
			return k, fmt.Errorf("containmentprotocol: invalid color %q", s)
		}
		k.Colors |= colorBit(c)
	}
	for _, s := range w.ColorClues {
		c, ok := parseColor(s)
		if !ok {
			return k, fmt.Errorf("containmentprotocol: invalid color %q", s)
		}
		k.ColorClues |= colorBit(c)
	}
	for _, v := range w.Values {
		if v < 1 || v > maxValue {
			return k, fmt.Errorf("containmentprotocol: invalid value %d", v)
		}
		k.Values |= valueBit(int8(v))
	}
	return k, nil
}

func colorList(n int) []string {
	out := make([]string, n)
	for c := 0; c < n; c++ {
		out[c] = Color(c).String()
	}
	return out
}

func stacksToWire(s [numColors]int8, n int) map[string]int {
	out := make(map[string]int, n)
	for c := 0; c < n; c++ {
		out[Color(c).String()] = int(s[c])
	}
	return out
}

func stacksFromWire(m map[string]int) ([numColors]int8, error) {
	var out [numColors]int8
	for name, v := range m {
		c, ok := parseColor(name)
		if !ok || v < 0 || v > maxValue {
			return out, fmt.Errorf("containmentprotocol: invalid stack %q=%d", name, v)
		}
		out[c] = int8(v)
	}
	return out, nil
}

func seatOf(players []string, id string) int {
	for i, p := range players {
		if p == id {
			return i
		}
	}
	return -1
}

// tableFromWire converts state Data into a table. currentID is the engine
// state's current player.
func tableFromWire(w *wireState, currentID string) (*table, error) {
	n := len(w.Colors)
	if n != 5 && n != 6 {
		return nil, fmt.Errorf("containmentprotocol: %d colors in play", n)
	}
	t := &table{
		NumColors:      n,
		Hands:          make([][]HandCard, len(w.Players)),
		DeckCount:      w.DeckCount,
		Clues:          w.Clues,
		Faults:         w.Faults,
		Turn:           w.Turn,
		FinalTurnsLeft: -1,
		Over:           w.Phase == phaseGameOver,
		Outcome:        w.Outcome,
		EndReason:      w.EndReason,
	}
	if w.FinalRound {
		t.FinalTurnsLeft = w.FinalTurnsLeft
	}
	t.Current = seatOf(w.Players, currentID)
	if t.Current < 0 {
		t.Current = 0
	}
	for p, id := range w.Players {
		for _, wc := range w.Hands[id] {
			c, err := cardFromWire(wc.wireCard)
			if err != nil {
				return nil, err
			}
			k, err := knowledgeFromWire(wc.Knowledge)
			if err != nil {
				return nil, err
			}
			t.Hands[p] = append(t.Hands[p], HandCard{Card: c, Know: k})
		}
	}
	for _, wc := range w.Deck {
		c, err := cardFromWire(wc)
		if err != nil {
			return nil, err
		}
		t.Deck = append(t.Deck, c)
	}
	for _, wc := range w.Discard {
		c, err := cardFromWire(wc)
		if err != nil {
			return nil, err
		}
		t.Discard = append(t.Discard, c)
	}
	var err error
	if t.Stacks, err = stacksFromWire(w.Stacks); err != nil {
		return nil, err
	}
	for _, wc := range w.ClueLog {
		rec := ClueRecord{
			Turn: wc.Turn, Giver: seatOf(w.Players, wc.Giver), Target: seatOf(w.Players, wc.Target),
			Kind: wc.Kind, Color: noColor, Value: int8(wc.Value), Chop: wc.Chop,
			Touched: append([]int(nil), wc.Touched...), Newly: append([]int(nil), wc.NewlyTouched...),
		}
		if wc.Color != "" {
			rec.Color, _ = parseColor(wc.Color)
		}
		if rec.Stacks, err = stacksFromWire(wc.Stacks); err != nil {
			return nil, err
		}
		t.Log = append(t.Log, rec)
	}
	return t, nil
}

// writeTable stores t into w. The full (unfiltered) table keeps every hidden
// value; FilterState removes them per viewer.
func writeTable(w *wireState, t *table) {
	n := t.NumColors
	w.Colors = colorList(n)
	w.Hands = make(map[string][]wireHandCard, len(w.Players))
	for p, id := range w.Players {
		hand := make([]wireHandCard, 0, len(t.Hands[p]))
		for _, hc := range t.Hands[p] {
			hand = append(hand, wireHandCard{wireCard: cardToWire(hc.Card), Knowledge: knowledgeToWire(hc.Know, n)})
		}
		w.Hands[id] = hand
	}
	w.Deck = make([]wireCard, 0, len(t.Deck))
	for _, c := range t.Deck {
		w.Deck = append(w.Deck, cardToWire(c))
	}
	w.DeckCount = t.DeckCount
	w.Stacks = stacksToWire(t.Stacks, n)
	w.Discard = make([]wireCard, 0, len(t.Discard))
	for _, c := range t.Discard {
		w.Discard = append(w.Discard, cardToWire(c))
	}
	w.Clues, w.MaxClues = t.Clues, maxClues
	w.Faults, w.MaxFaults = t.Faults, maxFaults
	w.Turn = t.Turn
	w.FinalRound = t.FinalTurnsLeft >= 0
	w.FinalTurnsLeft = 0
	if w.FinalRound {
		w.FinalTurnsLeft = t.FinalTurnsLeft
	}
	w.Phase = phasePlaying
	if t.Over {
		w.Phase = phaseGameOver
	}
	w.Outcome = t.Outcome
	w.EndReason = t.EndReason
	w.Score = t.score()
	w.MaxScore = t.maxScore()
	w.ClueLog = make([]wireClue, 0, len(t.Log))
	for _, rec := range t.Log {
		wc := wireClue{
			Turn: rec.Turn, Giver: w.Players[rec.Giver], Target: w.Players[rec.Target], Kind: rec.Kind,
			Color: rec.Color.String(), Value: int(rec.Value), Chop: rec.Chop,
			Touched: append([]int{}, rec.Touched...), NewlyTouched: append([]int{}, rec.Newly...),
			Stacks: stacksToWire(rec.Stacks, n),
		}
		w.ClueLog = append(w.ClueLog, wc)
	}
	w.LastAction = nil
	if l := t.Last; l != nil {
		la := &wireLastAction{
			PlayerID: w.Players[l.Seat], Action: actionNames[l.Kind], Penalty: l.Penalty,
			Color: l.Color.String(), Value: int(l.Value), Touched: append([]int(nil), l.Touched...),
			Success: l.Success, Fault: l.Fault, BonusClue: l.BonusClue, Drew: l.Drew,
		}
		if l.Target >= 0 {
			la.Target = w.Players[l.Target]
		}
		if l.Kind == actPlay || l.Kind == actDiscard {
			c := cardToWire(l.Card)
			la.Card = &c
		}
		w.LastAction = la
	}
}
