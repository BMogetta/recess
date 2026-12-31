package borderwatch

// Bot adapter for Borderwatch.
//
// # Determinization
//
// Hidden information is the opponent's hand, both deck orders and the
// opponent's Scout Report choices. Determinize works from the observer's
// view only, so it gives the same result for the full server state and for
// the filtered state the bot-runner receives:
//
//  1. Unseen cards = every card minus the board (sides and terrain), the
//     discard pile, the observer's hand and the deck tops the observer put
//     back with a Scout Report (known_top).
//  2. The opponent's hand gets hand_orders[opponent] Order cards and the
//     rest Troop cards, sampled from the unseen cards. How many Order cards
//     each hand holds is public: every draw names its deck.
//  3. Each deck is the observer's known top cards followed by the rest of
//     its unseen cards, shuffled.
//
// A forgetful bot (bot.PersonalityProfile.Forgetting above zero) leaves out
// of step 1, per world and with that probability, each card on the board or
// in the discard pile (the card stays where it is but may then also sit in
// the opponent's hand or a deck) and each deck's known tops as a whole (that
// deck is then shuffled in full). The forgotten Troop cards also count as
// unplayed for that world's move heuristic, claims and evaluation (the
// formations a side can still reach), so the bot misses claims and
// misjudges posts the way a player who lost track of the played cards
// would; without that, the heuristics' exact view of the board would
// undo most of the forgetting.
//
// # Move pruning
//
// Draw choices are enumerated in full. At the start of a turn:
//
//   - claiming is never worse than waiting, so when a post is claimable the
//     only move offered is claiming the lowest such post (the next claim is
//     offered on the following ply);
//   - otherwise every play (card x post, terrain x post, Scout Report, and
//     every Maneuver source x target x destination) is scored with the cheap
//     heuristic below and only the maxPlays best are kept, at most
//     maxPerCard of them for each card in hand, so the tree does not drown
//     in near-identical placements and Maneuver variants;
//   - Scout Report returns keep the maxReturns pairs of least useful cards.
//
// ValidMoves returns moves best first, which RolloutPolicy uses directly.
//
// # Rollouts
//
// A rollout is epsilon-greedy over that order: claim when provable, build
// toward the strongest formation a side can still reach, complete sides
// that win or become claimable, weigh posts next to secured ones (to extend
// or block a line of three), and target the opponent's strongest or
// claimable sides with Ambush and Defector. Aggressiveness favours
// ambitious formations and Order cards; RiskAversion favours completing and
// securing posts early. Rollouts stop after maxRolloutPlies and are scored by
// evaluate: secured posts plus a per-post estimate for contested ones,
// combined into line-of-three and majority chances.

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"sort"
	"sync"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	botadapter.Register(gameID, botadapter.Factory{
		New:            func() bot.BotAdapter { return NewAdapter() },
		NewWithProfile: func(p bot.PersonalityProfile) bot.BotAdapter { return NewAdapterWithProfile(p) },
	})
}

const (
	maxPlays        = 12
	maxPerCard      = 3
	maxReturns      = 6
	maxRolloutPlies = 28
	rolloutEpsilon  = 0.12
)

// Adapter implements bot.BotAdapter for Borderwatch.
type Adapter struct {
	personality bot.PersonalityProfile

	mu  sync.Mutex
	rng *rand.Rand
}

// NewAdapter returns an adapter with neutral heuristic weights.
func NewAdapter() *Adapter { return NewAdapterWithProfile(bot.PersonalityProfile{}) }

// NewAdapterWithProfile returns an adapter whose heuristics are biased by
// the profile's Aggressiveness and RiskAversion.
func NewAdapterWithProfile(p bot.PersonalityProfile) *Adapter {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 1
	}
	return newSeededAdapter(p, int64(seed))
}

// newSeededAdapter makes Determinize and RolloutPolicy reproducible, for tests.
func newSeededAdapter(p bot.PersonalityProfile, seed int64) *Adapter {
	return &Adapter{personality: p, rng: rand.New(rand.NewSource(seed))}
}

func (a *Adapter) intn(n int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rng.Intn(n)
}

func (a *Adapter) float() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rng.Float64()
}

func (a *Adapter) shuffle(cs []Card) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rng.Shuffle(len(cs), func(i, j int) { cs[i], cs[j] = cs[j], cs[i] })
}

