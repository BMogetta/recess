// Package rootaccess provides a BotAdapter implementation for Root Access.
//
// # Determinization
//
// Root Access is a game of imperfect information — each player can only see
// their own hand. MCTS requires complete information to evaluate moves, so
// before each search we determinize the hidden state:
//
//  1. Collect all cards visible to the bot: own hand, all discard piles,
//     set-aside face-up cards (2-player variant).
//  2. Compute the unknown pool: full deck composition minus all visible cards.
//  3. Sample without replacement from the unknown pool to refill each active
//     opponent's hand to its public size.
//  4. Then the deck, to its public length, in shuffled order.
//  5. The card left over, if any, is the face-down set-aside card.
//  6. The deal secret is replaced, so rollouts that cross into the next
//     round deal a random one instead of the real one.
//
// A forgetful bot (bot.PersonalityProfile.Forgetting above zero) leaves each
// discarded card out of step 1 with that probability, per world: the card
// stays in its discard pile but is sampled as if it could still be in a hand
// or the deck, so a world may hold more copies of it than the deck has.
//
// Running multiple MCTS searches over independently sampled worlds (IS-MCTS)
// averages out the uncertainty.
package rootaccess

import (
	"math/rand"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	botadapter.Register("rootaccess", botadapter.Factory{
		New:            func() bot.BotAdapter { return New() },
		NewWithProfile: func(p bot.PersonalityProfile) bot.BotAdapter { return NewWithProfile(p) },
	})
}

// Adapter implements bot.BotAdapter for Root Access.
//
// When personality has non-zero Aggressiveness or RiskAversion, RolloutPolicy
// switches from uniform random to an epsilon-greedy scoring rule that biases
// rollouts toward the configured playstyle. Zero-valued personality (the
// default) preserves legacy behaviour.
type Adapter struct {
	personality bot.PersonalityProfile

	// rng drives Determinize and RolloutPolicy when set; nil uses the
	// process-wide sources.
	rngMu sync.Mutex
	rng   *rand.Rand

	payloads sync.Map // bot.BotMove -> map[string]any, read-only
	cached   atomic.Int64
}

// New returns a Root Access BotAdapter with no personality (random rollouts).
// Used by tests and code paths that do not care about bot strength tuning.
func New() *Adapter { return &Adapter{} }

// NewWithProfile returns a Root Access BotAdapter whose rollout policy is
// biased by the given personality profile. Pass bot.Profiles["medium"] (or any
// named profile) for a configured bot; pass a zero PersonalityProfile to get
// the same behaviour as New().
func NewWithProfile(profile bot.PersonalityProfile) *Adapter {
	return &Adapter{personality: profile}
}

// newSeeded makes Determinize and RolloutPolicy reproducible, for the
// benchmark.
func newSeeded(profile bot.PersonalityProfile, seed int64) *Adapter {
	return &Adapter{personality: profile, rng: rand.New(rand.NewSource(seed))}
}

func (a *Adapter) intn(n int) int {
	if a.rng == nil {
		return rand.Intn(n)
	}
	a.rngMu.Lock()
	defer a.rngMu.Unlock()
	return a.rng.Intn(n)
}

// sampleSecret returns the deal secret of a sampled world: drawn from the
// seeded source when the adapter has one, so the benchmark replays, and
// from crypto/rand otherwise.
func (a *Adapter) sampleSecret() string {
	if a.rng != nil {
		return dealrand.SecretFromSeed(int64(a.intn(1 << 31)))
	}
	return dealrand.NewSecret()
}

func (a *Adapter) float() float64 {
	if a.rng == nil {
		return rand.Float64()
	}
	a.rngMu.Lock()
	defer a.rngMu.Unlock()
	return a.rng.Float64()
}

// GameID implements bot.BotAdapter.
func (a *Adapter) GameID() string { return "rootaccess" }

func (a *Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return s.EngineState().CurrentPlayerID
}

// ---------------------------------------------------------------------------
// Determinize
// ---------------------------------------------------------------------------

