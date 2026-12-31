package centralyard

// Bot adapter for Central Yard.
//
// # Search horizon
//
// The adapter searches one round at a time: its simulation state ends when
// the round ends, and Result scores that round. Rounds are independent (every
// round is a fresh deal), so maximising the current round is the same goal as
// winning the match, and it keeps a Standard Match rollout three times
// shorter. The simulation applies the no-progress rule (20 turns without a
// Supply Deck draw or a sale end the round) from the state's counter, and a
// simulated round is also capped at maxRolloutPlies as a backstop.
//
// # Determinization
//
// Hidden information is the opponent's hand, the Supply Deck order and every
// Bonus Token value (including the bot's own, which the rules keep face-down
// until the round is revealed). Determinize works from the observer's view
// only, so it gives the same result for the full server state and for the
// filtered state the bot-runner receives:
//
//  1. Unseen pool = 55-card deck minus the observer's hand, the Market,
//     the discard pile, both Favors zones and the cards the opponent is
//     publicly known to hold (known_cards).
//  2. Opponent hand = known cards + a sample of non-Guard cards from the pool
//     up to hand_counts[opponent] (hands never hold Guards).
//  3. Deck = the rest of the pool, shuffled.
//  4. Bonus Tokens: per tier, the full value list is shuffled and dealt first
//     to every earned token of that tier, then to the remaining stack.
//
// A forgetful bot (bot.PersonalityProfile.Forgetting above zero) leaves out
// of step 1, per world and with that probability, each discarded card (it
// may then sit in the opponent's hand or the deck as well) and each of the
// opponent's known cards (that slot of the hand is sampled like the rest).
// The deck keeps its real size.
//
// # Move pruning
//
// Take, take-all-Guards and every sell size are enumerated in full. A
// multi-swap can have hundreds of variants, so ValidMoves keeps only:
//
//   - one representative per multiset of goods types taken (slots holding the
//     same type are interchangeable);
//   - at most two give variants per take: Guards first, then goods first,
//     with goods given cheapest-first by keepValue and never of a taken type;
//   - the maxExchanges best by exchangeGain, which favours takes that grow a
//     set the bot already holds (building toward sales and bonus tiers).
//
// # Rollout policy
//
// Epsilon-greedy over a cheap heuristic (scoreMove): sell when the top tokens
// or a bonus tier make it worth it, take cards that grow sets, keep the
// Favors majority in mind for yard control, and avoid handing the
// opponent cards it is known to collect. Aggressiveness pushes for bigger
// sets and more exchanges; RiskAversion cashes in earlier and protects the
// yard control majority.

import (
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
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
	maxExchanges    = 10
	maxRolloutPlies = 160
	rolloutEpsilon  = 0.15
)

// expectedBonus is the mean value of each tier's tokens.
var expectedBonus = [numTiers]float64{14.0 / 7, 30.0 / 6, 45.0 / 5}

// Adapter implements bot.BotAdapter for Central Yard.
type Adapter struct {
	personality bot.PersonalityProfile

	mu  sync.Mutex
	rng *rand.Rand

	moveCache sync.Map // bot.BotMove -> action
}

// NewAdapter returns an adapter with neutral heuristic weights.
func NewAdapter() *Adapter { return NewAdapterWithProfile(bot.PersonalityProfile{}) }

// NewAdapterWithProfile returns an adapter whose rollout policy is biased by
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

// ---------------------------------------------------------------------------
// Simulation state
// ---------------------------------------------------------------------------

// simState is the adapter's fast BotGameState. It covers a single round;
// over is set when that round ends (or the ply cap is hit).
type simState struct {
	players    [2]string
	mode       string
	seals      [2]int
	sealsToWin int
	round      int
	current    int
	t          table
	over       bool
	plies      int
}

func (s *simState) Clone() bot.BotGameState {
	c := *s
	c.t = s.t.clone()
	return &c
}