// ---------------------------------------------------------------------------
// Move strings
// ---------------------------------------------------------------------------

// Every move the adapter can produce is rendered once and indexed, so the
// hot paths never build or parse JSON.
type moveTables struct {
	claim       [numPosts]bot.BotMove
	place       [numCards][numPosts]bot.BotMove
	scout       bot.BotMove
	pass        bot.BotMove
	draw        [2]bot.BotMove
	scoutDraw   [2]bot.BotMove
	redeploy    [numPosts][numCards][numPosts + 1]bot.BotMove // to index = to_post+1
	ambush      [numPosts][numCards]bot.BotMove
	defector    [numPosts][numTroops][numPosts]bot.BotMove
	scoutReturn [numCards][numCards + 1]bot.BotMove // second index numCards: single card
	index       map[bot.BotMove]action
}

var (
	movesOnce sync.Once
	mt        *moveTables
)

func moves() *moveTables {
	movesOnce.Do(buildMoves)
	return mt
}

func buildMoves() {
	m := &moveTables{index: make(map[bot.BotMove]action, 16000)}
	reg := func(s string) bot.BotMove {
		bm := bot.BotMove(s)
		payload, err := bm.Payload()
		if err != nil {
			panic(fmt.Sprintf("borderwatch: bad move %s: %v", s, err))
		}
		act, err := parseAction(payload)
		if err != nil {
			panic(fmt.Sprintf("borderwatch: bad move %s: %v", s, err))
		}
		m.index[bm] = act
		return bm
	}
	for i := 0; i < numPosts; i++ {
		m.claim[i] = reg(fmt.Sprintf(`{"action":"claim","post":%d}`, i))
	}
	for c := Card(0); c < cardEnd; c++ {
		if !c.placesOnSide() && !c.isTerrain() {
			continue
		}
		for i := 0; i < numPosts; i++ {
			m.place[c][i] = reg(fmt.Sprintf(`{"action":"play","card":"%s","post":%d}`, c, i))
		}
	}
	m.scout = reg(`{"action":"play","card":"ORD_SCOUT"}`)
	m.pass = reg(`{"action":"pass"}`)
	for d := 0; d < 2; d++ {
		m.draw[d] = reg(fmt.Sprintf(`{"action":"draw","deck":"%s"}`, deckNames[d]))
		m.scoutDraw[d] = reg(fmt.Sprintf(`{"action":"scout_draw","deck":"%s"}`, deckNames[d]))
	}
	for i := 0; i < numPosts; i++ {
		for c := Card(0); c < cardEnd; c++ {
			if !c.placesOnSide() {
				continue
			}
			for to := -1; to < numPosts; to++ {
				if to != i {
					m.redeploy[i][c][to+1] = reg(fmt.Sprintf(`{"action":"play","card":"ORD_REDEPLOY","post":%d,"target":"%s","to_post":%d}`, i, c, to))
				}
			}
			m.ambush[i][c] = reg(fmt.Sprintf(`{"action":"play","card":"ORD_AMBUSH","post":%d,"target":"%s"}`, i, c))
			if c.isTroop() {
				for to := 0; to < numPosts; to++ {
					if to != i {
						m.defector[i][c][to] = reg(fmt.Sprintf(`{"action":"play","card":"ORD_DEFECTOR","post":%d,"target":"%s","to_post":%d}`, i, c, to))
					}
				}
			}
		}
	}
	for c := Card(0); c < cardEnd; c++ {
		m.scoutReturn[c][numCards] = reg(fmt.Sprintf(`{"action":"scout_return","cards":["%s"]}`, c))
		for d := Card(0); d < cardEnd; d++ {
			m.scoutReturn[c][d] = reg(fmt.Sprintf(`{"action":"scout_return","cards":["%s","%s"]}`, c, d))
		}
	}
	mt = m
}

func parseMove(m bot.BotMove) (action, bool) {
	if act, ok := moves().index[m]; ok {
		return act, true
	}
	payload, err := m.Payload()
	if err != nil {
		return action{}, false
	}
	act, err := parseAction(payload)
	return act, err == nil
}

// ---------------------------------------------------------------------------
// Simulation state
// ---------------------------------------------------------------------------

