package bureaucracy

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// The wire types are state Data as stored in Postgres and sent to clients
// (shared/schemas/defs/bureaucracy_state.json). Every key is always present
// so clients see one stable shape; FilterState only blanks values.

// Phases of play.
const (
	// phaseOffer: the current player starts a round by passing a card from
	// their hand (section 4 step 1).
	phaseOffer = "offer"
	// phaseRespond: the current player received the card and either judges
	// the declaration or looks at the card to pass it on (step 2).
	phaseRespond = "respond"
	// phasePassOn: the current player looked at the card and must pass it to
	// a player not involved yet (step 2, Pass it on).
	phasePassOn = "pass_on"
	phaseOver   = "over"
)

// End reasons (section 8), plus the end of a table left with one player.
const (
	endSanction   = "sanction"
	endEmptyHand  = "empty_hand"
	endLastPlayer = "last_player"
)

// Verdicts a receiver can give when judging.
const (
	verdictTrue  = "true"
	verdictFalse = "false"
)

type wireCard struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
}

func cardWire(id int) wireCard { return wireCard{ID: id, Type: typeName(id)} }

// wirePass is one hand-off of the card in play, declared out loud.
type wirePass struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Declared string `json:"declared"`
}

// wireRound is the round in progress: the card travelling face down and
// the declarations made so far.
type wireRound struct {
	Number   int    `json:"number"`
	Starter  string `json:"starter"`
	Sender   string `json:"sender"`
	Receiver string `json:"receiver"`
	Declared string `json:"declared"`
	// Card is the card in play. Only the players in SeenBy may see it:
	// FilterState sets it to nil for everyone else.
	Card     *wireCard  `json:"card"`
	Involved []string   `json:"involved"`
	SeenBy   []string   `json:"seen_by"`
	Chain    []wirePass `json:"chain"`
}

// wireResolution is how the last round ended. Its card was revealed, so it
// is public.
type wireResolution struct {
	Number   int        `json:"number"`
	Card     wireCard   `json:"card"`
	Declared string     `json:"declared"`
	Sender   string     `json:"sender"`
	Judge    string     `json:"judge"`
	Verdict  string     `json:"verdict"`
	Correct  bool       `json:"correct"`
	Taker    string     `json:"taker"`
	Chain    []wirePass `json:"chain"`
}

type wireState struct {
	// Players still in the game, in seat order.
	Players   []string `json:"players"`
	Withdrawn []string `json:"withdrawn"`
	Phase     string   `json:"phase"`
	// DealSecret drives the deal and the turn timer's random choices
	// (dealrand). FilterState removes it for every viewer.
	DealSecret string `json:"deal_secret"`
	// Hands hold card ids; FilterState empties every hand but the viewer's.
	Hands      map[string][]wireCard `json:"hands"`
	HandCounts map[string]int        `json:"hand_counts"`
	// Trays are the Liability Trays: face up, public.
	Trays map[string][]wireCard `json:"trays"`
	// Removed holds the cards out of play unseen (the 2-player removal and
	// the hands of players who left). Always empty for clients.
	Removed      []wireCard      `json:"removed"`
	RemovedCount int             `json:"removed_count"`
	Round        *wireRound      `json:"round"`
	LastRound    *wireResolution `json:"last_round"`
	RoundsPlayed int             `json:"rounds_played"`
	LoserID      string          `json:"loser_id"`
	WinnerID     string          `json:"winner_id"`
	EndReason    string          `json:"end_reason"`
	// SanctionType is the dossier type of the four that ended the game.
	SanctionType string `json:"sanction_type"`
}

func decodeWire(data map[string]any) (wireState, error) {
	var w wireState
	raw, err := json.Marshal(data)
	if err != nil {
		return w, fmt.Errorf("bureaucracy: encode state: %w", err)
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return w, fmt.Errorf("bureaucracy: decode state: %w", err)
	}
	if len(w.Players) == 0 {
		return w, errors.New("bureaucracy: state has no players")
	}
	if w.Hands == nil {
		w.Hands = map[string][]wireCard{}
	}
	if w.HandCounts == nil {
		w.HandCounts = map[string]int{}
	}
	if w.Trays == nil {
		w.Trays = map[string][]wireCard{}
	}
	return w, nil
}

// encodeWire normalises w (counts, sorted hands, non-nil lists) and returns
// it as state Data.
func encodeWire(w *wireState) map[string]any {
	normalise(w)
	raw, err := json.Marshal(w)
	if err != nil {
		// Unreachable: wireState only holds JSON-safe types.
		panic(fmt.Sprintf("bureaucracy: encode state: %v", err))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("bureaucracy: decode state: %v", err))
	}
	return out
}

func normalise(w *wireState) {
	if w.Withdrawn == nil {
		w.Withdrawn = []string{}
	}
	if w.Removed == nil {
		w.Removed = []wireCard{}
	}
	for id, h := range w.Hands {
		if h == nil {
			h = []wireCard{}
		}
		slices.SortFunc(h, func(a, b wireCard) int { return a.ID - b.ID })
		w.Hands[id] = h
	}
	for id, t := range w.Trays {
		if t == nil {
			w.Trays[id] = []wireCard{}
		}
	}
	for _, id := range append(slices.Clone(w.Players), w.Withdrawn...) {
		if w.Hands[id] == nil {
			w.Hands[id] = []wireCard{}
		}
		if w.Trays[id] == nil {
			w.Trays[id] = []wireCard{}
		}
	}
	if r := w.Round; r != nil {
		if r.Involved == nil {
			r.Involved = []string{}
		}
		if r.SeenBy == nil {
			r.SeenBy = []string{}
		}
		if r.Chain == nil {
			r.Chain = []wirePass{}
		}
	}
	if lr := w.LastRound; lr != nil && lr.Chain == nil {
		lr.Chain = []wirePass{}
	}
}

// syncCounts writes hand_counts from the full hands. Only the rules call
// it: FilterState empties hands and keeps the counts.
func (w *wireState) syncCounts() {
	w.HandCounts = make(map[string]int, len(w.Hands))
	for id, h := range w.Hands {
		w.HandCounts[id] = len(h)
	}
}

// trayCount returns how many cards of type typ are in player's tray.
func (w *wireState) trayCount(player string, typ int) int {
	n := 0
	for _, c := range w.Trays[player] {
		if typeOf(c.ID) == typ {
			n++
		}
	}
	return n
}

func (w *wireState) active(player string) bool { return slices.Contains(w.Players, player) }

// uninvolved returns the players still in the game who have not held the
// card of the round in progress, in seat order starting after from.
func (w *wireState) uninvolved(from string) []string {
	if w.Round == nil {
		return nil
	}
	var out []string
	for _, id := range seatsAfter(w.Players, from) {
		if !slices.Contains(w.Round.Involved, id) {
			out = append(out, id)
		}
	}
	return out
}

// seatsAfter returns every other player in seat order, starting with the
// one seated after id. When id has left, the order starts at seat 0.
func seatsAfter(players []string, id string) []string {
	start := slices.Index(players, id)
	out := make([]string, 0, len(players))
	for k := 1; k <= len(players); k++ {
		p := players[(start+k+len(players))%len(players)]
		if p != id {
			out = append(out, p)
		}
	}
	return out
}

func removeCard(hand []wireCard, id int) ([]wireCard, bool) {
	i := slices.IndexFunc(hand, func(c wireCard) bool { return c.ID == id })
	if i < 0 {
		return hand, false
	}
	return slices.Delete(slices.Clone(hand), i, i+1), true
}