// EngineState renders the simulation as a full engine state. The MCTS engine
// never calls it; it exists to satisfy bot.BotGameState and for debugging.
func (s *simState) EngineState() engine.GameState {
	w := wireState{
		Players:    s.players[:],
		Mode:       s.mode,
		SealsToWin: s.sealsToWin,
		Seals:      map[string]int{s.players[0]: s.seals[0], s.players[1]: s.seals[1]},
		Round:      s.round,
		Phase:      phasePlaying,
		Rounds:     []wireRound{},
	}
	writeTable(&w, &s.t)
	return engine.GameState{CurrentPlayerID: engine.PlayerID(s.players[s.current]), Data: encodeWire(&w)}
}

// view is what an observer can read from an engine state, full or filtered.
type view struct {
	sim         simState
	gameOver    bool
	winnerID    string
	handCounts  [2]int
	bonusCounts [numTiers]int
}

// readView decodes an engine state without trusting hidden fields: the
// opponent's hand, the deck order and bonus values are left for Determinize.
func readView(es engine.GameState) (view, bool) {
	var v view
	w, err := decodeWire(es.Data)
	if err != nil {
		return v, false
	}
	v.gameOver = w.Phase == phaseGameOver
	v.winnerID = w.WinnerID
	s := &v.sim
	copy(s.players[:], w.Players)
	s.mode = w.Mode
	s.sealsToWin = w.SealsToWin
	s.round = w.Round
	s.current = max(seatOf(w.Players, string(es.CurrentPlayerID)), 0)
	for p, id := range w.Players {
		s.seals[p] = w.Seals[id]
		v.handCounts[p] = w.HandCounts[id]
		s.t.Favors[p] = int8(w.Favors[id])
		s.t.Hands[p], _ = handCounts(w.Hands[id])
		s.t.Known[p], _ = handCounts(w.KnownCards[id])
		for _, tok := range w.Earned[id].Goods {
			if c, ok := parseCard(tok.Good); ok {
				s.t.EarnedGoods[p] = append(s.t.EarnedGoods[p], goodsToken{Good: c, Value: int8(tok.Value)})
			}
		}
		for _, tok := range w.Earned[id].Bonus {
			if tier, ok := parseTier(tok.Tier); ok {
				s.t.EarnedBonus[p] = append(s.t.EarnedBonus[p], bonusToken{Tier: int8(tier)})
			}
		}
	}
	for i := range s.t.Market {
		s.t.Market[i] = cardNone
		if i < len(w.Market) {
			if c, ok := parseCard(w.Market[i]); ok {
				s.t.Market[i] = c
			}
		}
	}
	s.t.Discard, _ = parseCards(w.Discard)
	s.t.Idle = int8(min(max(w.NoProgress, 0), noProgressLimit-1))
	for g := Card(0); g < numGoods; g++ {
		s.t.GoodsLeft[g] = int8(len(w.GoodsTokens[g.String()]))
	}
	for i := 0; i < numTiers; i++ {
		v.bonusCounts[i] = w.BonusCounts[tierNames[i]]
	}
	return v, true
}

// sim returns s as a simState. Engine-backed states are read without hidden
// information, which is enough for the current player's moves.
func sim(s bot.BotGameState) (*simState, bool) {
	if ss, ok := s.(*simState); ok {
		return ss, true
	}
	v, ok := readView(s.EngineState())
	if !ok {
		return nil, false
	}
	v.sim.over = v.gameOver
	return &v.sim, true
}

// ---------------------------------------------------------------------------
// BotAdapter
// ---------------------------------------------------------------------------

func (a *Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	if ss, ok := s.(*simState); ok {
		return engine.PlayerID(ss.players[ss.current])
	}
	return s.EngineState().CurrentPlayerID
}