// simState is the adapter's fast BotGameState.
type simState struct {
	players [2]string
	t       table
	plies   int
	// forgot holds the Troop cards on the board or in the discard pile
	// that the searching bot forgot in this world (the memory axis). Its
	// move scores, claims and evaluation treat them as still unplayed;
	// zero at full memory.
	forgot troopMask
}

func (s *simState) Clone() bot.BotGameState {
	c := *s
	c.t = s.t.clone()
	return &c
}

// EngineState renders the simulation as a full engine state. The MCTS engine
// never calls it; it exists to satisfy bot.BotGameState and for debugging.
func (s *simState) EngineState() engine.GameState {
	w := wireState{Players: s.players[:]}
	writeTable(&w, &s.t)
	return engine.GameState{CurrentPlayerID: engine.PlayerID(s.players[s.t.current]), Data: encodeWire(&w)}
}

// view is what any observer can read from an engine state, full or
// filtered, plus the public counts Determinize needs.
type view struct {
	sim        simState
	handCounts [2]int
	handOrders [2]int
	deckCounts [2]int
}

func readView(es engine.GameState) (view, bool) {
	var v view
	w, err := decodeWire(es.Data)
	if err != nil {
		return v, false
	}
	t, err := tableFromWire(&w, string(es.CurrentPlayerID))
	if err != nil {
		return v, false
	}
	copy(v.sim.players[:], w.Players)
	v.sim.t = t
	for s, id := range w.Players {
		v.handCounts[s] = w.HandCounts[id]
		v.handOrders[s] = w.HandOrders[id]
	}
	v.deckCounts = [2]int{w.TroopCount, w.OrderCount}
	// Filtered states carry deck counts, not contents. Placeholders keep
	// the deck sizes (draw moves depend on them); Determinize replaces them
	// before anything is drawn.
	for d := 0; d < 2; d++ {
		if len(v.sim.t.decks[d]) != v.deckCounts[d] {
			v.sim.t.decks[d] = slices.Repeat([]Card{cardNone}, v.deckCounts[d])
		}
	}
	return v, true
}

func viewOfSim(ss *simState) view {
	v := view{sim: *ss}
	v.sim.t = ss.t.clone()
	for s := 0; s < 2; s++ {
		v.handCounts[s] = int(ss.t.hands[s].n)
		v.handOrders[s] = ss.t.hands[s].orders()
		v.deckCounts[s] = len(ss.t.decks[s])
	}
	return v
}

// sim returns s as a simState. Engine-backed states are read as they are,
// which is enough for the current player's moves.
func sim(s bot.BotGameState) (*simState, bool) {
	if ss, ok := s.(*simState); ok {
		return ss, true
	}
	v, ok := readView(s.EngineState())
	if !ok {
		return nil, false
	}
	return &v.sim, true
}

// ---------------------------------------------------------------------------
// BotAdapter
// ---------------------------------------------------------------------------

func (a *Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	if ss, ok := s.(*simState); ok {
		return engine.PlayerID(ss.players[ss.t.current])
	}
	return s.EngineState().CurrentPlayerID
}

