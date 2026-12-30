package containmentprotocol

// Rule-based bot policy.
//
// Cooperative play rewards predictable teammates more than deep search, so
// the bot follows a small set of conventions that every bot (and a human who
// reads docs/games/containment-protocol.md) can rely on. The policy only
// reads a view: a table where the bot's own cards are hidden and the deck is
// empty. Everything it uses is public or visible to its seat.
//
// # Reading a clue
//
// The focus of a clue is the target's oldest untouched card (the chop) when
// the clue touches it for the first time, otherwise the newest card the clue
// touched for the first time. A focus that is not the chop is a play clue:
// the card was playable when the clue was given, so it is one of the
// identities its knowledge allows whose value was "stack + 1" at that
// moment. A chop focus reads the same way unless the clue named the value 5
// or no identity the card allows was playable then: that is a save, which
// only protects the card from discards. A clue that touches no new card
// means nothing beyond its information.
//
// # Choosing an action
//
//  1. Save the next player's chop when it is critical (the last copy of a card
//     still needed, every 5 included) and that player has nothing to play.
//  2. Play a card known to be playable: either every identity the bot's
//     knowledge and card counting allow is playable, or it is the focus of a
//     play clue whose candidates are all still playable.
//  3. Give the best play clue: its focus must be playable now and not a copy
//     of a card already clued elsewhere. Extra useful cards touched add value,
//     trash touched costs.
//  4. Save a critical chop or a 2 of a later player.
//  5. In the final round, with at most 1 fault, gamble on the card most likely
//     to be playable (a fault no longer costs score unless it is the 3rd).
//  6. Discard: known trash first, otherwise the chop, otherwise the touched
//     card least likely to matter.
//  7. With all 8 scan tokens (no discard allowed) give the least harmful clue.

// identity is a card color and value.
type identity struct {
	Color Color
	Value int8
}

// counts holds a number per identity.
type counts [numColors][maxValue + 1]int8

// clueKind is how the conventions read a clue.
type clueKind int

const (
	clueNone clueKind = iota
	cluePlay
	clueSave
)

// decision is the policy's chosen action plus why, for tests and logs.
type decision struct {
	Action action
	Reason string
}

// viewFor returns what seat me sees: its own cards hidden and no deck.
func viewFor(t *table, me int) *table {
	v := t.clone()
	v.Deck = nil
	for i := range v.Hands[me] {
		v.Hands[me][i].Color = noColor
		v.Hands[me][i].Value = 0
	}
	return v
}

// discarded counts the discard pile.
func (t *table) discarded() counts {
	var d counts
	for _, c := range t.Discard {
		d[c.Color][c.Value]++
	}
	return d
}

// unseen counts the copies of each identity seat me cannot see: neither on a
// stack, in the discard pile, nor in another player's hand.
func (t *table) unseen(me int) counts {
	var u counts
	for c := Color(0); int(c) < t.NumColors; c++ {
		for v := int8(1); v <= maxValue; v++ {
			n := int8(copiesPerValue[v])
			if v <= t.Stacks[c] {
				n--
			}
			u[c][v] = n
		}
	}
	for _, c := range t.Discard {
		u[c.Color][c.Value]--
	}
	for p, h := range t.Hands {
		if p == me {
			continue
		}
		for _, hc := range h {
			if !hc.hidden() {
				u[hc.Color][hc.Value]--
			}
		}
	}
	return u
}

func (t *table) isPlayable(id identity) bool { return t.Stacks[id.Color] == id.Value-1 }

// isTrash reports whether a card can never be played: already on its stack,
// or a lower value of its color has no copy left.
func (t *table) isTrash(id identity, disc counts) bool {
	if id.Value <= t.Stacks[id.Color] {
		return true
	}
	for v := t.Stacks[id.Color] + 1; v < id.Value; v++ {
		if int(disc[id.Color][v]) >= copiesPerValue[v] {
			return true
		}
	}
	return false
}

// isCritical reports whether id is still needed and its last copy is the one
// in question.
func (t *table) isCritical(id identity, disc counts) bool {
	return !t.isTrash(id, disc) && int(disc[id.Color][id.Value]) == copiesPerValue[id.Value]-1
}

// knowledgeIdentities lists the identities a card's clue knowledge allows.
func (t *table) knowledgeIdentities(k Knowledge) []identity {
	out := []identity{}
	for c := Color(0); int(c) < t.NumColors; c++ {
		if !k.Colors.has(c) {
			continue
		}
		for v := int8(1); v <= maxValue; v++ {
			if k.Values.has(v) {
				out = append(out, identity{c, v})
			}
		}
	}
	return out
}

