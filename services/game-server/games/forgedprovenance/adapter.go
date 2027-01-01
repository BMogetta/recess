package forgedprovenance

// Bot adapter for Forged Provenance.
//
// The bot is a heuristic policy (policy.go) plugged in through bot.Decider,
// so BotPlayer.DecideMove asks the policy directly instead of running MCTS:
// the game turns on reading public counts and bids and on bluffing, which a
// direct policy plays well at a fraction of the cost of a search. The other
// BotAdapter methods are implemented in full so the generic machinery
// (terminal checks, the benchmark anchors, tests) still works.
//
// # Information
//
// Decide projects the state through FilterState for the bot's seat (the
// view the bot-runner gets over HTTP) and decides on that view only. The
// in-process runtime hands bots the full server state, so the projection is
// what keeps them from seeing rival tiles.
//
// # The opening
//
// The opening is simultaneous: the runtime asks each bot for its tile with
// CurrentPlayerID empty, so Decide acts for the player it is given. For the
// generic machinery, which reads the mover from the state, CurrentPlayer is
// CurrentPlayerID when set (the arena sets it to the deciding seat) and
// otherwise the first player who still owes an opening tile; applying the
// opening tiles one at a time in that order is exactly what the runtime does
// at the reveal.

import (
	"errors"
	"math/rand"
	"slices"
	"sync"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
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
	game  *ForgedProvenance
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
		game:  &ForgedProvenance{},
		style: styleFor(p.Aggressiveness, p.RiskAversion),
		rng:   rand.New(rand.NewSource(seed)),
	}
}

func (a *Adapter) withRand(f func(*rand.Rand)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(a.rng)
}

// mover returns who acts in es: CurrentPlayerID, or in the opening the
// first player who still owes a tile.
func (a *Adapter) mover(es engine.GameState) engine.PlayerID {
	if es.CurrentPlayerID != "" {
		return es.CurrentPlayerID
	}
	if order := a.game.SimultaneousPlayers(es); len(order) > 0 {
		return order[0]
	}
	return ""
}

// canAct reports whether playerID may move in es.
func (a *Adapter) canAct(es engine.GameState, playerID engine.PlayerID) bool {
	if order := a.game.SimultaneousPlayers(es); len(order) > 0 {
		return slices.Contains(order, playerID)
	}
	return es.CurrentPlayerID == playerID
}

// Decide implements bot.Decider: the policy's move for playerID, computed
// from playerID's filtered view only.
func (a *Adapter) Decide(s bot.BotGameState, playerID engine.PlayerID) (bot.BotMove, error) {
	es := s.EngineState()
	w, err := decodeWire(a.game.FilterState(es, playerID).Data)
	if err != nil {
		return "", err
	}
	if w.Phase == phaseOver {
		return "", bot.ErrNoMoves
	}
	me := string(playerID)
	if !slices.Contains(w.Players, me) {
		return "", errors.New("forgedprovenance: the bot is not seated in this game")
	}
	if !a.canAct(es, playerID) {
		return "", errors.New("forgedprovenance: it is not the bot's turn")
	}
	var act action
	a.withRand(func(rng *rand.Rand) { act = decide(&w, me, a.style, rng) })
	return bot.MoveFromPayload(act.payload())
}

// ValidMoves lists every legal move for the mover.
func (a *Adapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	es := s.EngineState()
	w, err := decodeWire(es.Data)
	if err != nil || w.Phase == phaseOver {
		return nil
	}
	acts := legalActions(&w, string(a.mover(es)))
	out := make([]bot.BotMove, 0, len(acts))
	for _, act := range acts {
		if m, err := bot.MoveFromPayload(act.payload()); err == nil {
			out = append(out, m)
		}
	}
	return out
}

// ApplyMove applies m for the mover through the engine. An illegal move
// leaves s unchanged.
func (a *Adapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	payload, err := m.Payload()
	if err != nil {
		return s.Clone()
	}
	es := s.EngineState()
	next, err := a.game.ApplyMove(es, engine.Move{PlayerID: a.mover(es), Payload: payload})
	if err != nil {
		return s.Clone()
	}
	return bot.NewBotState(next)
}

func (a *Adapter) IsTerminal(s bot.BotGameState) bool {
	over, _ := a.game.IsOver(s.EngineState())
	return over
}

// Result is 1 for the winner and 0 for everyone else.
func (a *Adapter) Result(s bot.BotGameState, playerID engine.PlayerID) float64 {
	_, res := a.game.IsOver(s.EngineState())
	if res.WinnerID != nil && *res.WinnerID == playerID {
		return 1
	}
	return 0
}

func (a *Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return a.mover(s.EngineState())
}

// Determinize deals the tiles observer cannot see at random, keeping every
// public count: each rival keeps its tiles owned, hand and stack sizes, and
// owns its Cursed Forgery with probability tiles owned / 4, placed at
// random among its unseen tiles. It starts from observer's filtered view,
// so no hidden tile of the real state survives, and draws a fresh deal
// secret for the server's random choices. A view whose counts the game
// cannot produce is left as it is, like a view that does not decode.
func (a *Adapter) Determinize(s bot.BotGameState, observer engine.PlayerID) bot.BotGameState {
	es := s.EngineState()
	w, err := decodeWire(a.game.FilterState(es, observer).Data)
	if err != nil {
		return s.Clone()
	}
	me := string(observer)
	if !countsInRange(&w, me) {
		return s.Clone()
	}
	players := slices.Clone(w.Players)
	slices.Sort(players)
	a.withRand(func(rng *rand.Rand) {
		for _, q := range players {
			if q == me {
				continue
			}
			hand, stack := w.HandCounts[q], w.StackCounts[q]
			// A fixed capacity: countsInRange caps hand+stack at it.
			tiles := make([]string, 0, tilesPerPlayer)
			for range hand + stack {
				tiles = append(tiles, tileRelic)
			}
			if len(tiles) > 0 && rng.Float64() < float64(w.TileCounts[q])/tilesPerPlayer {
				tiles[rng.Intn(len(tiles))] = tileForgery
			}
			w.Stacks[q] = tiles[:stack]
			w.Hands[q] = sortedHand(tiles[stack:])
		}
		w.DealSecret = dealrand.SecretFromSeed(rng.Int63())
	})
	return bot.NewBotState(engine.GameState{CurrentPlayerID: es.CurrentPlayerID, Data: encodeWire(&w)})
}

// countsInRange reports whether every rival's hand and stack counts are ones
// the game can produce: not negative, and no more between them than the
// tiles a player starts with. Determinize sizes its samples from them.
func countsInRange(w *wireState, me string) bool {
	for _, q := range w.Players {
		if q == me {
			continue
		}
		hand, stack := w.HandCounts[q], w.StackCounts[q]
		if hand < 0 || stack < 0 || hand+stack > tilesPerPlayer {
			return false
		}
	}
	return true
}

// RolloutPolicy plays the policy for the mover.
func (a *Adapter) RolloutPolicy(s bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	m, err := a.Decide(s, a.mover(s.EngineState()))
	if err != nil || !slices.Contains(moves, m) {
		var i int
		a.withRand(func(rng *rand.Rand) { i = rng.Intn(len(moves)) })
		return moves[i]
	}
	return m
}
