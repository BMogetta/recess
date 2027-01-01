package bureaucracy

// Bot adapter for Bureaucracy.
//
// The bot is a heuristic policy (policy.go) plugged in through bot.Decider,
// so BotPlayer.DecideMove asks the policy directly instead of running MCTS:
// the game is about bluffing and reading the public trays, which a direct
// policy plays well at a fraction of the cost of a search. The other
// BotAdapter methods are implemented in full so the generic machinery
// (terminal checks, the MCTS fallback, tests) still works.
//
// # Information
//
// Decide projects the state through FilterState for the bot's seat (the
// view the bot-runner gets over HTTP) and decides on that view only. The
// in-process runtime hands bots the full server state, so the projection is
// what keeps them from seeing other hands or a card they never looked at.
//
// # Personality
//
// Aggressiveness raises the bluff rate and RiskAversion the rate of passing
// an uncertain card on instead of judging it (see styleFor).

import (
	"errors"
	"math/rand"
	"slices"
	"sync"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	botadapter.Register(gameID, botadapter.Factory{
		New: func() bot.BotAdapter { return NewAdapter() },
		NewWithProfile: func(p bot.PersonalityProfile) bot.BotAdapter {
			return newSeededAdapter(p, randomSeed())
		},
	})
}

// Adapter implements bot.BotAdapter and bot.Decider.
type Adapter struct {
	game  *Bureaucracy
	style style
	mu    sync.Mutex
	rng   *rand.Rand
}

var (
	_ bot.BotAdapter = (*Adapter)(nil)
	_ bot.Decider    = (*Adapter)(nil)
)

func randomSeed() int64 {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 1
	}
	return int64(seed)
}

// NewAdapter returns an adapter with the neutral style and a random seed.
func NewAdapter() *Adapter {
	return newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.5, RiskAversion: 0.5}, randomSeed())
}

// newSeededAdapter takes every random choice from seed (the benchmark needs
// reproducible games).
func newSeededAdapter(p bot.PersonalityProfile, seed int64) *Adapter {
	return &Adapter{
		game:  &Bureaucracy{},
		style: styleFor(p.Aggressiveness, p.RiskAversion),
		rng:   rand.New(rand.NewSource(seed)),
	}
}

func (a *Adapter) withRand(f func(*rand.Rand)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(a.rng)
}

// Decide implements bot.Decider: the policy's move for playerID, computed
// from playerID's filtered view only.
func (a *Adapter) Decide(s bot.BotGameState, playerID engine.PlayerID) (bot.BotMove, error) {
	es := s.EngineState()
	if es.CurrentPlayerID != playerID {
		return "", errors.New("bureaucracy: it is not the bot's turn")
	}
	w, err := decodeWire(a.game.FilterState(es, playerID).Data)
	if err != nil {
		return "", err
	}
	if w.Phase == phaseOver {
		return "", bot.ErrNoMoves
	}
	me := string(playerID)
	if !w.active(me) {
		return "", errors.New("bureaucracy: the bot is not seated in this game")
	}
	var act action
	a.withRand(func(rng *rand.Rand) { act = decide(&w, me, a.style, rng) })
	return bot.MoveFromPayload(act.payload())
}

// ValidMoves lists every legal move for the current player.
func (a *Adapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	es := s.EngineState()
	w, err := decodeWire(es.Data)
	if err != nil || w.Phase == phaseOver {
		return nil
	}
	acts := legalActions(&w, string(es.CurrentPlayerID))
	out := make([]bot.BotMove, 0, len(acts))
	for _, act := range acts {
		if m, err := bot.MoveFromPayload(act.payload()); err == nil {
			out = append(out, m)
		}
	}
	return out
}

// ApplyMove applies m through the engine. An illegal move leaves s unchanged.
func (a *Adapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	payload, err := m.Payload()
	if err != nil {
		return s.Clone()
	}
	es := s.EngineState()
	next, err := a.game.ApplyMove(es, engine.Move{PlayerID: es.CurrentPlayerID, Payload: payload})
	if err != nil {
		return s.Clone()
	}
	return bot.NewBotState(next)
}

func (a *Adapter) IsTerminal(s bot.BotGameState) bool {
	over, _ := a.game.IsOver(s.EngineState())
	return over
}

// Result is 0 for the loser and 1 for everyone else (a player left alone
// after withdrawals also scores 1).
func (a *Adapter) Result(s bot.BotGameState, playerID engine.PlayerID) float64 {
	_, res := a.game.IsOver(s.EngineState())
	if res.LoserID != nil && *res.LoserID == playerID {
		return 0
	}
	if res.WinnerID != nil && *res.WinnerID != playerID && res.LoserID == nil {
		return 0
	}
	return 1
}

func (a *Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return s.EngineState().CurrentPlayerID
}

// Determinize deals the cards observer cannot place (other hands, the cards
// out of play, the card in flight when it never saw it) at random, keeping
// every zone at its real size. It starts from observer's filtered view, so
// no hidden card of the real state survives.
func (a *Adapter) Determinize(s bot.BotGameState, observer engine.PlayerID) bot.BotGameState {
	es := s.EngineState()
	view := a.game.FilterState(es, observer)
	w, err := decodeWire(view.Data)
	if err != nil {
		return s.Clone()
	}
	me := string(observer)
	known := make([]bool, deckSize)
	for _, c := range w.Hands[me] {
		known[c.ID] = true
	}
	for _, tray := range w.Trays {
		for _, c := range tray {
			known[c.ID] = true
		}
	}
	if w.Round != nil && w.Round.Card != nil {
		known[w.Round.Card.ID] = true
	}
	pool := make([]int, 0, deckSize)
	for id, k := range known {
		if !k {
			pool = append(pool, id)
		}
	}
	a.withRand(func(rng *rand.Rand) {
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	})
	// n comes from the view's counts: keep it within what is left to deal.
	take := func(n int) []wireCard {
		n = max(0, min(n, len(pool)))
		out := make([]wireCard, n)
		for i := range out {
			out[i] = cardWire(pool[i])
		}
		pool = pool[n:]
		return out
	}
	if w.Round != nil && w.Round.Card == nil {
		c := take(1)
		if len(c) == 1 {
			w.Round.Card = &c[0]
		}
	}
	players := slices.Clone(w.Players)
	slices.Sort(players)
	for _, id := range players {
		if id != me {
			w.Hands[id] = take(w.HandCounts[id])
		}
	}
	w.Removed = take(w.RemovedCount)
	w.DealSecret = ""
	return bot.NewBotState(engine.GameState{CurrentPlayerID: es.CurrentPlayerID, Data: encodeWire(&w)})
}

// RolloutPolicy plays the policy for the current player.
func (a *Adapter) RolloutPolicy(s bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	m, err := a.Decide(s, s.EngineState().CurrentPlayerID)
	if err != nil || !slices.Contains(moves, m) {
		var i int
		a.withRand(func(rng *rand.Rand) { i = rng.Intn(len(moves)) })
		return moves[i]
	}
	return m
}