// Determinize replaces hidden information (opponent hands, deck order, the
// face-down set-aside card and the deal secret) with a plausible sample
// consistent with the bot's observations. It reads only what observer may
// see, so the full server state (room bots) and the filtered state (the
// bot-runner) sample from the same distribution.
func (a *Adapter) Determinize(state bot.BotGameState, playerID engine.PlayerID) bot.BotGameState {
	s := state.EngineState()

	pool := buildUnknownPool(collectVisible(s, playerID, nil))
	// hidden is how many cards the hands, deck and set-aside slot hold.
	// A forgetful bot samples them from a larger pool: the discards it
	// forgot in this world count as still unseen.
	hidden := len(pool)
	if a.personality.Forgetting > 0 {
		pool = buildUnknownPool(collectVisible(s, playerID, func() bool {
			return a.personality.Forgets(a.float())
		}))
	}
	if a.rng != nil {
		a.rngMu.Lock()
		a.rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		a.rngMu.Unlock()
	} else if shuffled, err := randutil.Shuffle(pool); err == nil {
		pool = shuffled
	}
	pool = pool[:hidden]

	// Work on a copy of the engine state: EngineState() returns by value
	// so we can mutate freely and wrap in a new BotGameState at the end.
	cs := state.Clone().EngineState()

	players := getStringSlice(cs.Data, "players")
	eliminated := getStringSlice(cs.Data, "eliminated")
	hands := getHands(cs.Data)
	counts := publicHandCounts(s)
	deckLen := len(getStringSlice(s.Data, "deck"))

	take := func(n int) []string {
		n = min(n, len(pool))
		out := append([]string{}, pool[:n]...)
		pool = pool[n:]
		return out
	}

	for _, pid := range players {
		if pid == string(playerID) {
			continue
		}
		if isEliminated(pid, eliminated) {
			hands[pid] = []string{}
			continue
		}
		hands[pid] = take(counts[pid])
	}
	cs.Data["hands"] = handsToAny(hands)
	cs.Data["deck"] = take(deckLen)

	// Whatever is left is the face-down set-aside card, or nothing once a
	// Reboot on an empty deck has used it.
	cs.Data["set_aside_face_down"] = ""
	if len(pool) > 0 {
		cs.Data["set_aside_face_down"] = pool[0]
	}

	// The real secret would let rollouts deal the actual next rounds.
	cs.Data[dealrand.StateKey] = a.sampleSecret()

	// Reveals addressed to other players are not the observer's to read.
	delete(cs.Data, "private_reveals")

	return bot.NewBotState(cs)
}

// publicHandCounts returns how many cards each player holds. Hand sizes are
// public at the table: the filtered state carries hand_counts, the full
// state the hands themselves.
func publicHandCounts(s engine.GameState) map[string]int {
	out := map[string]int{}
	if raw, ok := s.Data["hand_counts"].(map[string]any); ok {
		for id, v := range raw {
			switch n := v.(type) {
			case int:
				out[id] = n
			case float64:
				out[id] = int(n)
			}
		}
		return out
	}
	for id, hand := range getHands(s.Data) {
		out[id] = len(hand)
	}
	return out
}

// collectVisible returns all cards observable by playerID:
// own hand + all discard piles + face-up set-aside + debugger choices if active.
// A non-nil forget is asked once per discarded card, piles in player ID
// order and each pile oldest first so a seeded source replays the same
// choices, and drops the cards it returns true for (the memory axis, see
// bot.PersonalityProfile.Forgetting).
func collectVisible(s engine.GameState, playerID engine.PlayerID, forget func() bool) []string {
	var visible []string

	hands := getHands(s.Data)
	if hand, ok := hands[string(playerID)]; ok {
		visible = append(visible, hand...)
	}

	discards := getDiscardPiles(s.Data)
	ids := make([]string, 0, len(discards))
	for id := range discards {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		for _, c := range discards[id] {
			if forget == nil || !forget() {
				visible = append(visible, c)
			}
		}
	}

	faceUp := getStringSlice(s.Data, "set_aside_visible")
	visible = append(visible, faceUp...)

	// Debugger choices visible only to the active player.
	if s.CurrentPlayerID == playerID {
		choices := getStringSlice(s.Data, "debugger_choices")
		visible = append(visible, choices...)
	}

	return visible
}