// Determinize samples the hidden information as described in the package
// comment. It never reads the opponent's hand, the deck contents or the
// opponent's Scout Report draws and deck knowledge.
func (a *Adapter) Determinize(s bot.BotGameState, observer engine.PlayerID) bot.BotGameState {
	var v view
	if ss, ok := s.(*simState); ok {
		v = viewOfSim(ss)
	} else {
		var ok bool
		if v, ok = readView(s.EngineState()); !ok {
			return s
		}
	}
	out := v.sim
	out.plies = 0
	out.forgot = 0
	o := seatOf(out.players[:], string(observer))
	if out.t.phase == phaseOver {
		return &out
	}
	if o < 0 {
		// Only seated players are searched for; never hand back a state
		// whose decks may still hold readView's placeholders.
		return s
	}
	opp := 1 - o
	t := &out.t

	var unseen [numCards]int
	for c := Card(0); c < numTroops; c++ {
		unseen[c] = 1
	}
	if t.orders {
		for _, c := range orderDeckComposition {
			unseen[c]++
		}
	}
	seen := func(c Card) {
		if c >= 0 && unseen[c] > 0 {
			unseen[c]--
		}
	}
	// Played cards (the board), the discard pile and the deck tops the
	// observer put back come from the history. A forgetful bot drops each
	// played or discarded card, and each deck's known tops as a whole, with
	// probability Forgetting in this world: what it forgets counts as
	// unseen, so it may also sit in the opponent's hand or a deck.
	forgetting := a.personality.Forgetting > 0
	recall := func(c Card) {
		if !forgetting || !a.personality.Forgets(a.float()) {
			seen(c)
			return
		}
		if c.isTroop() {
			out.forgot |= 1 << uint(c)
		}
	}
	for i := range t.posts {
		po := &t.posts[i]
		for side := 0; side < 2; side++ {
			for _, c := range po.sides[side].list() {
				recall(c)
			}
		}
		if po.blizzard {
			recall(OrdBlizzard)
		}
		if po.trench {
			recall(OrdTrench)
		}
	}
	for _, c := range t.discard {
		recall(c)
	}
	for _, c := range t.hands[o].list() {
		seen(c)
	}
	for d := 0; d < 2; d++ {
		if forgetting && len(t.known[o][d]) > 0 && a.personality.Forgets(a.float()) {
			t.known[o][d] = nil
		}
		for _, c := range t.known[o][d] {
			seen(c)
		}
	}

	var troops, orders []Card
	for c := Card(0); c < cardEnd; c++ {
		for i := 0; i < unseen[c]; i++ {
			if c.isTroop() {
				troops = append(troops, c)
			} else {
				orders = append(orders, c)
			}
		}
	}
	a.shuffle(troops)
	a.shuffle(orders)

	// Opponent hand: its public Order card count, the rest Troop cards.
	h := &t.hands[opp]
	*h = hand{}
	for i := range h.cards {
		h.cards[i] = cardNone
	}
	needO := min(v.handOrders[opp], len(orders))
	needT := min(v.handCounts[opp]-v.handOrders[opp], len(troops))
	for _, c := range orders[:needO] {
		h.add(c)
	}
	for _, c := range troops[:needT] {
		h.add(c)
	}
	troops, orders = troops[needT:], orders[needO:]

	rest := [2][]Card{troops, orders}
	for d := 0; d < 2; d++ {
		deck := append([]Card{}, t.known[o][d]...)
		want := max(v.deckCounts[d]-len(deck), 0)
		deck = append(deck, rest[d][:min(want, len(rest[d]))]...)
		t.decks[d] = deck
		t.known[opp][d] = nil
	}
	if int(t.current) != o {
		// The opponent's Scout Report draws are unknown; only timeouts use them.
		t.scoutDrawn = nil
	}
	return &out
}

// IsTerminal is true when the game is over or the rollout reached its depth.
func (a *Adapter) IsTerminal(s bot.BotGameState) bool {
	if ss, ok := s.(*simState); ok {
		return ss.t.phase == phaseOver || ss.plies >= maxRolloutPlies
	}
	phase, _ := s.EngineState().Data["phase"].(string)
	return phase == phaseNames[phaseOver]
}

// Result scores a terminal state for playerID: 1, 0 or 0.5 for a finished
// game, the evaluate estimate for a rollout that hit its depth.
func (a *Adapter) Result(s bot.BotGameState, playerID engine.PlayerID) float64 {
	ss, ok := sim(s)
	if !ok {
		return 0.5
	}
	seat := seatOf(ss.players[:], string(playerID))
	if seat < 0 {
		return 0.5
	}
	if ss.t.phase == phaseOver {
		switch int(ss.t.winner) {
		case seat:
			return 1
		case noSeat:
			return 0.5
		}
		return 0
	}
	return evaluate(&ss.t, seat, ss.forgot)
}

// ApplyMove applies m to a copy of s. A move that is illegal in this
// determinization (IS-MCTS reuses tree moves across samples) is replaced by
// the rollout policy's choice.
func (a *Adapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	src, ok := s.(*simState)
	if !ok {
		// An engine-backed state may hide the decks: sample them from the
		// mover's point of view first.
		src, ok = a.Determinize(s, a.CurrentPlayer(s)).(*simState)
		if !ok {
			return s
		}
	}
	if src.t.phase == phaseOver {
		return s
	}
	next := *src
	next.t = src.t.clone()
	seat := int(next.t.current)
	act, ok := parseMove(m)
	if !ok || act.kind == actTimeout || next.t.validate(seat, act) != nil {
		ms := a.ValidMoves(&next)
		if len(ms) == 0 {
			next.t.finish(noSeat, reasonStalemate)
			return &next
		}
		act, _ = parseMove(a.RolloutPolicy(&next, ms))
	}
	next.t.apply(seat, act)
	next.plies++
	return &next
}