// Determinize samples the hidden information as described in the package
// comment. It never reads the opponent's hand, the deck or bonus values.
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
	out.over = v.gameOver
	if out.over {
		return &out
	}
	o := seatOf(out.players[:], string(observer))
	if o < 0 {
		return &out
	}
	opp := 1 - o
	t := &out.t

	pool := deckComposition
	sub := func(c Card, n int) { pool[c] = max(pool[c]-n, 0) }
	for g := Card(0); g < numGoods; g++ {
		sub(g, int(t.Hands[o][g]))
	}
	for _, c := range t.Market {
		if c != cardNone {
			sub(c, 1)
		}
	}
	sub(Guard, int(t.Favors[0])+int(t.Favors[1]))

	// The discard pile and the opponent's known cards come from the
	// history. A forgetful bot drops each of them with probability
	// Forgetting in this world: a forgotten discard counts as unseen, a
	// forgotten known card as an unknown card of the opponent's hand. The
	// deck keeps its real size, so it is cut after the shuffle.
	forgetting := a.personality.Forgetting > 0
	deckSize := 0
	if forgetting {
		perfect := pool
		for g := Card(0); g < numGoods; g++ {
			perfect[g] = max(perfect[g]-int(t.Known[opp][g]), 0)
		}
		for _, c := range t.Discard {
			perfect[c] = max(perfect[c]-1, 0)
		}
		deckSize = sumPool(perfect) - max(v.handCounts[opp]-sumCounts(t.Known[opp]), 0)
		t.Known[opp] = a.recallKnown(t.Known[opp])
	}
	for g := Card(0); g < numGoods; g++ {
		sub(g, int(t.Known[opp][g]))
	}
	for _, c := range t.Discard {
		if !forgetting || !a.personality.Forgets(a.float()) {
			sub(c, 1)
		}
	}

	// Opponent hand: known cards plus a uniform sample of unseen goods.
	t.Hands[opp] = t.Known[opp]
	need := v.handCounts[opp] - sumCounts(t.Known[opp])
	goods := make([]Card, 0, 52)
	for g := Card(0); g < numGoods; g++ {
		for i := 0; i < pool[g]; i++ {
			goods = append(goods, g)
		}
	}
	a.shuffleCards(goods)
	for i := 0; i < need && i < len(goods); i++ {
		t.Hands[opp][goods[i]]++
		pool[goods[i]]--
	}

	deck := make([]Card, 0, 52)
	for c := Card(0); c <= Guard; c++ {
		for i := 0; i < pool[c]; i++ {
			deck = append(deck, c)
		}
	}
	a.shuffleCards(deck)
	if forgetting {
		deck = deck[:min(max(deckSize, 0), len(deck))]
	}
	t.Deck = deck

	// Bonus values: earned tokens first, then the face-down stack.
	for tier := 0; tier < numTiers; tier++ {
		vals := append([]int8(nil), bonusTokenValues[tier]...)
		a.shuffleInt8(vals)
		k := 0
		for p := 0; p < 2; p++ {
			for i := range t.EarnedBonus[p] {
				if int(t.EarnedBonus[p][i].Tier) == tier && k < len(vals) {
					t.EarnedBonus[p][i].Value = vals[k]
					k++
				}
			}
		}
		rest := vals[k:]
		t.Bonus[tier] = append([]int8(nil), rest[:min(v.bonusCounts[tier], len(rest))]...)
	}
	return &out
}

// viewOfSim strips a simulation state back to an observer-safe view so that
// Determinize can be re-run on an already determinized state.
func viewOfSim(ss *simState) view {
	v := view{sim: *ss, gameOver: ss.over}
	v.sim.t = ss.t.clone()
	for p := 0; p < 2; p++ {
		v.handCounts[p] = ss.t.handSize(p)
	}
	for i := 0; i < numTiers; i++ {
		v.bonusCounts[i] = len(ss.t.Bonus[i])
	}
	return v
}

// recallKnown returns the known cards a forgetful bot still remembers in
// one world, deciding card by card in goods order.
func (a *Adapter) recallKnown(known [numGoods]int8) [numGoods]int8 {
	var out [numGoods]int8
	for g := range known {
		for i := int8(0); i < known[g]; i++ {
			if !a.personality.Forgets(a.float()) {
				out[g]++
			}
		}
	}
	return out
}

func sumPool(p [numGoods + 1]int) int {
	n := 0
	for _, v := range p {
		n += v
	}
	return n
}

