package borderwatch

import (
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/recess/shared/platform/randutil"
)

const (
	numPosts       = 9
	baseCapacity   = 3
	trenchCapacity = 4
	maxSide        = trenchCapacity
	handBase       = 6
	handOrders     = 7
	// maxHand is the largest hand a player can hold: 7, minus the Scout just
	// played, plus its 3 draws.
	maxHand      = handOrders - 1 + scoutDraws
	scoutDraws   = 3
	scoutReturns = 2
	winLine      = 3
	winMajority  = 5
	noSeat       = -1
)

// deckID names the two draw piles.
type deckID uint8

const (
	deckTroop deckID = iota
	deckOrder
)

var deckNames = [2]string{deckTroop: "troop", deckOrder: "order"}

func deckOf(c Card) deckID {
	if c.isOrder() {
		return deckOrder
	}
	return deckTroop
}

// turnPhase is the step of the current player's turn (section 4).
type turnPhase uint8

const (
	// phaseClaim is the start of a turn: claim posts, then play or pass.
	phaseClaim turnPhase = iota
	// phaseDraw waits for the player to pick a deck after playing.
	phaseDraw
	// phaseScoutDraw waits for the next Scout Report draw.
	phaseScoutDraw
	// phaseScoutReturn waits for the two cards to put back.
	phaseScoutReturn
	phaseOver
)

var phaseNames = [...]string{
	phaseClaim:       "claim",
	phaseDraw:        "draw",
	phaseScoutDraw:   "scout_draw",
	phaseScoutReturn: "scout_return",
	phaseOver:        "game_over",
}

// Win reasons.
const (
	reasonLine      = "line"
	reasonMajority  = "majority"
	reasonStalemate = "stalemate"
	reasonForfeit   = "forfeit"
)

// side is one player's half of a Border Post.
type side struct {
	cards [maxSide]Card
	n     int8
	// filledAt is the play sequence number at which the side became full,
	// 0 while it is not full (tie-breaker 3, FAQ 3).
	filledAt int32
}

func (s *side) list() []Card { return s.cards[:s.n] }

func (s *side) index(c Card) int {
	for i := 0; i < int(s.n); i++ {
		if s.cards[i] == c {
			return i
		}
	}
	return -1
}

func (s *side) remove(i int) {
	copy(s.cards[i:], s.cards[i+1:s.n])
	s.n--
	s.cards[s.n] = cardNone
	s.filledAt = 0
}

// post is a Border Post with both sides and its terrain modifiers.
type post struct {
	sides    [2]side
	owner    int8
	blizzard bool
	trench   bool
}

func (p *post) capacity() int {
	if p.trench {
		return trenchCapacity
	}
	return baseCapacity
}

func (p *post) contested() bool { return p.owner == noSeat }

func (p *post) open(seat int) bool {
	return p.contested() && int(p.sides[seat].n) < p.capacity()
}

func (p *post) full(seat int) bool { return int(p.sides[seat].n) == p.capacity() }

// hand is a player's hand. Order is irrelevant; duplicates (the two Guard
// Champions) are allowed.
type hand struct {
	cards [maxHand]Card
	n     int8
}

func (h *hand) list() []Card { return h.cards[:h.n] }

func (h *hand) add(c Card) {
	h.cards[h.n] = c
	h.n++
}

func (h *hand) index(c Card) int {
	for i := 0; i < int(h.n); i++ {
		if h.cards[i] == c {
			return i
		}
	}
	return -1
}

func (h *hand) remove(c Card) bool {
	i := h.index(c)
	if i < 0 {
		return false
	}
	h.n--
	h.cards[i] = h.cards[h.n]
	h.cards[h.n] = cardNone
	return true
}

func (h *hand) orders() int {
	n := 0
	for _, c := range h.list() {
		if c.isOrder() {
			n++
		}
	}
	return n
}