// ValidMoves enumerates the current player's moves, pruned and ordered as
// described in the package comment.
func (a *Adapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	ss, ok := sim(s)
	if !ok || ss.t.phase == phaseOver {
		return nil
	}
	return a.prunedMoves(&ss.t, int(ss.t.current), ss.forgot)
}

// RolloutPolicy takes the best-ranked move, or a random one with
// probability rolloutEpsilon so rollouts keep some breadth.
func (a *Adapter) RolloutPolicy(_ bot.BotGameState, ms []bot.BotMove) bot.BotMove {
	if len(ms) > 1 && a.float() < rolloutEpsilon {
		return ms[a.intn(len(ms))]
	}
	return ms[0]
}

// ---------------------------------------------------------------------------
// Move enumeration
// ---------------------------------------------------------------------------

type scoredMove struct {
	m    bot.BotMove
	s    float64
	card Card
}

// allLegalMoves lists every legal move of seat without pruning (tests and
// the random baseline use it).
func allLegalMoves(t *table, seat int) []bot.BotMove {
	var out []bot.BotMove
	for _, sm := range candidates(t, seat, nil, 0) {
		out = append(out, sm.m)
	}
	return out
}

// prunedMoves is the bot's move list, best first. forgot is the simState's
// set of forgotten Troop cards, which the bot believes are still unplayed.
func (a *Adapter) prunedMoves(t *table, seat int, forgot troopMask) []bot.BotMove {
	if t.phase == phaseClaim {
		pool := t.publicPool() | forgot
		for i := range t.posts {
			if t.claimable(seat, i, pool) {
				return []bot.BotMove{moves().claim[i]}
			}
		}
	}
	cands := candidates(t, seat, a, forgot)
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].s > cands[j].s })
	limit, perCard := len(cands), len(cands)
	switch t.phase {
	case phaseClaim:
		limit, perCard = maxPlays, maxPerCard
	case phaseScoutReturn:
		limit = maxReturns
	}
	out := make([]bot.BotMove, 0, min(limit, len(cands)))
	var used [numCards]int
	for _, c := range cands {
		if len(out) >= limit {
			break
		}
		if c.card >= 0 {
			if used[c.card] >= perCard {
				continue
			}
			used[c.card]++
		}
		out = append(out, c.m)
	}
	return out
}

