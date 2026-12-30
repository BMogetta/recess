package containmentprotocol

// Bot adapter for Containment Protocol.
//
// The bot is rule based (policy.go) and plugs into the platform through
// bot.Decider, so BotPlayer.DecideMove asks the policy directly instead of
// running MCTS: in a cooperative game a teammate that follows shared
// conventions plays far better than one that searches against imagined
// partners. The other BotAdapter methods are implemented in full so the
// generic machinery (terminal checks, the MCTS fallback, tests) still works.
//
// # Information
//
// Decide never reads the bot's own cards. It projects the state through
// FilterState for the bot's seat (the same view the bot-runner gets over
// HTTP) and decides on that view. The in-process runtime hands bots the full
// server state, so the projection is what keeps them honest.
//
// # Personality
//
// Every profile plays the same conventions. A weaker teammate is not a
// feature in a cooperative game, and a different convention set would break
// mixed bot tables.

import (
	"errors"
	"math/rand"

	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	botadapter.Register(gameID, botadapter.Factory{
		New: func() bot.BotAdapter { return NewAdapter() },
	})
}

// Adapter implements bot.BotAdapter and bot.Decider.
type Adapter struct {
	game *Protocol
	rng  *rand.Rand
}

var (
	_ bot.BotAdapter = (*Adapter)(nil)
	_ bot.Decider    = (*Adapter)(nil)
)

// NewAdapter returns an adapter with a random seed for Determinize.
func NewAdapter() *Adapter {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 1
	}
	return &Adapter{game: &Protocol{}, rng: rand.New(rand.NewSource(int64(seed)))}
}

// simState is the adapter's BotGameState: an engine state whose Data the
// adapter owns.
type simState struct {
	es engine.GameState
}

func (s *simState) Clone() bot.BotGameState {
	return &simState{es: engine.GameState{CurrentPlayerID: s.es.CurrentPlayerID, Data: engine.DeepCopyData(s.es.Data)}}
}

func (s *simState) EngineState() engine.GameState { return s.es }

func decodeState(s bot.BotGameState) (wireState, *table, error) {
	es := s.EngineState()
	w, err := decodeWire(es.Data)
	if err != nil {
		return w, nil, err
	}
	t, err := tableFromWire(&w, string(es.CurrentPlayerID))
	return w, t, err
}

// Decide implements bot.Decider: the policy's move for playerID, computed
// from playerID's filtered view only.
func (a *Adapter) Decide(s bot.BotGameState, playerID engine.PlayerID) (bot.BotMove, error) {
	view := a.game.FilterState(s.EngineState(), playerID)
	w, t, err := decodeState(&simState{es: view})
	if err != nil {
		return "", err
	}
	if t.Over {
		return "", bot.ErrNoMoves
	}
	me := seatOf(w.Players, string(playerID))
	if me < 0 {
		return "", errors.New("containmentprotocol: the bot is not seated in this game")
	}
	d := decide(t, me)
	return bot.MoveFromPayload(actionPayload(d.Action, w.Players))
}

// actionPayload turns an action into the move payload the engine parses.
func actionPayload(a action, players []string) map[string]any {
	switch a.Kind {
	case actClue:
		p := map[string]any{"action": ActionClue, "target": players[a.Target]}
		if a.Value != 0 {
			p["value"] = int(a.Value)
		} else {
			p["color"] = a.Color.String()
		}
		return p
	case actDiscard:
		return map[string]any{"action": ActionDiscard, "card_id": a.CardID}
	default:
		return map[string]any{"action": ActionPlay, "card_id": a.CardID}
	}
}