// table is the whole game state indexed by seat (0 or 1). It is the rules
// core shared by the engine (which converts it to and from state Data) and
// the bot adapter (which clones it thousands of times per decision).
type table struct {
	orders bool
	posts  [numPosts]post
	hands  [2]hand
	// decks holds the Troop Deck and the Order Deck, top card first.
	decks          [2][]Card
	discard        []Card
	ordersPlayed   [2]int8
	championPlayed [2]bool
	current        int8
	phase          turnPhase
	// seq counts plays; it timestamps full sides.
	seq  int32
	turn int32
	// scoutLeft is how many Scout Report draws remain; scoutDrawn lists the
	// cards drawn so far (current player only, hidden from the opponent).
	scoutLeft  int8
	scoutDrawn []Card
	// known[p][d] lists the top cards of deck d that player p put back with
	// a Scout Report and are still on top, top first.
	known [2][2][]Card
	// passes counts consecutive turns that ended in a pass.
	passes    int8
	winner    int8
	winReason string
}

func (t *table) clone() table {
	c := *t
	c.decks[0] = append([]Card(nil), t.decks[0]...)
	c.decks[1] = append([]Card(nil), t.decks[1]...)
	c.discard = append([]Card(nil), t.discard...)
	c.scoutDrawn = append([]Card(nil), t.scoutDrawn...)
	for p := 0; p < 2; p++ {
		for d := 0; d < 2; d++ {
			c.known[p][d] = append([]Card(nil), t.known[p][d]...)
		}
	}
	return c
}

func (t *table) handLimit() int {
	if t.orders {
		return handOrders
	}
	return handBase
}