// candidates enumerates every legal move of seat. With a non-nil adapter
// each move also gets its heuristic score. Claims are proved against the
// public pool plus forgot, so a forgetful bot offers only the claims it can
// prove from what it remembers (a subset of the legal ones).
func candidates(t *table, seat int, a *Adapter, forgot troopMask) []scoredMove {
	mv := moves()
	var out []scoredMove
	var ctx *scoreCtx
	if a != nil {
		ctx = newScoreCtx(t, seat, a.personality, forgot)
	}
	score := func(f func() float64) float64 {
		if ctx == nil {
			return 0
		}
		return f()
	}
	switch t.phase {
	case phaseOver:
		return nil
	case phaseDraw, phaseScoutDraw:
		for d := deckID(0); d < 2; d++ {
			if len(t.decks[d]) == 0 {
				continue
			}
			m := mv.draw[d]
			if t.phase == phaseScoutDraw {
				m = mv.scoutDraw[d]
			}
			out = append(out, scoredMove{m: m, s: score(func() float64 { return ctx.drawScore(d) }), card: cardNone})
		}
		return out
	case phaseScoutReturn:
		h := t.hands[seat].list()
		if len(h) == 1 {
			return []scoredMove{{m: mv.scoutReturn[h[0]][numCards], card: cardNone}}
		}
		seenPair := map[[2]Card]bool{}
		for i := range h {
			for j := range h {
				if i == j {
					continue
				}
				key := [2]Card{h[i], h[j]}
				if seenPair[key] {
					continue
				}
				seenPair[key] = true
				out = append(out, scoredMove{
					m:    mv.scoutReturn[h[i]][h[j]],
					s:    score(func() float64 { return ctx.returnScore(h[i], h[j]) }),
					card: cardNone,
				})
			}
		}
		return out
	}

	// Start of turn: claims and plays.
	pool := t.publicPool() | forgot
	for i := range t.posts {
		if t.claimable(seat, i, pool) {
			out = append(out, scoredMove{m: mv.claim[i], s: 100, card: cardNone})
		}
	}
	var done [numCards]bool
	opp := 1 - seat
	for _, c := range t.hands[seat].list() {
		if done[c] || !t.cardPlayable(seat, c) {
			continue
		}
		done[c] = true
		switch {
		case c.placesOnSide():
			for i := range t.posts {
				if t.posts[i].open(seat) {
					out = append(out, scoredMove{m: mv.place[c][i], s: score(func() float64 { return ctx.placeScore(c, i) }), card: c})
				}
			}
		case c.isTerrain():
			for i := range t.posts {
				if t.posts[i].contested() {
					out = append(out, scoredMove{m: mv.place[c][i], s: score(func() float64 { return ctx.terrainScore(c, i) }), card: c})
				}
			}
		case c == OrdScout:
			out = append(out, scoredMove{m: mv.scout, s: score(ctx.scoutScore), card: c})
		case c == OrdRedeploy:
			for i := range t.posts {
				if !t.posts[i].contested() {
					continue
				}
				for _, x := range t.posts[i].sides[seat].list() {
					for to := -1; to < numPosts; to++ {
						if to == i || (to >= 0 && !t.posts[to].open(seat)) {
							continue
						}
						out = append(out, scoredMove{m: mv.redeploy[i][x][to+1], s: score(func() float64 { return ctx.redeployScore(i, x, to) }), card: c})
					}
				}
			}
		case c == OrdAmbush:
			for i := range t.posts {
				if !t.posts[i].contested() {
					continue
				}
				for _, x := range t.posts[i].sides[opp].list() {
					out = append(out, scoredMove{m: mv.ambush[i][x], s: score(func() float64 { return ctx.ambushScore(i, x) }), card: c})
				}
			}
		case c == OrdDefector:
			for i := range t.posts {
				if !t.posts[i].contested() {
					continue
				}
				for _, x := range t.posts[i].sides[opp].list() {
					if !x.isTroop() {
						continue
					}
					for to := 0; to < numPosts; to++ {
						if to != i && t.posts[to].open(seat) {
							out = append(out, scoredMove{m: mv.defector[i][x][to], s: score(func() float64 { return ctx.defectorScore(i, x, to) }), card: c})
						}
					}
				}
			}
		}
	}
	if len(out) == 0 {
		out = append(out, scoredMove{m: mv.pass, card: cardNone})
	}
	return out
}

// ---------------------------------------------------------------------------
// Heuristics
// ---------------------------------------------------------------------------

// scoreCtx caches what every move score of one position needs.
type scoreCtx struct {
	t      *table
	seat   int
	aggr   float64
	risk   float64
	pool   troopMask
	weight [numPosts]float64
}

func newScoreCtx(t *table, seat int, p bot.PersonalityProfile, forgot troopMask) *scoreCtx {
	c := &scoreCtx{t: t, seat: seat, aggr: p.Aggressiveness, risk: p.RiskAversion, pool: t.publicPool() | forgot}
	for i := range t.posts {
		w := 1.0
		for _, j := range [2]int{i - 1, i + 1} {
			if j < 0 || j >= numPosts {
				continue
			}
			// A neighbour secured by either player raises the stakes: it can
			// extend our line or block theirs.
			if t.posts[j].owner != noSeat {
				w += 0.35
			}
		}
		// Central posts take part in more lines of three.
		if i >= 2 && i <= 6 {
			w += 0.1
		}
		c.weight[i] = w
	}
	return c
}