// possible lists the identities of one of seat me's own cards with the
// number of unseen copies of each. Card counting can be inconsistent only
// with corrupt input; then the clue knowledge alone is used.
func (t *table) possible(k Knowledge, unseen counts) ([]identity, []int) {
	ids := []identity{}
	weights := []int{}
	for _, id := range t.knowledgeIdentities(k) {
		if n := unseen[id.Color][id.Value]; n > 0 {
			ids = append(ids, id)
			weights = append(weights, int(n))
		}
	}
	if len(ids) == 0 {
		ids = t.knowledgeIdentities(k)
		weights = make([]int, len(ids))
		for i := range weights {
			weights[i] = 1
		}
	}
	return ids, weights
}

// clueFocus returns the focus of a clue record: the target's chop when the
// clue touched it for the first time, otherwise the newest card it touched
// for the first time. It returns -1 for a clue that touched no new card.
func clueFocus(rec ClueRecord) (focus int, onChop bool) {
	if len(rec.Newly) == 0 {
		return -1, false
	}
	for _, id := range rec.Newly {
		if id == rec.Chop {
			return id, true
		}
	}
	return rec.Newly[len(rec.Newly)-1], false
}

// playableAt lists the identities that were playable with the given stacks.
func playableAt(stacks [numColors]int8, colors int) []identity {
	var out []identity
	for c := Color(0); int(c) < colors; c++ {
		if v := stacks[c] + 1; v <= maxValue {
			out = append(out, identity{c, v})
		}
	}
	return out
}

// readClue applies the conventions to a clue whose focus now has knowledge
// k. A focus that is not the chop is a play clue. A chop focus is a save
// when the clue named the value 5 or when no identity the focus allows was
// playable at the time; otherwise it is a play clue too.
func readClue(rec ClueRecord, k Knowledge, colors int) (focus int, kind clueKind) {
	focus, onChop := clueFocus(rec)
	if focus < 0 {
		return -1, clueNone
	}
	if !onChop {
		return focus, cluePlay
	}
	if rec.Kind == clueValue && rec.Value == maxValue {
		return focus, clueSave
	}
	probe := table{NumColors: colors}
	if len(intersect(probe.knowledgeIdentities(k), playableAt(rec.Stacks, colors))) == 0 {
		return focus, clueSave
	}
	return focus, cluePlay
}

// playCandidates returns, for each card in a hand that the log marks as a
// play-clue focus, the identities that were playable when the clue was given.
func (t *table) playCandidates() map[int][]identity {
	know := map[int]Knowledge{}
	for _, h := range t.Hands {
		for _, hc := range h {
			know[hc.ID] = hc.Know
		}
	}
	out := map[int][]identity{}
	for _, rec := range t.Log {
		focus, _ := clueFocus(rec)
		k, inHand := know[focus]
		if !inHand {
			continue
		}
		if _, kind := readClue(rec, k, t.NumColors); kind == cluePlay {
			out[focus] = playableAt(rec.Stacks, t.NumColors)
		}
	}
	return out
}

func intersect(a []identity, allowed []identity) []identity {
	out := []identity{}
	for _, x := range a {
		for _, y := range allowed {
			if x == y {
				out = append(out, x)
				break
			}
		}
	}
	return out
}

// ownCard is the policy's assessment of one of its own cards.
type ownCard struct {
	Index    int
	ID       int
	Playable bool
	Trash    bool
	PPlay    float64 // probability it is playable now
	PTrash   float64
	Critical float64 // probability it is a critical card
	Marked   bool
}

func (t *table) assessOwn(me int) []ownCard {
	unseen := t.unseen(me)
	disc := t.discarded()
	marks := t.playCandidates()
	out := make([]ownCard, len(t.Hands[me]))
	for i, hc := range t.Hands[me] {
		ids, w := t.possible(hc.Know, unseen)
		oc := ownCard{Index: i, ID: hc.ID}
		total, play, trash, crit := 0, 0, 0, 0
		allPlay, allTrash := true, true
		for j, id := range ids {
			total += w[j]
			if t.isPlayable(id) {
				play += w[j]
			} else {
				allPlay = false
			}
			if t.isTrash(id, disc) {
				trash += w[j]
			} else {
				allTrash = false
			}
			if t.isCritical(id, disc) {
				crit += w[j]
			}
		}
		if total > 0 {
			oc.PPlay = float64(play) / float64(total)
			oc.PTrash = float64(trash) / float64(total)
			oc.Critical = float64(crit) / float64(total)
		}
		oc.Playable = len(ids) > 0 && allPlay
		oc.Trash = len(ids) > 0 && allTrash
		if cand, ok := marks[hc.ID]; ok {
			oc.Marked = true
			left := intersect(ids, cand)
			markPlay, markTrash := len(left) > 0, len(left) > 0
			for _, id := range left {
				if !t.isPlayable(id) {
					markPlay = false
				}
				if !t.isTrash(id, disc) {
					markTrash = false
				}
			}
			if markPlay {
				oc.Playable = true
			}
			if markTrash {
				oc.Trash = true
			}
		}
		out[i] = oc
	}
	return out
}

