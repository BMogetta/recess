package forgedprovenance

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// The wire types are state Data as stored in Postgres and sent to clients
// (shared/schemas/defs/forgedprovenance_state.json). Every key is always
// present so clients see one stable shape; FilterState only blanks values
// (and drops the deal secret).

// Phases of play.
const (
	// phaseOpening: every live player places one tile at the same time
	// (section 5.1 step 1). The only simultaneous phase.
	phaseOpening = "opening"
	// phasePlacement: the current player adds a tile or opens the bidding
	// (section 5.1 steps 2 to 4).
	phasePlacement = "placement"
	// phaseBidding: the current player raises or passes (section 5.2).
	phaseBidding = "bidding"
	// phaseAppraisal: the appraiser reveals the top tile of a rival's stack
	// (section 5.3). Their own stack is revealed when the phase starts.
	phaseAppraisal = "appraisal"
	// phaseDiscard: the appraiser found their own Cursed Forgery and
	// chooses, in secret, which tile to lose (section 6).
	phaseDiscard = "discard"
	// phaseChooseStarter: the appraiser was eliminated by their own Cursed
	// Forgery and chooses who starts the next round (section 7).
	phaseChooseStarter = "choose_starter"
	phaseOver          = "over"
)

// Tiles.
const (
	tileRelic   = "relic"
	tileForgery = "forgery"
)

// End reasons (section 8).
const (
	endSeals      = "seals"
	endLastPlayer = "last_player"
)

const (
	relicsPerPlayer = 3
	tilesPerPlayer  = relicsPerPlayer + 1
	sealsToWin      = 2
)

// identities are the six cosmetic dealer identities, by seat (section 2).
var identities = []string{"archivist", "restorer", "broker", "smuggler", "curator", "patron"}

// wireReveal is one tile turned face up during an appraisal. Revealed
// tiles are public.
type wireReveal struct {
	Owner string `json:"owner"`
	Tile  string `json:"tile"`
}

// wireBid is one call of the auction: an amount, or 0 for a pass.
type wireBid struct {
	Player string `json:"player"`
	Amount int    `json:"amount"`
}

// wireAppraisal is how the last appraisal ended.
type wireAppraisal struct {
	Round     int          `json:"round"`
	Appraiser string       `json:"appraiser"`
	Bid       int          `json:"bid"`
	Reveals   []wireReveal `json:"reveals"`
	Success   bool         `json:"success"`
	// ForgeryOwner is the owner of the Cursed Forgery that stopped a failed
	// appraisal.
	ForgeryOwner string `json:"forgery_owner"`
	// Lost is set once the appraiser has lost a tile for the failure.
	Lost bool `json:"lost"`
	// LostTile is which tile was lost. Only the appraiser may see it:
	// FilterState blanks it for everyone else.
	LostTile   string `json:"lost_tile"`
	Eliminated bool   `json:"eliminated"`
}

type wireState struct {
	// Players are the players still at the table (eliminated ones
	// included), in seat order. A player who leaves is removed.
	Players    []string          `json:"players"`
	Identities map[string]string `json:"identities"`
	Eliminated []string          `json:"eliminated"`
	Withdrawn  []string          `json:"withdrawn"`
	Phase      string            `json:"phase"`
	Round      int               `json:"round"`
	Starter    string            `json:"starter"`
	// DealSecret drives the server's random choices (the random tile loss,
	// the timer's tile picks) through dealrand. FilterState drops it.
	DealSecret string `json:"deal_secret"`
	// Hands and Stacks hold tiles; FilterState empties every player's but
	// the viewer's. A stack lists its face-down tiles bottom to top.
	Hands  map[string][]string `json:"hands"`
	Stacks map[string][]string `json:"stacks"`
	// Public counts: tiles in hand, face-down tiles in the stack, tiles
	// owned, Authentication Seals.
	HandCounts  map[string]int `json:"hand_counts"`
	StackCounts map[string]int `json:"stack_counts"`
	TileCounts  map[string]int `json:"tile_counts"`
	Seals       map[string]int `json:"seals"`
	// Placed lists who has placed their opening tile. Commits are held by
	// the runtime until everyone has placed, so clients see it empty.
	Placed []string `json:"placed"`
	// Bid is the highest bid, by Bidder; Passed are out of this bidding.
	Bid    int       `json:"bid"`
	Bidder string    `json:"bidder"`
	Passed []string  `json:"passed"`
	Bids   []wireBid `json:"bids"`
	// Appraiser performs the appraisal and, in phaseChooseStarter, picks
	// the next starting player.
	Appraiser     string         `json:"appraiser"`
	Reveals       []wireReveal   `json:"reveals"`
	LastAppraisal *wireAppraisal `json:"last_appraisal"`
	WinnerID      string         `json:"winner_id"`
	EndReason     string         `json:"end_reason"`
}