// shape is a cheap estimate of the formation a partial side is heading for:
// the tier it could still become (ignoring which cards remain) and its sum.
func shape(cards []Card, capacity int, blizzard bool) float64 {
	nt, wilds, sum := 0, 0, 0
	f0, v0 := -1, -1
	sameF, sameV := true, true
	var seen valueMask
	distinct := true
	lo, hi := numValues+1, 0
	for _, c := range cards {
		if !c.isTroop() {
			wilds++
			sum += wildValues(c).highest()
			continue
		}
		nt++
		v := c.value()
		sum += v
		if f0 < 0 {
			f0, v0 = c.faction(), v
		}
		if c.faction() != f0 {
			sameF = false
		}
		if v != v0 {
			sameV = false
		}
		if seen.has(v) {
			distinct = false
		}
		seen |= 1 << uint(v)
		lo, hi = min(lo, v), max(hi, v)
	}
	avg := float64(sum) / float64(max(len(cards), 1))
	if blizzard {
		return 1 + avg/4.5
	}
	tier := tierSum
	canRun := distinct && (nt == 0 || hi-lo <= capacity-1)
	switch {
	case sameF && canRun:
		tier = tierColorRun
	case sameV && nt > 0:
		tier = tierSameValue
	case sameF:
		tier = tierColor
	case canRun:
		tier = tierRun
	}
	return float64(tier) + avg/9
}

func appendCard(cards []Card, c Card) []Card {
	out := make([]Card, 0, len(cards)+1)
	return append(append(out, cards...), c)
}

func withoutCard(cards []Card, c Card) []Card {
	out := make([]Card, 0, len(cards))
	removed := false
	for _, x := range cards {
		if x == c && !removed {
			removed = true
			continue
		}
		out = append(out, x)
	}
	return out
}

// placeScore rates putting c on seat's side of post i.
func (x *scoreCtx) placeScore(c Card, i int) float64 {
	t := x.t
	po := &t.posts[i]
	capacity := po.capacity()
	mine := po.sides[x.seat].list()
	after := appendCard(mine, c)
	sc := shape(after, capacity, po.blizzard)
	fill := float64(len(after)) / float64(capacity)
	s := sc * (0.55 + 0.45*fill)
	if !po.blizzard && strengthTierOf(sc) == tierColorRun {
		s += 0.4 * x.aggr
	}
	if len(after) == capacity {
		spec := specOf(after)
		strength := bestFormation(&spec, 0, 0, capacity, po.blizzard)
		opp := 1 - x.seat
		pool := x.pool
		if c.isTroop() {
			pool &^= 1 << uint(c)
		}
		if po.full(opp) {
			theirs := t.sideStrength(i, opp)
			if strength > theirs {
				s += 3 + x.risk
			} else {
				s -= 2.5
			}
		} else if strength > t.potential(i, opp, pool) {
			s += 2.5 + 1.5*x.risk
		} else {
			s += 0.3*float64(strengthTier(strength)) - 0.6
		}
	}
	// Wilds are scarce: spend them where they matter.
	if c.isWild() {
		s -= 0.6 + 0.4*(1-x.aggr)
	}
	return s * x.weight[i]
}

func strengthTierOf(shapeScore float64) int { return int(shapeScore) }

// terrainScore rates Blizzard or Trench on post i.
func (x *scoreCtx) terrainScore(c Card, i int) float64 {
	po := &x.t.posts[i]
	mine, theirs := po.sides[x.seat].list(), po.sides[1-x.seat].list()
	if len(mine) == 0 && len(theirs) == 0 {
		return -1
	}
	capacity := po.capacity()
	ms, ts := shape(mine, capacity, po.blizzard), shape(theirs, capacity, po.blizzard)
	var gain float64
	if c == OrdBlizzard {
		mb, tb := shape(mine, capacity, true), shape(theirs, capacity, true)
		gain = (mb - tb) - (ms - ts)
	} else {
		// Trench reopens a full side: good when the opponent's full side
		// is ahead of ours, bad when ours is.
		switch {
		case po.full(1-x.seat) && ts > ms:
			gain = 1.2
		case po.full(x.seat) && ms > ts:
			gain = -1.2
		default:
			gain = 0.1 * (ms - ts)
		}
	}
	return (gain - 0.3 + 0.3*x.aggr) * x.weight[i]
}

func (x *scoreCtx) scoutScore() float64 {
	return 0.8 + 0.3*x.aggr - 0.3*x.risk
}

// sideLoss is how much removing c hurts a side's prospects.
func sideLoss(po *post, side int, c Card) float64 {
	cards := po.sides[side].list()
	capacity := po.capacity()
	before := shape(cards, capacity, po.blizzard) * float64(len(cards)) / float64(capacity)
	rest := withoutCard(cards, c)
	after := 0.0
	if len(rest) > 0 {
		after = shape(rest, capacity, po.blizzard) * float64(len(rest)) / float64(capacity)
	}
	loss := before - after
	if po.full(side) {
		loss += 0.8
	}
	return loss
}