// pendingPlay reports whether seat q already knows of a card to play, judged
// from public knowledge only (what every seat can compute).
func (t *table) pendingPlay(q int, marks map[int][]identity) bool {
	for _, hc := range t.Hands[q] {
		ids := t.knowledgeIdentities(hc.Know)
		if cand, ok := marks[hc.ID]; ok {
			ids = intersect(ids, cand)
		}
		if len(ids) == 0 {
			continue
		}
		all := true
		for _, id := range ids {
			if !t.isPlayable(id) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// clueOption is a candidate clue with its evaluation. Bad marks a clue the
// receiver would read as a play clue on a card that is not playable.
type clueOption struct {
	Action action
	Kind   clueKind
	Score  float64
	Urgent bool
	Bad    bool
}

// evaluateClues scores every legal clue seat me can give.
func (t *table) evaluateClues(me int) []clueOption {
	disc := t.discarded()
	marks := t.playCandidates()
	clued := t.cluedElsewhere()
	n := t.players()
	var out []clueOption
	for d := 1; d < n; d++ {
		q := (me + d) % n
		pending := t.pendingPlay(q, marks)
		for _, a := range t.cluesFor(q) {
			opt := t.evaluateClue(me, q, a, disc, clued)
			distance := float64(d) * 0.5
			switch opt.Kind {
			case clueNone:
				opt.Score = 0.5 - 0.01*float64(d)
			case cluePlay:
				if !opt.Bad {
					opt.Score += 20 - distance
					if pending {
						opt.Score -= 6
					}
				}
			case clueSave:
				opt.Score -= distance
				opt.Urgent = opt.Urgent && d == 1 && !pending
			}
			out = append(out, opt)
		}
	}
	return out
}

// evaluateClue reads clue a to seat q the way q will (readClue) and scores
// it before the distance and urgency adjustments.
func (t *table) evaluateClue(me, q int, a action, disc counts, clued map[identity]int) clueOption {
	opt := clueOption{Action: a}
	kind, color, value := a.clue()
	hand := t.Hands[q]
	rec := ClueRecord{Giver: me, Target: q, Kind: kind, Color: color, Value: value, Chop: -1, Stacks: t.Stacks}
	if ci := t.chop(q); ci >= 0 {
		rec.Chop = hand[ci].ID
	}
	var newly []int
	know := map[int]Knowledge{}
	for i, hc := range hand {
		match := clueMatches(kind, color, value, hc.Card)
		k := hc.Know
		k.applyClue(kind, color, value, match, t.NumColors)
		know[hc.ID] = k
		if match && !hc.Know.Touched {
			newly = append(newly, i)
			rec.Newly = append(rec.Newly, hc.ID)
		}
	}
	f, _ := clueFocus(rec)
	focusID, reading := readClue(rec, know[f], t.NumColors)
	opt.Kind = reading
	if reading == clueNone {
		return opt
	}
	focus := t.cardIndex(q, focusID)
	fc := hand[focus].Card
	fid := identity{fc.Color, fc.Value}
	extra := 0.0
	for _, i := range newly {
		if i == focus {
			continue
		}
		id := identity{hand[i].Color, hand[i].Value}
		switch {
		case t.isTrash(id, disc) || clued[id] > 0:
			extra -= 3
		case t.isPlayable(id) || t.isCritical(id, disc):
			extra += 2
		default:
			extra += 0.5
		}
	}
	if dupInClue(hand, newly, focus) {
		extra -= 3
	}
	switch reading {
	case cluePlay:
		if !t.isPlayable(fid) || clued[fid] > 0 {
			opt.Bad = true
			opt.Score = -100
			return opt
		}
		opt.Score = extra
		if fid.Value == maxValue {
			opt.Score++
		}
	case clueSave:
		switch {
		case t.isTrash(fid, disc) || clued[fid] > 0:
			opt.Score = -1 + extra
		case t.isCritical(fid, disc):
			opt.Score = 14 + extra
			opt.Urgent = true
		case fid.Value == 2:
			opt.Score = 8 + extra
		default:
			opt.Score = 1 + extra
		}
	}
	return opt
}

// cluedElsewhere counts the visible touched cards of each identity: a card
// already clued in someone's hand should not be clued again.
func (t *table) cluedElsewhere() map[identity]int {
	out := map[identity]int{}
	for _, h := range t.Hands {
		for _, hc := range h {
			if hc.Know.Touched && !hc.hidden() {
				out[identity{hc.Color, hc.Value}]++
			}
		}
	}
	return out
}

func dupInClue(hand []HandCard, newly []int, focus int) bool {
	for _, i := range newly {
		if i != focus && hand[i].Color == hand[focus].Color && hand[i].Value == hand[focus].Value {
			return true
		}
	}
	return false
}

// cluesFor lists every legal clue to seat q (section 5.1).
func (t *table) cluesFor(q int) []action {
	var out []action
	for c := Red; c <= White && int(c) < t.NumColors; c++ {
		for _, hc := range t.Hands[q] {
			if clueMatches(clueColor, c, 0, hc.Card) {
				out = append(out, action{Kind: actClue, Target: q, Color: c})
				break
			}
		}
	}
	for v := int8(1); v <= maxValue; v++ {
		for _, hc := range t.Hands[q] {
			if hc.Value == v {
				out = append(out, action{Kind: actClue, Target: q, Color: noColor, Value: v})
				break
			}
		}
	}
	return out
}

// decide picks seat me's action from view v (see the package comment above).
func decide(v *table, me int) decision {
	own := v.assessOwn(me)
	var clues []clueOption
	if v.Clues > 0 {
		clues = v.evaluateClues(me)
	}
	best := func(pred func(clueOption) bool) (clueOption, bool) {
		var b clueOption
		found := false
		for _, o := range clues {
			if pred(o) && (!found || o.Score > b.Score) {
				b, found = o, true
			}
		}
		return b, found
	}

	if o, ok := best(func(o clueOption) bool { return o.Urgent }); ok {
		return decision{o.Action, "urgent save"}
	}
	if c, ok := bestPlay(own, v.Faults); ok {
		return decision{action{Kind: actPlay, CardID: c.ID}, "known playable"}
	}
	if o, ok := best(func(o clueOption) bool { return o.Kind == cluePlay && !o.Bad }); ok {
		return decision{o.Action, "play clue"}
	}
	if o, ok := best(func(o clueOption) bool { return o.Kind == clueSave && o.Score >= 7 }); ok {
		return decision{o.Action, "save clue"}
	}
	if v.FinalTurnsLeft >= 0 && v.Faults < maxFaults-1 {
		var g *ownCard
		for i := range own {
			if own[i].PPlay > 0 && (g == nil || own[i].PPlay > g.PPlay) {
				g = &own[i]
			}
		}
		if g != nil {
			return decision{action{Kind: actPlay, CardID: g.ID}, "final round gamble"}
		}
	}
	if v.Clues < maxClues {
		return decision{action{Kind: actDiscard, CardID: discardChoice(v, me, own)}, "discard"}
	}
	if o, ok := best(func(o clueOption) bool { return !o.Bad }); ok {
		return decision{o.Action, "stall clue"}
	}
	// Unreachable in a real game: with 8 tokens there is always a teammate
	// with a card to name. Play the most likely card rather than stall.
	g := own[0]
	for _, c := range own {
		if c.PPlay > g.PPlay {
			g = c
		}
	}
	return decision{action{Kind: actPlay, CardID: g.ID}, "no clue available"}
}

// bestPlay picks the oldest known playable card. With 2 faults only cards
// that are certainly playable qualify.
func bestPlay(own []ownCard, faults int) (ownCard, bool) {
	var pick ownCard
	found := false
	for _, c := range own {
		if !c.Playable {
			continue
		}
		if c.PPlay < 1 && faults >= maxFaults-1 {
			// With 2 faults only certain plays are allowed.
			continue
		}
		if !found {
			pick, found = c, true
		}
	}
	return pick, found
}

// discardChoice picks the card to discard: known trash, else the chop, else
// the touched card least likely to matter.
func discardChoice(v *table, me int, own []ownCard) int {
	for _, c := range own {
		if c.Trash {
			return c.ID
		}
	}
	if i := v.chop(me); i >= 0 {
		return v.Hands[me][i].ID
	}
	pick := own[0]
	for _, c := range own[1:] {
		if c.Playable {
			continue
		}
		if pick.Playable || c.Critical-c.PTrash < pick.Critical-pick.PTrash {
			pick = c
		}
	}
	return pick.ID
}