func decodeWire(data map[string]any) (wireState, error) {
	var w wireState
	raw, err := json.Marshal(data)
	if err != nil {
		return w, fmt.Errorf("forgedprovenance: encode state: %w", err)
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return w, fmt.Errorf("forgedprovenance: decode state: %w", err)
	}
	if len(w.Players) == 0 {
		return w, errors.New("forgedprovenance: state has no players")
	}
	normalise(&w)
	return w, nil
}

// encodeWire normalises w (counts, non-nil lists) and returns it as state
// Data.
func encodeWire(w *wireState) map[string]any {
	normalise(w)
	raw, err := json.Marshal(w)
	if err != nil {
		// Unreachable: wireState only holds JSON-safe types.
		panic(fmt.Sprintf("forgedprovenance: encode state: %v", err))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("forgedprovenance: decode state: %v", err))
	}
	return out
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func normalise(w *wireState) {
	w.Eliminated = nonNil(w.Eliminated)
	w.Withdrawn = nonNil(w.Withdrawn)
	w.Placed = nonNil(w.Placed)
	w.Passed = nonNil(w.Passed)
	w.Bids = nonNil(w.Bids)
	w.Reveals = nonNil(w.Reveals)
	if w.Identities == nil {
		w.Identities = map[string]string{}
	}
	for _, m := range []*map[string][]string{&w.Hands, &w.Stacks} {
		if *m == nil {
			*m = map[string][]string{}
		}
	}
	for _, m := range []*map[string]int{&w.HandCounts, &w.StackCounts, &w.TileCounts, &w.Seals} {
		if *m == nil {
			*m = map[string]int{}
		}
	}
	for _, id := range append(slices.Clone(w.Players), w.Withdrawn...) {
		w.Hands[id] = nonNil(w.Hands[id])
		w.Stacks[id] = nonNil(w.Stacks[id])
		if _, ok := w.HandCounts[id]; !ok {
			w.HandCounts[id] = 0
		}
		if _, ok := w.StackCounts[id]; !ok {
			w.StackCounts[id] = 0
		}
		if _, ok := w.TileCounts[id]; !ok {
			w.TileCounts[id] = 0
		}
		if _, ok := w.Seals[id]; !ok {
			w.Seals[id] = 0
		}
	}
	if a := w.LastAppraisal; a != nil {
		a.Reveals = nonNil(a.Reveals)
	}
}

// syncCounts writes the public counts from the full hands and stacks. Only
// the rules call it: FilterState empties hands and stacks and keeps the
// counts.
func (w *wireState) syncCounts() {
	for _, id := range w.Players {
		revealed := 0
		for _, r := range w.Reveals {
			if r.Owner == id {
				revealed++
			}
		}
		w.HandCounts[id] = len(w.Hands[id])
		w.StackCounts[id] = len(w.Stacks[id])
		w.TileCounts[id] = len(w.Hands[id]) + len(w.Stacks[id]) + revealed
	}
}

func (w *wireState) eliminated(p string) bool { return slices.Contains(w.Eliminated, p) }

// live reports whether p still plays: seated and not eliminated.
func (w *wireState) live(p string) bool {
	return slices.Contains(w.Players, p) && !w.eliminated(p)
}

// livePlayers returns the players still playing, in seat order.
func (w *wireState) livePlayers() []string {
	out := make([]string, 0, len(w.Players))
	for _, p := range w.Players {
		if !w.eliminated(p) {
			out = append(out, p)
		}
	}
	return out
}

// nextLive returns the first live player seated after p, going clockwise.
// p itself counts last, so a lone live p returns p. When p is no longer
// seated, seats is the seat order p was part of.
func nextLive(w *wireState, seats []string, p string) string {
	start := slices.Index(seats, p)
	for k := 1; k <= len(seats); k++ {
		q := seats[(start+k+len(seats))%len(seats)]
		if w.live(q) {
			return q
		}
	}
	return ""
}

// tableTotal is the number of face-down tiles in every stack plus those
// already revealed this round: the most a bid may name. It reads the public
// counts, so it is the same on a filtered view.
func (w *wireState) tableTotal() int {
	n := len(w.Reveals)
	for _, p := range w.Players {
		n += w.StackCounts[p]
	}
	return n
}

func count(tiles []string, tile string) int {
	n := 0
	for _, t := range tiles {
		if t == tile {
			n++
		}
	}
	return n
}

// removeTile removes one tile of kind tile from tiles.
func removeTile(tiles []string, tile string) ([]string, bool) {
	i := slices.Index(tiles, tile)
	if i < 0 {
		return tiles, false
	}
	return slices.Delete(slices.Clone(tiles), i, i+1), true
}

// sortedHand orders a hand relics first: a hand is a set, never an order a
// rival could read anything from.
func sortedHand(tiles []string) []string {
	out := make([]string, 0, len(tiles))
	for range count(tiles, tileRelic) {
		out = append(out, tileRelic)
	}
	for range count(tiles, tileForgery) {
		out = append(out, tileForgery)
	}
	return out
}