func (x *scoreCtx) redeployScore(from int, c Card, to int) float64 {
	po := &x.t.posts[from]
	loss := sideLoss(po, x.seat, c)
	if to < 0 {
		// Discarding helps only when the card spoils its formation.
		return (-loss - 0.8) * x.weight[from]
	}
	return x.placeScore(c, to) - loss*x.weight[from] - 0.6
}

func (x *scoreCtx) ambushScore(i int, c Card) float64 {
	po := &x.t.posts[i]
	opp := 1 - x.seat
	s := sideLoss(po, opp, c)
	if x.t.claimable(opp, i, x.pool) {
		s += 1.5
	}
	return (s - 0.2 + 0.3*x.aggr) * x.weight[i]
}

func (x *scoreCtx) defectorScore(from int, c Card, to int) float64 {
	return x.ambushScore(from, c) + 0.8*x.placeScore(c, to)
}

func (x *scoreCtx) drawScore(d deckID) float64 {
	if d == deckTroop {
		return 1
	}
	h := &x.t.hands[x.seat]
	orders := h.orders()
	return 1.15 + 0.3*x.aggr - 0.35*float64(orders)
}

// keepValue estimates how useful card c is in hand.
func (x *scoreCtx) keepValue(c Card) float64 {
	if c.isOrder() {
		return 1.5 + 0.3*x.aggr
	}
	best := 0.0
	for i := range x.t.posts {
		if x.t.posts[i].open(x.seat) {
			po := &x.t.posts[i]
			best = max(best, shape(appendCard(po.sides[x.seat].list(), c), po.capacity(), po.blizzard))
		}
	}
	return best
}

// returnScore prefers putting back the two least useful cards.
func (x *scoreCtx) returnScore(c1, c2 Card) float64 {
	return -(x.keepValue(c1) + x.keepValue(c2))
}

// ---------------------------------------------------------------------------
// Evaluation
// ---------------------------------------------------------------------------

// evaluate estimates seat's winning chances in an unfinished game. Each
// contested post gets a probability that seat takes it, from claimability
// and from comparing the best formations both sides can still reach; the
// chances of a line of three and of a majority follow from those. forgot
// adds the Troop cards a forgetful bot believes are still unplayed.
func evaluate(t *table, seat int, forgot troopMask) float64 {
	pool := t.publicPool() | forgot
	opp := 1 - seat
	var q [numPosts]float64
	for i := range t.posts {
		po := &t.posts[i]
		switch {
		case int(po.owner) == seat:
			q[i] = 1
		case int(po.owner) == opp:
			q[i] = 0
		case t.claimable(seat, i, pool):
			q[i] = 0.95
		case t.claimable(opp, i, pool):
			q[i] = 0.05
		default:
			mine, theirs := t.potential(i, seat, pool), t.potential(i, opp, pool)
			d := float64(strengthTier(mine)-strengthTier(theirs))*0.7 + float64(strengthSum(mine)-strengthSum(theirs))/12
			switch {
			case mine == strengthNone && theirs == strengthNone:
				// Neither side can ever fill: nobody will claim it.
				q[i] = 0.5
				continue
			case mine == strengthNone:
				d = -2
			case theirs == strengthNone:
				d = 2
			}
			filled := float64(po.sides[seat].n+po.sides[opp].n) / float64(2*po.capacity())
			q[i] = 0.5 + 0.5*math.Tanh(d*(0.4+0.6*filled))
		}
	}
	lineMe, lineOpp, sum := 0.0, 0.0, 0.0
	for i := range q {
		sum += q[i]
		// q is a [numPosts] array and i+2 < numPosts bounds both lines;
		// gosec's G602 does not follow the guard.
		if i+2 < numPosts {
			lineMe = max(lineMe, q[i]*q[i+1]*q[i+2])               //nolint:gosec // G602: bounded by the guard above
			lineOpp = max(lineOpp, (1-q[i])*(1-q[i+1])*(1-q[i+2])) //nolint:gosec // G602: bounded by the guard above
		}
	}
	x := 2.5*(lineMe-lineOpp) + 0.35*(sum-(numPosts-sum))
	return 0.5 + 0.5*math.Tanh(x)
}