func sumCounts(c [numGoods]int8) int {
	n := 0
	for _, v := range c {
		n += int(v)
	}
	return n
}

func (a *Adapter) shuffleCards(cs []Card) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rng.Shuffle(len(cs), func(i, j int) { cs[i], cs[j] = cs[j], cs[i] })
}

func (a *Adapter) shuffleInt8(vs []int8) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rng.Shuffle(len(vs), func(i, j int) { vs[i], vs[j] = vs[j], vs[i] })
}

// IsTerminal is true when the simulated round is over, or for an engine
// state when the match is over.
func (a *Adapter) IsTerminal(s bot.BotGameState) bool {
	if ss, ok := s.(*simState); ok {
		return ss.over
	}
	phase, _ := s.EngineState().Data["phase"].(string)
	return phase == phaseGameOver
}

// Result scores a finished simulated round for playerID: mostly win, loss or
// tie, with a small share for the point margin so the search prefers
// convincing wins over narrow ones.
func (a *Adapter) Result(s bot.BotGameState, playerID engine.PlayerID) float64 {
	ss, ok := s.(*simState)
	if !ok {
		winner, _ := s.EngineState().Data["winner_id"].(string)
		switch winner {
		case "":
			return 0.5
		case string(playerID):
			return 1
		}
		return 0
	}
	p := seatOf(ss.players[:], string(playerID))
	if p < 0 {
		return 0.5
	}
	sc, _ := ss.t.scores()
	w, _ := roundWinner(sc)
	outcome := 0.5
	switch w {
	case p:
		outcome = 1
	case 1 - p:
		outcome = 0
	}
	margin := float64(sc[p].Total - sc[1-p].Total)
	shaped := 0.5 + math.Max(-0.5, math.Min(0.5, margin/40))
	return 0.9*outcome + 0.1*shaped
}

// ApplyMove applies m to a copy of s. The search only applies moves legal in
// the current determinization; as a safeguard, an illegal move is replaced
// by a rollout-policy move, so the substitute is not always the same fixed
// move.
func (a *Adapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	src, ok := sim(s)
	if !ok || src.over {
		return s
	}
	next := *src
	next.t = src.t.clone()
	act, ok := a.parse(m)
	if !ok || act.Kind == actTimeout || next.t.validate(next.current, act) != nil {
		moves := a.ValidMoves(&next)
		if len(moves) == 0 {
			next.over = true
			return &next
		}
		act, _ = a.parse(a.RolloutPolicy(&next, moves))
	}
	roundOver := next.t.apply(next.current, act, nil)
	next.plies++
	if roundOver || next.plies >= maxRolloutPlies {
		next.over = true
		return &next
	}
	next.current = 1 - next.current
	return &next
}

func (a *Adapter) parse(m bot.BotMove) (action, bool) {
	if v, ok := a.moveCache.Load(m); ok {
		return v.(action), true
	}
	payload, err := m.Payload()
	if err != nil {
		return action{}, false
	}
	act, err := parseAction(payload)
	if err != nil {
		return action{}, false
	}
	a.moveCache.Store(m, act)
	return act, true
}

// ValidMoves enumerates the current player's legal moves, with exchanges
// pruned as described in the package comment.
func (a *Adapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	ss, ok := sim(s)
	if !ok || ss.over {
		return nil
	}
	return legalMoves(&ss.t, ss.current)
}

func legalMoves(t *table, p int) []bot.BotMove {
	moves := make([]bot.BotMove, 0, 24)
	if t.marketGuards() > 0 {
		moves = append(moves, `{"action":"take_guards"}`)
	}
	if t.handSize(p) < handLimit {
		var seen [numGoods]bool
		for i, c := range t.Market {
			if c.isGood() && !seen[c] {
				seen[c] = true
				moves = append(moves, bot.BotMove(`{"action":"take_good","slot":`+strconv.Itoa(i)+`}`))
			}
		}
	}
	for g := Card(0); g < numGoods; g++ {
		for k := g.minSale(); k <= int(t.Hands[p][g]); k++ {
			moves = append(moves, sellMove(g, k))
		}
	}
	for _, ex := range exchangeCandidates(t, p) {
		moves = append(moves, ex.move)
	}
	return moves
}