// newTable runs the setup of section 3 with rng. Seat 0 moves first: the
// lobby has already resolved who that is.
func newTable(orders bool, rng *rand.Rand) table {
	t := table{orders: orders, winner: noSeat}
	for i := range t.posts {
		t.posts[i].owner = noSeat
		for s := 0; s < 2; s++ {
			for j := range t.posts[i].sides[s].cards {
				t.posts[i].sides[s].cards[j] = cardNone
			}
		}
	}
	for p := 0; p < 2; p++ {
		for i := range t.hands[p].cards {
			t.hands[p].cards[i] = cardNone
		}
	}
	troops := make([]Card, numTroops)
	for i := range troops {
		troops[i] = Card(i)
	}
	troops = randutil.ShuffleWith(troops, rng.IntN)
	if orders {
		t.decks[deckOrder] = randutil.ShuffleWith(append([]Card(nil), orderDeckComposition[:]...), rng.IntN)
	} else {
		t.decks[deckOrder] = []Card{}
	}
	limit := t.handLimit()
	for p := 0; p < 2; p++ {
		for i := 0; i < limit; i++ {
			t.hands[p].add(troops[0])
			troops = troops[1:]
		}
	}
	t.decks[deckTroop] = troops
	t.discard = []Card{}
	t.turn = 1
	return t
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

type actionKind uint8

const (
	actClaim actionKind = iota + 1
	actPlay
	actPass
	actDraw
	actScoutDraw
	actScoutReturn
	actTimeout
)

// Action names on the wire.
const (
	ActionClaim       = "claim"
	ActionPlay        = "play"
	ActionPass        = "pass"
	ActionDraw        = "draw"
	ActionScoutDraw   = "scout_draw"
	ActionScoutReturn = "scout_return"
	ActionTimeout     = "timeout"
)

// action is a parsed move payload.
type action struct {
	kind actionKind
	card Card
	// post is the claimed post, the post a card is played on, or the source
	// post of a Maneuver.
	post int8
	// target is the card a Maneuver picks on a side.
	target Card
	// toPost is the destination of Redeploy or Defector; -1 discards
	// (Redeploy only).
	toPost  int8
	deck    deckID
	cards   [scoutReturns]Card
	nCards  int8
	penalty string
}

// ---------------------------------------------------------------------------
// Queries
// ---------------------------------------------------------------------------

// publicPool is the set of Troop cards not visible on any side nor in the
// discard pile: what the provable-claim check may assume is still
// available (section 7). Hands are deliberately not excluded.
func (t *table) publicPool() troopMask {
	pool := allTroops
	for i := range t.posts {
		for s := 0; s < 2; s++ {
			for _, c := range t.posts[i].sides[s].list() {
				if c.isTroop() {
					pool &^= 1 << uint(c)
				}
			}
		}
	}
	for _, c := range t.discard {
		if c.isTroop() {
			pool &^= 1 << uint(c)
		}
	}
	return pool
}

// sideStrength evaluates a full side with its wilds at their best.
func (t *table) sideStrength(i, seat int) int {
	po := &t.posts[i]
	spec := specOf(po.sides[seat].list())
	return bestFormation(&spec, 0, 0, po.capacity(), po.blizzard)
}

// potential is the best formation the side can still reach from pool.
func (t *table) potential(i, seat int, pool troopMask) int {
	po := &t.posts[i]
	sd := &po.sides[seat]
	spec := specOf(sd.list())
	return bestFormation(&spec, po.capacity()-int(sd.n), pool, po.capacity(), po.blizzard)
}

// claimable reports whether seat may secure post i (section 7): its side is
// full and either both sides are full and it wins, or no completion of the
// opponent's side from the public pool reaches or ties its formation.
func (t *table) claimable(seat, i int, pool troopMask) bool {
	po := &t.posts[i]
	if !po.contested() || !po.full(seat) {
		return false
	}
	mine := t.sideStrength(i, seat)
	opp := 1 - seat
	if po.full(opp) {
		theirs := t.sideStrength(i, opp)
		if mine != theirs {
			return mine > theirs
		}
		return po.sides[seat].filledAt < po.sides[opp].filledAt
	}
	return mine > t.potential(i, opp, pool)
}

func (t *table) orderAllowed(seat int) bool {
	return t.ordersPlayed[seat] <= t.ordersPlayed[1-seat]
}

func (t *table) hasOpenPost(seat int) bool {
	for i := range t.posts {
		if t.posts[i].open(seat) {
			return true
		}
	}
	return false
}

func (t *table) hasContested() bool {
	for i := range t.posts {
		if t.posts[i].contested() {
			return true
		}
	}
	return false
}

func (t *table) hasCardOnContested(seat int, troopsOnly bool) bool {
	for i := range t.posts {
		po := &t.posts[i]
		if !po.contested() {
			continue
		}
		for _, c := range po.sides[seat].list() {
			if !troopsOnly || c.isTroop() {
				return true
			}
		}
	}
	return false
}

// defectorPossible reports whether some opponent Troop on a contested post
// can move to a different contested post with an open slot on seat's side.
func (t *table) defectorPossible(seat int) bool {
	opp := 1 - seat
	for i := range t.posts {
		po := &t.posts[i]
		if !po.contested() || !t.hasTroop(i, opp) {
			continue
		}
		for j := range t.posts {
			if j != i && t.posts[j].open(seat) {
				return true
			}
		}
	}
	return false
}

func (t *table) hasTroop(i, seat int) bool {
	for _, c := range t.posts[i].sides[seat].list() {
		if c.isTroop() {
			return true
		}
	}
	return false
}

// cardPlayable reports whether seat has any legal way to play c.
func (t *table) cardPlayable(seat int, c Card) bool {
	if c.isTroop() {
		return t.hasOpenPost(seat)
	}
	if !t.orders || !t.orderAllowed(seat) {
		return false
	}
	switch c {
	case OrdChampion:
		return !t.championPlayed[seat] && t.hasOpenPost(seat)
	case OrdVanguard, OrdSquire:
		return t.hasOpenPost(seat)
	case OrdBlizzard, OrdTrench:
		return t.hasContested()
	case OrdScout:
		return true
	case OrdRedeploy:
		return t.hasCardOnContested(seat, false)
	case OrdAmbush:
		return t.hasCardOnContested(1-seat, false)
	case OrdDefector:
		return t.defectorPossible(seat)
	}
	return false
}

func (t *table) hasLegalPlay(seat int) bool {
	for _, c := range t.hands[seat].list() {
		if t.cardPlayable(seat, c) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------

func validPost(i int8) bool { return i >= 0 && i < numPosts }

// validate checks that seat may take action a now.
func (t *table) validate(seat int, a action) error {
	if t.phase == phaseOver {
		return errors.New("the game is over")
	}
	switch a.kind {
	case actClaim:
		if t.phase != phaseClaim {
			return errors.New("posts can only be claimed at the start of your turn, before playing")
		}
		if !validPost(a.post) {
			return errors.New("post must be between 0 and 8")
		}
		if !t.claimable(seat, int(a.post), t.publicPool()) {
			return errors.New("you cannot claim that post")
		}
		return nil
	case actPlay:
		if t.phase != phaseClaim {
			return errors.New("you already played a card this turn")
		}
		return t.validatePlay(seat, a)
	case actPass:
		if t.phase != phaseClaim {
			return errors.New("you can only pass instead of playing")
		}
		if t.hasLegalPlay(seat) {
			return errors.New("you must play a card while you have a legal play")
		}
		return nil
	case actDraw, actScoutDraw:
		want := phaseDraw
		if a.kind == actScoutDraw {
			want = phaseScoutDraw
		}
		if t.phase != want {
			return errors.New("you cannot draw now")
		}
		if int(a.deck) >= len(t.decks) || len(t.decks[a.deck]) == 0 {
			return errors.New("that deck is empty")
		}
		return nil
	case actScoutReturn:
		if t.phase != phaseScoutReturn {
			return errors.New("you are not resolving a Scout Report")
		}
		need := min(scoutReturns, int(t.hands[seat].n))
		if int(a.nCards) != need {
			return fmt.Errorf("return exactly %d cards", need)
		}
		h := t.hands[seat]
		for _, c := range a.cards[:a.nCards] {
			if !h.remove(c) {
				return errors.New("you can only return cards from your hand")
			}
		}
		return nil
	case actTimeout:
		return nil
	}
	return errors.New("unknown action")
}

func (t *table) validatePlay(seat int, a action) error {
	c := a.card
	if t.hands[seat].index(c) < 0 {
		return errors.New("that card is not in your hand")
	}
	if c.isOrder() {
		if !t.orders {
			return errors.New("order cards are not used in Base Mode")
		}
		if !t.orderAllowed(seat) {
			return errors.New("you cannot play an order card until your opponent plays one")
		}
	}
	opp := 1 - seat
	switch {
	case c.placesOnSide():
		if c == OrdChampion && t.championPlayed[seat] {
			return errors.New("you already played a Guard Champion")
		}
		if !validPost(a.post) || !t.posts[a.post].open(seat) {
			return errors.New("pick a contested post with an open slot on your side")
		}
	case c.isTerrain():
		if !validPost(a.post) || !t.posts[a.post].contested() {
			return errors.New("pick a contested post")
		}
	case c == OrdScout:
	case c == OrdRedeploy:
		if err := t.checkTarget(a.post, seat, a.target, false); err != nil {
			return err
		}
		if a.toPost != -1 && !t.destinationOK(seat, a.post, a.toPost) {
			return errors.New("move it to a different contested post with an open slot, or discard it")
		}
	case c == OrdAmbush:
		if err := t.checkTarget(a.post, opp, a.target, false); err != nil {
			return err
		}
	case c == OrdDefector:
		if err := t.checkTarget(a.post, opp, a.target, true); err != nil {
			return err
		}
		if !t.destinationOK(seat, a.post, a.toPost) {
			return errors.New("move it to a different contested post with an open slot on your side")
		}
	}
	return nil
}

func (t *table) checkTarget(i int8, seat int, c Card, troopOnly bool) error {
	if !validPost(i) || !t.posts[i].contested() {
		return errors.New("pick a card on a contested post")
	}
	if t.posts[i].sides[seat].index(c) < 0 {
		return errors.New("that card is not on the chosen side")
	}
	if troopOnly && !c.isTroop() {
		return errors.New("only troop cards can be targeted")
	}
	return nil
}

func (t *table) destinationOK(seat int, from, to int8) bool {
	return validPost(to) && to != from && t.posts[to].open(seat)
}

// ---------------------------------------------------------------------------
// Application
// ---------------------------------------------------------------------------

// apply performs a validated action for seat.
func (t *table) apply(seat int, a action) {
	switch a.kind {
	case actClaim:
		t.posts[a.post].owner = int8(seat)
		t.checkWin(seat)
	case actPlay:
		t.applyPlay(seat, a)
	case actPass:
		t.passes++
		t.endTurn()
		if t.passes >= 2 {
			t.resolveStalemate()
		}
	case actDraw:
		t.draw(seat, a.deck)
		t.endTurn()
	case actScoutDraw:
		t.scoutDraw(seat, a.deck)
	case actScoutReturn:
		t.scoutReturn(seat, a.cards[:a.nCards])
	case actTimeout:
		t.applyTimeout(seat, a.penalty)
	}
}

func (t *table) place(seat, i int, c Card) {
	po := &t.posts[i]
	sd := &po.sides[seat]
	sd.cards[sd.n] = c
	sd.n++
	if int(sd.n) == po.capacity() {
		sd.filledAt = t.seq
	}
}

func (t *table) takeFrom(seat, i int, c Card) {
	sd := &t.posts[i].sides[seat]
	sd.remove(sd.index(c))
}

func (t *table) applyPlay(seat int, a action) {
	c := a.card
	t.hands[seat].remove(c)
	t.seq++
	t.passes = 0
	if c.isOrder() {
		t.ordersPlayed[seat]++
	}
	opp := 1 - seat
	switch {
	case c.placesOnSide():
		if c == OrdChampion {
			t.championPlayed[seat] = true
		}
		t.place(seat, int(a.post), c)
	case c == OrdBlizzard:
		t.posts[a.post].blizzard = true
	case c == OrdTrench:
		po := &t.posts[a.post]
		po.trench = true
		// A side of 3 cards is no longer full.
		po.sides[0].filledAt = 0
		po.sides[1].filledAt = 0
	case c == OrdScout:
		t.discard = append(t.discard, c)
		t.phase = phaseScoutDraw
		t.scoutLeft = int8(min(scoutDraws, len(t.decks[deckTroop])+len(t.decks[deckOrder])))
		t.scoutDrawn = t.scoutDrawn[:0]
		t.autoScout(seat)
		return
	case c == OrdRedeploy:
		t.takeFrom(seat, int(a.post), a.target)
		if a.toPost >= 0 {
			t.place(seat, int(a.toPost), a.target)
		} else {
			t.discard = append(t.discard, a.target)
		}
		t.discard = append(t.discard, c)
	case c == OrdAmbush:
		t.takeFrom(opp, int(a.post), a.target)
		t.discard = append(t.discard, a.target, c)
	case c == OrdDefector:
		t.takeFrom(opp, int(a.post), a.target)
		t.place(seat, int(a.toPost), a.target)
		t.discard = append(t.discard, c)
	}
	t.afterPlay(seat)
}

// afterPlay moves to the draw phase, drawing automatically when only one
// deck has cards, and ends the turn when both are empty.
func (t *table) afterPlay(seat int) {
	troop, order := len(t.decks[deckTroop]) > 0, len(t.decks[deckOrder]) > 0
	switch {
	case troop && order:
		t.phase = phaseDraw
	case troop:
		t.draw(seat, deckTroop)
		t.endTurn()
	case order:
		t.draw(seat, deckOrder)
		t.endTurn()
	default:
		t.endTurn()
	}
}

func (t *table) draw(seat int, d deckID) Card {
	c := t.decks[d][0]
	t.decks[d] = t.decks[d][1:]
	t.hands[seat].add(c)
	for p := 0; p < 2; p++ {
		if len(t.known[p][d]) > 0 {
			t.known[p][d] = t.known[p][d][1:]
		}
	}
	return c
}

func (t *table) scoutDraw(seat int, d deckID) {
	t.scoutDrawn = append(t.scoutDrawn, t.draw(seat, d))
	t.scoutLeft--
	t.autoScout(seat)
}

// autoScout draws automatically while only one deck has cards, then moves
// to the return step once the draws are done.
func (t *table) autoScout(seat int) {
	for t.scoutLeft > 0 {
		troop, order := len(t.decks[deckTroop]) > 0, len(t.decks[deckOrder]) > 0
		switch {
		case troop && order:
			return
		case troop:
			t.scoutDrawn = append(t.scoutDrawn, t.draw(seat, deckTroop))
		case order:
			t.scoutDrawn = append(t.scoutDrawn, t.draw(seat, deckOrder))
		default:
			t.scoutLeft = 0
		}
		if t.scoutLeft > 0 {
			t.scoutLeft--
		}
	}
	t.phase = phaseScoutReturn
	if t.hands[seat].n == 0 {
		t.endTurn()
	}
}

// scoutReturn puts cards back on top of their matching decks; cards[0] ends
// on top.
func (t *table) scoutReturn(seat int, cards []Card) {
	var returned [2][]Card
	for i := len(cards) - 1; i >= 0; i-- {
		c := cards[i]
		t.hands[seat].remove(c)
		d := deckOf(c)
		t.decks[d] = append([]Card{c}, t.decks[d]...)
		returned[d] = append([]Card{c}, returned[d]...)
	}
	for d := 0; d < 2; d++ {
		if len(returned[d]) == 0 {
			continue
		}
		t.known[seat][d] = append(returned[d], t.known[seat][d]...)
		// The opponent's own knowledge of this deck is now buried under
		// unknown cards; keep only exact top-of-deck knowledge.
		t.known[1-seat][d] = nil
	}
	t.endTurn()
}

func (t *table) endTurn() {
	t.current = 1 - t.current
	t.phase = phaseClaim
	t.scoutLeft = 0
	t.scoutDrawn = t.scoutDrawn[:0]
	t.turn++
}

// checkWin ends the game when seat holds 3 adjacent posts or 5 posts
// (section 8).
func (t *table) checkWin(seat int) bool {
	total, run := 0, 0
	line := false
	for i := range t.posts {
		if int(t.posts[i].owner) == seat {
			total++
			run++
			if run >= winLine {
				line = true
			}
		} else {
			run = 0
		}
	}
	switch {
	case line:
		t.finish(seat, reasonLine)
	case total >= winMajority:
		t.finish(seat, reasonMajority)
	default:
		return false
	}
	return true
}

func (t *table) finish(winner int, reason string) {
	t.winner = int8(winner)
	t.winReason = reason
	t.phase = phaseOver
	t.scoutLeft = 0
	t.scoutDrawn = t.scoutDrawn[:0]
}

func (t *table) owned(seat int) int {
	n := 0
	for i := range t.posts {
		if int(t.posts[i].owner) == seat {
			n++
		}
	}
	return n
}

// resolveStalemate ends a game in which both players passed in a row, so
// nobody can play again (an engine safeguard; see the rules document's open
// questions). Every claimable post is secured, the player to move first;
// if nobody reaches a win condition, more secured posts wins, else it is a
// draw.
func (t *table) resolveStalemate() {
	for changed := true; changed; {
		changed = false
		for _, seat := range [2]int{int(t.current), 1 - int(t.current)} {
			pool := t.publicPool()
			for i := range t.posts {
				if t.claimable(seat, i, pool) {
					t.posts[i].owner = int8(seat)
					changed = true
					if t.checkWin(seat) {
						return
					}
				}
			}
		}
	}
	a, b := t.owned(0), t.owned(1)
	switch {
	case a > b:
		t.finish(0, reasonStalemate)
	case b > a:
		t.finish(1, reasonStalemate)
	default:
		t.finish(noSeat, reasonStalemate)
	}
}

// applyTimeout resolves a turn timer expiry. lose_game forfeits. Otherwise
// the turn is finished with the least intrusive choices: no play at the
// start of a turn (a pass when no play was legal), the Troop Deck first for draws, and the most recent
// Scout Report draws go back where they came from.
func (t *table) applyTimeout(seat int, penalty string) {
	if penalty == penaltyLoseGame {
		t.finish(1-seat, reasonForfeit)
		return
	}
	switch t.phase {
	case phaseClaim:
		// A player with no legal play could only have passed, so the
		// timeout counts as that pass for the stalemate safeguard.
		if t.hasLegalPlay(seat) {
			t.passes = 0
			t.endTurn()
			return
		}
		t.passes++
		t.endTurn()
		if t.passes >= 2 {
			t.resolveStalemate()
		}
	case phaseDraw:
		t.passes = 0
		t.draw(seat, t.preferredDeck())
		t.endTurn()
	case phaseScoutDraw, phaseScoutReturn:
		t.passes = 0
		for t.phase == phaseScoutDraw {
			t.scoutDraw(seat, t.preferredDeck())
		}
		if t.phase != phaseScoutReturn {
			return
		}
		t.scoutReturn(seat, t.timeoutReturn(seat))
	}
}

func (t *table) preferredDeck() deckID {
	if len(t.decks[deckTroop]) > 0 {
		return deckTroop
	}
	return deckOrder
}

// timeoutReturn picks the last Scout Report draws (restoring the deck
// order), then cards from the hand.
func (t *table) timeoutReturn(seat int) []Card {
	need := min(scoutReturns, int(t.hands[seat].n))
	out := make([]Card, 0, need)
	if k := len(t.scoutDrawn); k > 0 {
		out = append(out, t.scoutDrawn[max(0, k-need):]...)
	}
	h := t.hands[seat]
	for _, c := range out {
		h.remove(c)
	}
	for i := int(h.n) - 1; len(out) < need && i >= 0; i-- {
		out = append(out, h.cards[i])
	}
	return out
}