// buildUnknownPool returns the multiset of cards not yet accounted for in
// the visible set. Uses the full 21-card deckComposition as the universe.
func buildUnknownPool(visible []string) []string {
	counts := make(map[string]int, len(deckComposition))
	for _, c := range deckComposition {
		counts[string(c)]++
	}
	for _, c := range visible {
		if counts[c] > 0 {
			counts[c]--
		}
	}
	pool := make([]string, 0, len(deckComposition))
	for _, c := range deckComposition {
		key := string(c)
		if counts[key] > 0 {
			pool = append(pool, key)
			counts[key]--
		}
	}
	return pool
}

func isEliminated(playerID string, eliminated []string) bool {
	for _, e := range eliminated {
		if e == playerID {
			return true
		}
	}
	return false
}

func isProtected(playerID string, protected []string) bool {
	for _, p := range protected {
		if p == playerID {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// ValidMoves
// ---------------------------------------------------------------------------

// ValidMoves returns all legal moves for the current player.
func (a *Adapter) ValidMoves(state bot.BotGameState) []bot.BotMove {
	s := state.EngineState()
	switch getString(s.Data, "phase") {
	case phaseDebuggerPending:
		return debuggerResolveMoves(s)
	case phasePlaying:
		return standardMoves(s)
	default:
		return nil
	}
}

func standardMoves(s engine.GameState) []bot.BotMove {
	playerID := string(s.CurrentPlayerID)
	hands := getHands(s.Data)
	hand := hands[playerID]

	players := getStringSlice(s.Data, "players")
	eliminated := getStringSlice(s.Data, "eliminated")
	protected := getStringSlice(s.Data, "protected")

	var targets []string
	for _, pid := range players {
		if pid == playerID {
			continue
		}
		if isEliminated(pid, eliminated) || isProtected(pid, protected) {
			continue
		}
		targets = append(targets, pid)
	}

	mustPlayEncryptedKey := containsCard(hand, CardEncryptedKey) &&
		(containsCard(hand, CardSwap) || containsCard(hand, CardReboot))

	var moves []bot.BotMove
	for _, card := range hand {
		c := CardName(card)
		if mustPlayEncryptedKey && c != CardEncryptedKey {
			continue
		}

		switch c {
		case CardPing:
			if len(targets) == 0 {
				moves = append(moves, makeMoveNoTarget(c))
			} else {
				for _, t := range targets {
					for _, guess := range allNonPingCards {
						moves = append(moves, makePingMove(t, guess))
					}
				}
			}

		case CardSniffer, CardBufferOverflow, CardSwap:
			if len(targets) == 0 {
				moves = append(moves, makeMoveNoTarget(c))
			} else {
				for _, t := range targets {
					moves = append(moves, makeMoveWithTarget(c, t))
				}
			}

		case CardReboot:
			// Reboot can self-target; include self and all non-eliminated opponents.
			allActive := append([]string{playerID}, targets...)
			for _, t := range allActive {
				moves = append(moves, makeMoveWithTarget(c, t))
			}

		default:
			// Backdoor, Firewall, Encrypted Key, Root, Debugger — no target needed.
			moves = append(moves, makeMoveNoTarget(c))
		}
	}

	if len(moves) == 0 && len(hand) > 0 {
		moves = append(moves, makeMoveNoTarget(CardName(hand[0])))
	}
	return moves
}

// debuggerResolveMoves keeps each choice in turn and returns the rest. There
// are fewer than 3 choices when the Debugger was played on a short deck.
func debuggerResolveMoves(s engine.GameState) []bot.BotMove {
	choices := getStringSlice(s.Data, "debugger_choices")
	if len(choices) == 0 || len(choices) > 3 {
		return nil
	}
	var moves []bot.BotMove
	seen := make(map[bot.BotMove]bool, len(choices))
	for i, keep := range choices {
		ret := make([]string, 0, len(choices)-1)
		for j, c := range choices {
			if j != i {
				ret = append(ret, c)
			}
		}
		m, err := bot.MoveFromPayload(map[string]any{
			"card":   "debugger_resolve",
			"keep":   keep,
			"return": ret,
		})
		if err == nil && !seen[m] {
			seen[m] = true
			moves = append(moves, m)
		}
	}
	return moves
}

// The move builders return bot.MoveFromPayload's canonical encoding,
// memoized per (card, target, guess): ValidMoves runs on every ply of every
// rollout, and a game only ever produces a small set of distinct moves.

func makeMoveNoTarget(card CardName) bot.BotMove {
	return cachedMove(moveKey{card: card})
}

func makeMoveWithTarget(card CardName, target string) bot.BotMove {
	return cachedMove(moveKey{card: card, target: target})
}

func makePingMove(target string, guess CardName) bot.BotMove {
	return cachedMove(moveKey{card: CardPing, target: target, guess: guess})
}

type moveKey struct {
	card   CardName
	target string
	guess  CardName
}

func cachedMove(k moveKey) bot.BotMove {
	moveMu.RLock()
	m, ok := moveCache[k]
	moveMu.RUnlock()
	if ok {
		return m
	}
	payload := map[string]any{"card": string(k.card)}
	if k.target != "" {
		payload["target_player_id"] = k.target
	}
	if k.guess != "" {
		payload["guess"] = string(k.guess)
	}
	m, err := bot.MoveFromPayload(payload)
	if err != nil {
		// A map of strings always encodes; never cache a failure.
		return m
	}
	moveMu.Lock()
	if len(moveCache) >= maxCachedMoves {
		// Player IDs change across games in a long-lived bot-runner.
		moveCache = make(map[moveKey]bot.BotMove)
	}
	moveCache[k] = m
	moveMu.Unlock()
	return m
}

// maxCachedMoves bounds the move memo; a game refills it within a few plies.
const maxCachedMoves = 4096

var (
	moveMu    sync.RWMutex
	moveCache = map[moveKey]bot.BotMove{}
)

// maxCachedPayloads bounds the parsed-move cache. Moves name player IDs, so
// an adapter that outlives many games (the bot-runner's) would keep growing
// it; it is emptied when full so the current game's moves get cached again.
const maxCachedPayloads = 4096

// payload decodes m, from the cache when it was decoded before. Cached
// payloads are shared between searches, which is safe because the engine
// only reads move payloads.
func (a *Adapter) payload(m bot.BotMove) (map[string]any, error) {
	if p, ok := a.payloads.Load(m); ok {
		return p.(map[string]any), nil
	}
	p, err := m.Payload()
	if err != nil {
		return nil, err
	}
	if a.cached.Load() >= maxCachedPayloads {
		a.payloads.Clear()
		a.cached.Store(0)
	}
	if _, loaded := a.payloads.LoadOrStore(m, p); !loaded {
		a.cached.Add(1)
	}
	return p, nil
}

// ---------------------------------------------------------------------------
// ApplyMove
// ---------------------------------------------------------------------------

// ApplyMove applies a bot move using the Root Access game engine.
func (a *Adapter) ApplyMove(state bot.BotGameState, move bot.BotMove) bot.BotGameState {
	s := state.EngineState()
	payload, err := a.payload(move)
	if err != nil {
		return state
	}
	newState, err := (&RootAccess{}).ApplyMove(s, engine.Move{
		PlayerID: s.CurrentPlayerID,
		Payload:  payload,
	})
	if err != nil {
		return state
	}
	return bot.NewBotState(newState)
}

// ---------------------------------------------------------------------------
// IsTerminal
// ---------------------------------------------------------------------------

// IsTerminal returns true when the game phase is game_over.
func (a *Adapter) IsTerminal(state bot.BotGameState) bool {
	return getString(state.EngineState().Data, "phase") == phaseGameOver
}

// ---------------------------------------------------------------------------
// Result
// ---------------------------------------------------------------------------

// Result returns a value in [0, 1] reflecting how good the state is for playerID.
//
// Terminal: 1.0 win, 0.0 loss, 0.5 draw.
// Non-terminal: weighted combination of token progress (0–0.7),
// survival bonus (0.1), and hand value heuristic (0–0.2).
func (a *Adapter) Result(state bot.BotGameState, playerID engine.PlayerID) float64 {
	s := state.EngineState()
	pid := string(playerID)
	players := getStringSlice(s.Data, "players")
	target := float64(tokensToWin(len(players)))
	tokens := getTokens(s.Data)

	if getString(s.Data, "phase") == phaseGameOver {
		winner := getString(s.Data, "game_winner_id")
		if winner == "" {
			return 0.5
		}
		if winner == pid {
			return 1.0
		}
		return 0.0
	}

	tokenResult := (float64(tokens[pid]) / target) * 0.7

	if isEliminated(pid, getStringSlice(s.Data, "eliminated")) {
		return tokenResult
	}

	score := tokenResult + 0.1

	hands := getHands(s.Data)
	if hand := hands[pid]; len(hand) > 0 {
		maxVal := 0
		for _, c := range hand {
			if v := cardValue(CardName(c)); v > maxVal {
				maxVal = v
			}
		}
		score += (float64(maxVal) / 9.0) * 0.2
	}

	return score
}

// ---------------------------------------------------------------------------
// RolloutPolicy
// ---------------------------------------------------------------------------

// rolloutEpsilon is the probability of picking a uniformly random move during
// a personality-biased rollout. Keeping it non-zero preserves MCTS exploration
// breadth — a fully greedy rollout collapses the search to a single trajectory.
const rolloutEpsilon = 0.3

// RolloutPolicy selects a move for a simulation playout.
//
// With zero personality (default / tests) it behaves as uniform random —
// identical to mcts.RandomRolloutPolicy. With a configured personality it
// applies epsilon-greedy scoring: with probability rolloutEpsilon it picks
// random (to preserve MCTS breadth), otherwise it picks the highest-scoring
// move under scoreMove.
func (a *Adapter) RolloutPolicy(state bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	if a.personality.Aggressiveness == 0 && a.personality.RiskAversion == 0 {
		if a.rng == nil {
			return mcts.RandomRolloutPolicy(state, moves)
		}
		return moves[a.intn(len(moves))]
	}

	if a.float() < rolloutEpsilon {
		return moves[a.intn(len(moves))]
	}

	bestIdx := 0
	bestScore := a.scoreMove(moves[0])
	for i := 1; i < len(moves); i++ {
		if s := a.scoreMove(moves[i]); s > bestScore {
			bestScore = s
			bestIdx = i
		}
	}
	return moves[bestIdx]
}

// scoreMove ranks a single move under the current personality.
//
// Two weights interact:
//   - Aggressiveness boosts target-requiring moves (attacks) and penalises
//     targetless plays. 1.0 = always pick attacks when available.
//   - RiskAversion rewards playing Firewall (defence) and penalises playing
//     Encrypted Key (which forces a discard when paired with Swap / Reboot).
//
// Scores are unbounded in principle but kept in roughly [0, 1] for the built-in
// profiles. Callers only consume relative ordering.
func (a *Adapter) scoreMove(m bot.BotMove) float64 {
	payload, err := a.payload(m)
	if err != nil {
		return 0
	}
	cardStr, _ := payload["card"].(string)
	_, hasTarget := payload["target_player_id"]

	score := 0.5
	if hasTarget {
		score += 0.5 * a.personality.Aggressiveness
	} else {
		score -= 0.3 * a.personality.Aggressiveness
	}
	switch CardName(cardStr) {
	case CardFirewall:
		score += 0.4 * a.personality.RiskAversion
	case CardEncryptedKey:
		score -= 0.4 * a.personality.RiskAversion
	}
	return score
}