// ValidMoves lists every legal move for the current player.
func (a *Adapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	w, t, err := decodeState(s)
	if err != nil || t.Over {
		return nil
	}
	p := t.Current
	var acts []action
	for _, hc := range t.Hands[p] {
		acts = append(acts, action{Kind: actPlay, CardID: hc.ID})
		if t.Clues < maxClues {
			acts = append(acts, action{Kind: actDiscard, CardID: hc.ID})
		}
	}
	if t.Clues > 0 {
		for q := range t.Hands {
			if q != p {
				acts = append(acts, t.cluesFor(q)...)
			}
		}
	}
	out := make([]bot.BotMove, 0, len(acts))
	for _, act := range acts {
		if m, err := bot.MoveFromPayload(actionPayload(act, w.Players)); err == nil {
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
	return &simState{es: next}
}

func (a *Adapter) IsTerminal(s bot.BotGameState) bool {
	over, _ := a.game.IsOver(s.EngineState())
	return over
}

// Result scores a finished game for every seat alike: the share of the
// maximum score the team reached (0 after a defeat).
func (a *Adapter) Result(s bot.BotGameState, _ engine.PlayerID) float64 {
	_, res := a.game.IsOver(s.EngineState())
	if res.Team == nil || res.Team.MaxScore == 0 {
		return 0
	}
	return float64(res.Team.Score) / float64(res.Team.MaxScore)
}

func (a *Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return s.EngineState().CurrentPlayerID
}

// Determinize deals observer a hand consistent with its clue knowledge and
// the cards it cannot see, and shuffles the rest into the deck. It starts
// from the observer's filtered view, so the result never depends on the
// observer's real cards.
func (a *Adapter) Determinize(s bot.BotGameState, observer engine.PlayerID) bot.BotGameState {
	view := a.game.FilterState(s.EngineState(), observer)
	w, t, err := decodeState(&simState{es: view})
	if err != nil {
		return s.Clone()
	}
	me := seatOf(w.Players, string(observer))
	if me < 0 {
		return s.Clone()
	}
	unseen := t.unseen(me)
	pool := []Card{}
	for c := Color(0); int(c) < t.NumColors; c++ {
		for v := int8(1); v <= maxValue; v++ {
			for k := int8(0); k < unseen[c][v]; k++ {
				pool = append(pool, Card{Color: c, Value: v})
			}
		}
	}
	for attempt := 0; attempt < 20; attempt++ {
		a.rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		if hand, rest, ok := dealConsistent(t.Hands[me], pool); ok {
			for i := range t.Hands[me] {
				t.Hands[me][i].Color, t.Hands[me][i].Value = hand[i].Color, hand[i].Value
			}
			nextID := 1000
			t.Deck = make([]Card, 0, len(rest))
			for _, c := range rest {
				if len(t.Deck) == t.DeckCount {
					break
				}
				c.ID = nextID
				nextID++
				t.Deck = append(t.Deck, c)
			}
			t.DeckCount = len(t.Deck)
			writeTable(&w, t)
			return &simState{es: engine.GameState{CurrentPlayerID: view.CurrentPlayerID, Data: encodeWire(&w)}}
		}
	}
	return s.Clone()
}

// dealConsistent greedily gives each hidden card the first pool card its
// knowledge allows. It returns the dealt cards and the remaining pool.
func dealConsistent(hand []HandCard, pool []Card) ([]Card, []Card, bool) {
	used := make([]bool, len(pool))
	out := make([]Card, len(hand))
	for i, hc := range hand {
		found := false
		for j, c := range pool {
			if !used[j] && hc.Know.Colors.has(c.Color) && hc.Know.Values.has(c.Value) {
				used[j], out[i], found = true, c, true
				break
			}
		}
		if !found {
			return nil, nil, false
		}
	}
	rest := make([]Card, 0, len(pool))
	for j, c := range pool {
		if !used[j] {
			rest = append(rest, c)
		}
	}
	return out, rest, true
}

// RolloutPolicy follows the convention policy for the current player.
func (a *Adapter) RolloutPolicy(s bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	m, err := a.Decide(s, s.EngineState().CurrentPlayerID)
	if err != nil {
		return moves[0]
	}
	return m
}