func sellMove(g Card, k int) bot.BotMove {
	return bot.BotMove(`{"action":"sell","count":` + strconv.Itoa(k) + `,"good":"` + g.String() + `"}`)
}

type exchangeOption struct {
	move bot.BotMove
	gain float64
}

// exchangeCandidates returns the pruned exchange moves for seat p, best first.
func exchangeCandidates(t *table, p int) []exchangeOption {
	var goodSlots []int
	for i, c := range t.Market {
		if c.isGood() {
			goodSlots = append(goodSlots, i)
		}
	}
	if len(goodSlots) < 2 {
		return nil
	}
	hs := t.handSize(p)
	seenTakes := map[[numGoods]int8]bool{}
	seenMoves := map[bot.BotMove]bool{}
	var out []exchangeOption

	for mask := 1; mask < 1<<len(goodSlots); mask++ {
		var slots []int
		var taken [numGoods]int8
		for b, slot := range goodSlots {
			if mask&(1<<b) != 0 {
				slots = append(slots, slot)
				taken[t.Market[slot]]++
			}
		}
		n := len(slots)
		if n < 2 || seenTakes[taken] {
			continue
		}
		seenTakes[taken] = true
		minGoods := max(0, hs+n-handLimit)
		for _, guardsFirst := range [2]bool{true, false} {
			give, ok := chooseGive(t, p, taken, n, minGoods, guardsFirst)
			if !ok {
				continue
			}
			m := exchangeMove(slots, give)
			if seenMoves[m] {
				continue
			}
			seenMoves[m] = true
			out = append(out, exchangeOption{move: m, gain: exchangeGain(t, p, taken, give)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].gain > out[j].gain })
	if len(out) > maxExchanges {
		out = out[:maxExchanges]
	}
	return out
}

// chooseGive picks n cards to give for a take of the given types: Guards
// first (or goods first), goods cheapest-first by keepValue and never of a
// taken type. At least minGoods goods must be given to respect the hand limit.
func chooseGive(t *table, p int, taken [numGoods]int8, n, minGoods int, guardsFirst bool) ([]Card, bool) {
	hand := t.Hands[p]
	avail := 0
	for g := 0; g < numGoods; g++ {
		if taken[g] == 0 {
			avail += int(hand[g])
		}
	}
	guards := int(t.Favors[p])
	var nGuards int
	if guardsFirst {
		nGuards = min(guards, n-minGoods)
	} else {
		nGuards = max(0, n-avail)
	}
	nGoods := n - nGuards
	if nGuards > guards || nGoods > avail || nGoods < minGoods || nGuards < 0 {
		return nil, false
	}
	give := make([]Card, 0, n)
	for i := 0; i < nGoods; i++ {
		best := cardNone
		bestVal := math.Inf(1)
		for g := Card(0); g < numGoods; g++ {
			if taken[g] != 0 || hand[g] == 0 {
				continue
			}
			if v := keepValue(t, g, int(hand[g])); v < bestVal {
				best, bestVal = g, v
			}
		}
		// nGoods <= avail guarantees a candidate each round, so best is a
		// good here, never cardNone.
		hand[best]-- //nolint:gosec // G602: best < numGoods, see above
		give = append(give, best)
	}
	for i := 0; i < nGuards; i++ {
		give = append(give, Guard)
	}
	return give, true
}

// keepValue estimates what the count-th card of type g is worth in hand:
// the top token, more for cards that complete a sellable or bonus set.
func keepValue(t *table, g Card, count int) float64 {
	top := float64(t.topGoodsValue(g))
	if t.GoodsLeft[g] == 0 {
		return 0.1
	}
	v := top * (0.6 + 0.25*float64(count))
	if g.isExpensive() && count < 2 {
		v *= 0.7
	}
	return v
}

func exchangeGain(t *table, p int, taken [numGoods]int8, give []Card) float64 {
	gain := 0.0
	for g := Card(0); g < numGoods; g++ {
		if taken[g] == 0 {
			continue
		}
		after := int(t.Hands[p][g]) + int(taken[g])
		gain += float64(taken[g]) * keepValue(t, g, after)
	}
	counts := t.Hands[p]
	for _, c := range give {
		if c == Guard {
			gain -= 1.0
			continue
		}
		gain -= keepValue(t, c, int(counts[c]))
		counts[c]--
	}
	return gain
}

func exchangeMove(slots []int, give []Card) bot.BotMove {
	sorted := append([]Card(nil), give...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var b strings.Builder
	b.WriteString(`{"action":"exchange","give":[`)
	for i, c := range sorted {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"` + c.String() + `"`)
	}
	b.WriteString(`],"take_slots":[`)
	for i, s := range slots {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(s))
	}
	b.WriteString(`]}`)
	return bot.BotMove(b.String())
}

// ---------------------------------------------------------------------------
// Rollout policy
// ---------------------------------------------------------------------------

// RolloutPolicy picks the best move under scoreMove, or a random one with
// probability rolloutEpsilon so rollouts keep some breadth.
func (a *Adapter) RolloutPolicy(s bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	ss, ok := sim(s)
	if !ok || a.float() < rolloutEpsilon {
		return moves[a.intn(len(moves))]
	}
	best := 0
	bestScore := math.Inf(-1)
	for i, m := range moves {
		act, ok := a.parse(m)
		if !ok {
			continue
		}
		if sc := a.scoreMove(&ss.t, ss.current, act); sc > bestScore {
			best, bestScore = i, sc
		}
	}
	return moves[best]
}

// scoreMove is the rollout heuristic. Scores are in rough point units.
func (a *Adapter) scoreMove(t *table, p int, act action) float64 {
	aggr := a.personality.Aggressiveness
	risk := a.personality.RiskAversion
	opp := 1 - p
	hs := t.handSize(p)

	switch act.Kind {
	case actSell:
		g := act.Good
		pts := 0.0
		left := int(t.GoodsLeft[g])
		vals := goodsTokenValues[g]
		for i := 0; i < min(act.Count, left); i++ {
			pts += float64(vals[len(vals)-left+i])
		}
		if tier := tierForSale(act.Count); tier >= 0 && len(t.Bonus[tier]) > 0 {
			pts += expectedBonus[tier]
		}
		// Holding out for a bonus tier is worth it while the stack lasts.
		if act.Count < 3 && left >= 3 {
			pts -= aggr * 1.5 * float64(3-act.Count)
		}
		// Cash in before the opponent takes the top tokens of this good.
		if t.Known[opp][g] > 0 {
			pts += 1.5 + risk
		}
		if hs >= handLimit {
			pts += 2
		}
		pts += risk
		return pts

	case actTakeGood:
		g := t.Market[act.Slot]
		v := keepValue(t, g, int(t.Hands[p][g])+1) * 0.45
		if hs >= handLimit-1 {
			v -= 1
		}
		return v

	case actTakeGuards:
		n := t.marketGuards()
		v := 0.7 * float64(n)
		if t.Favors[p] <= t.Favors[opp] && int(t.Favors[p])+n > int(t.Favors[opp]) {
			v += 2 + 3*risk
		}
		// Each refilled slot shows the opponent a new card before its turn.
		v -= 0.4 * float64(n)
		return v

	case actExchange:
		var taken [numGoods]int8
		for _, s := range act.TakeSlots {
			taken[t.Market[s]]++
		}
		v := exchangeGain(t, p, taken, act.Give)*0.45 + 0.5*aggr
		guards := 0
		for _, c := range act.Give {
			if c == Guard {
				guards++
				continue
			}
			if t.Known[opp][c] > 0 {
				v -= 1.5
			}
			v -= 0.15 * float64(t.topGoodsValue(c))
		}
		if t.Favors[p] > t.Favors[opp] && int(t.Favors[p])-guards <= int(t.Favors[opp]) {
			v -= 2 + 2*risk
		}
		return v
	}
	return 0
}
