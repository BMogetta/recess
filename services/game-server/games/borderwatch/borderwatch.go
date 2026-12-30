// Package borderwatch implements Borderwatch, a two-player game of nine
// Border Posts won by building stronger three-card formations. The rules
// live in docs/games/borderwatch.md; section numbers in comments refer to
// that document.
package borderwatch

import (
	"errors"
	"fmt"
	"math/rand"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	games.Register(&Borderwatch{})
}

const gameID = "borderwatch"

// Game modes (section 9), selected by the game_mode room setting.
const (
	SettingGameMode = "game_mode"
	ModeBase        = "base"
	ModeOrders      = "orders"
)

// Timeout penalties understood by TimeoutMove.
const (
	penaltyLoseTurn = "lose_turn"
	penaltyLoseGame = "lose_game"
)

// Borderwatch implements engine.Game, engine.StateFilter,
// engine.MovePayloadFilter, engine.SettingsInitializer,
// engine.TurnTimeoutHandler and engine.LobbySettingsProvider.
type Borderwatch struct{}

func (g *Borderwatch) ID() string      { return gameID }
func (g *Borderwatch) Name() string    { return "Borderwatch" }
func (g *Borderwatch) MinPlayers() int { return 2 }
func (g *Borderwatch) MaxPlayers() int { return 2 }

// Init starts a Base Mode game. The lobby calls InitWithSettings instead so
// the room's game_mode applies.
func (g *Borderwatch) Init(players []engine.Player) (engine.GameState, error) {
	return g.InitWithSettings(players, nil)
}

// InitWithSettings starts a game in the mode chosen by the game_mode room
// setting. players[0] moves first: the lobby has already resolved
// first_mover_policy, whose default is random (section 3 step 5).
func (g *Borderwatch) InitWithSettings(players []engine.Player, settings map[string]string) (engine.GameState, error) {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 0
	}
	return newGame(players, settings[SettingGameMode], int64(seed))
}

// newGame builds the initial state deterministically from seed.
func newGame(players []engine.Player, mode string, seed int64) (engine.GameState, error) {
	if len(players) != 2 {
		return engine.GameState{}, fmt.Errorf("borderwatch requires exactly 2 players, got %d", len(players))
	}
	if players[0].ID == players[1].ID {
		return engine.GameState{}, errors.New("borderwatch requires two distinct players")
	}
	if mode == "" {
		mode = ModeBase
	}
	if mode != ModeBase && mode != ModeOrders {
		return engine.GameState{}, fmt.Errorf("borderwatch: unknown game mode %q", mode)
	}
	t := newTable(mode == ModeOrders, rand.New(rand.NewSource(seed)))
	w := wireState{
		Players:  []string{string(players[0].ID), string(players[1].ID)},
		GameSeed: seed,
	}
	writeTable(&w, &t)
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: encodeWire(&w)}, nil
}

// ---------------------------------------------------------------------------
// Moves
// ---------------------------------------------------------------------------

// ValidateMove checks that move is a legal action (sections 4 to 6) for the
// current player.
func (g *Borderwatch) ValidateMove(state engine.GameState, move engine.Move) error {
	_, t, seat, a, err := decodeMove(state, move)
	if err != nil {
		return err
	}
	return t.validate(seat, a)
}

// ApplyMove applies a validated move. A turn can span several moves: claims,
// then a play, then a draw (and the Scout Report steps); the current player
// changes when the turn ends.
func (g *Borderwatch) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	w, t, seat, a, err := decodeMove(state, move)
	if err != nil {
		return state, err
	}
	if err := t.validate(seat, a); err != nil {
		return state, err
	}
	t.apply(seat, a)
	w.LastAction = lastActionWire(w.Players[seat], a)
	writeTable(&w, &t)
	return engine.GameState{CurrentPlayerID: engine.PlayerID(w.Players[t.current]), Data: encodeWire(&w)}, nil
}

func decodeMove(state engine.GameState, move engine.Move) (wireState, table, int, action, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return w, table{}, 0, action{}, err
	}
	if w.Phase == phaseNames[phaseOver] {
		return w, table{}, 0, action{}, errors.New("the game is over")
	}
	if move.PlayerID != state.CurrentPlayerID {
		return w, table{}, 0, action{}, errors.New("it is not your turn")
	}
	seat := seatOf(w.Players, string(move.PlayerID))
	if seat < 0 {
		return w, table{}, 0, action{}, errors.New("you are not playing this game")
	}
	a, err := parseAction(move.Payload)
	if err != nil {
		return w, table{}, 0, action{}, err
	}
	if a.kind == actTimeout && !move.FromTurnTimer {
		return w, table{}, 0, action{}, errors.New("timeout moves come only from the turn timer")
	}
	t, err := tableFromWire(&w, string(state.CurrentPlayerID))
	if err != nil {
		return w, table{}, 0, action{}, err
	}
	return w, t, seat, a, nil
}

func lastActionWire(playerID string, a action) *wireLastAction {
	la := &wireLastAction{PlayerID: playerID}
	intp := func(v int8) *int { n := int(v); return &n }
	switch a.kind {
	case actClaim:
		la.Action = ActionClaim
		la.Post = intp(a.post)
	case actPlay:
		la.Action = ActionPlay
		la.Card = a.card.String()
		switch {
		case a.card.placesOnSide(), a.card.isTerrain():
			la.Post = intp(a.post)
		case a.card == OrdRedeploy, a.card == OrdAmbush, a.card == OrdDefector:
			la.Post = intp(a.post)
			la.Target = a.target.String()
			if a.card != OrdAmbush {
				la.ToPost = intp(a.toPost)
			}
		}
	case actPass:
		la.Action = ActionPass
	case actDraw, actScoutDraw:
		la.Action = ActionDraw
		if a.kind == actScoutDraw {
			la.Action = ActionScoutDraw
		}
		la.Deck = deckNames[a.deck]
	case actScoutReturn:
		// Which decks received the cards is public; the cards are not.
		la.Action = ActionScoutReturn
		for _, c := range a.cards[:a.nCards] {
			la.Decks = append(la.Decks, deckNames[deckOf(c)])
		}
	case actTimeout:
		la.Action = ActionTimeout
		la.Penalty = a.penalty
	}
	return la
}

// IsOver reports the result once a player secured 3 adjacent or 5 posts,
// the game ended in a stalemate, or a player forfeited on timeout.
func (g *Borderwatch) IsOver(state engine.GameState) (bool, engine.Result) {
	phase, _ := state.Data["phase"].(string)
	if phase != phaseNames[phaseOver] {
		return false, engine.Result{}
	}
	winner, _ := state.Data["winner_id"].(string)
	if winner == "" {
		return true, engine.Result{Status: engine.ResultDraw}
	}
	pid := engine.PlayerID(winner)
	return true, engine.Result{Status: engine.ResultWin, WinnerID: &pid}
}

// TimeoutMove implements engine.TurnTimeoutHandler. lose_turn finishes the
// turn with default choices (see table.applyTimeout); lose_game forfeits.
// Any other penalty is treated as lose_turn.
func (g *Borderwatch) TimeoutMove(penalty string) map[string]any {
	if penalty != penaltyLoseGame {
		penalty = penaltyLoseTurn
	}
	return map[string]any{"action": ActionTimeout, "penalty": penalty}
}

// ---------------------------------------------------------------------------
// Filters
// ---------------------------------------------------------------------------

// FilterState hides what section 1 says a player cannot see: the opponent's
// hand (counts stay), both deck orders (counts stay), the opponent's Scout
// Report draws and its knowledge of the deck tops. Spectators
// (playerID == "") see no hand at all. The shuffle seed is always removed
// because it would reveal every deal. Claimability and formation hints are
// computed from public information only, so every viewer keeps them.
func (g *Borderwatch) FilterState(state engine.GameState, playerID engine.PlayerID) engine.GameState {
	w, err := decodeWire(state.Data)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{}}
	}
	if w.Hands == nil {
		w.Hands = map[string][]string{}
	}
	if w.KnownTop == nil {
		w.KnownTop = map[string]wireDecks{}
	}
	for _, id := range w.Players {
		if id != string(playerID) {
			w.Hands[id] = []string{}
			w.KnownTop[id] = wireDecks{Troop: []string{}, Order: []string{}}
		}
	}
	if string(state.CurrentPlayerID) != string(playerID) {
		w.ScoutDrawn = []string{}
	}
	w.Decks = wireDecks{Troop: []string{}, Order: []string{}}
	w.GameSeed = 0
	data := encodeWire(&w)
	delete(data, "game_seed")
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
}

// FilterMovePayload hides which cards a Scout Report put back on the decks
// from everyone but the player who chose them.
func (g *Borderwatch) FilterMovePayload(payload map[string]any, mover, viewer engine.PlayerID) map[string]any {
	if viewer == mover || payload["action"] != ActionScoutReturn {
		return payload
	}
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		if k != "cards" {
			out[k] = v
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Payload parsing
// ---------------------------------------------------------------------------

// parseAction turns a move payload into an action. Posts are 0-based
// (post 0 is Border Post 1). Payload shapes:
//
//	{"action":"claim","post":3}
//	{"action":"play","card":"CRIMSON_5","post":3}       troop, wild or terrain
//	{"action":"play","card":"ORD_SCOUT"}
//	{"action":"play","card":"ORD_REDEPLOY","post":2,"target":"CRIMSON_5","to_post":4}  (-1 discards)
//	{"action":"play","card":"ORD_AMBUSH","post":2,"target":"SAPPHIRE_9"}
//	{"action":"play","card":"ORD_DEFECTOR","post":2,"target":"SAPPHIRE_9","to_post":5}
//	{"action":"pass"}
//	{"action":"draw","deck":"troop"}                     or "order"
//	{"action":"scout_draw","deck":"order"}
//	{"action":"scout_return","cards":["AMBER_2","ORD_TRENCH"]}  cards[0] ends on top
//	{"action":"timeout","penalty":"lose_turn"}
func parseAction(payload map[string]any) (action, error) {
	kind, _ := payload["action"].(string)
	a := action{post: -1, toPost: -1, target: cardNone, card: cardNone}
	switch kind {
	case ActionClaim:
		a.kind = actClaim
		p, ok := toInt(payload["post"])
		if !ok {
			return a, errors.New("claim requires an integer 'post'")
		}
		a.post = clampPost(p)
		return a, nil

	case ActionPlay:
		a.kind = actPlay
		name, _ := payload["card"].(string)
		c, ok := parseCard(name)
		if !ok {
			return a, fmt.Errorf("unknown card %q", name)
		}
		a.card = c
		if c == OrdScout {
			return a, nil
		}
		p, ok := toInt(payload["post"])
		if !ok {
			return a, errors.New("play requires an integer 'post'")
		}
		a.post = clampPost(p)
		if c != OrdRedeploy && c != OrdAmbush && c != OrdDefector {
			return a, nil
		}
		tname, _ := payload["target"].(string)
		if a.target, ok = parseCard(tname); !ok {
			return a, fmt.Errorf("unknown target card %q", tname)
		}
		if c == OrdAmbush {
			return a, nil
		}
		to, ok := toInt(payload["to_post"])
		if !ok {
			return a, errors.New("this order requires an integer 'to_post'")
		}
		a.toPost = clampPost(to)
		if to == -1 {
			a.toPost = -1
		}
		return a, nil

	case ActionPass:
		a.kind = actPass
		return a, nil

	case ActionDraw, ActionScoutDraw:
		a.kind = actDraw
		if kind == ActionScoutDraw {
			a.kind = actScoutDraw
		}
		switch payload["deck"] {
		case deckNames[deckTroop]:
			a.deck = deckTroop
		case deckNames[deckOrder]:
			a.deck = deckOrder
		default:
			return a, errors.New("deck must be 'troop' or 'order'")
		}
		return a, nil

	case ActionScoutReturn:
		a.kind = actScoutReturn
		cards, err := toCards(payload["cards"])
		if err != nil {
			return a, err
		}
		if len(cards) > scoutReturns {
			return a, fmt.Errorf("return at most %d cards", scoutReturns)
		}
		copy(a.cards[:], cards)
		a.nCards = int8(len(cards))
		return a, nil

	case ActionTimeout:
		a.kind = actTimeout
		a.penalty, _ = payload["penalty"].(string)
		if a.penalty != penaltyLoseGame {
			a.penalty = penaltyLoseTurn
		}
		return a, nil
	}
	return a, fmt.Errorf("unknown action %q", kind)
}

// clampPost maps out-of-range posts to a value validation rejects, without
// overflowing int8.
func clampPost(p int) int8 {
	if p < 0 || p >= numPosts {
		return numPosts
	}
	return int8(p)
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}

func toCards(v any) ([]Card, error) {
	var names []string
	switch list := v.(type) {
	case []string:
		names = list
	case []any:
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, errors.New("cards must be a list of card names")
			}
			names = append(names, s)
		}
	case nil:
	default:
		return nil, errors.New("cards must be a list of card names")
	}
	out := make([]Card, len(names))
	for i, s := range names {
		c, ok := parseCard(s)
		if !ok {
			return nil, fmt.Errorf("unknown card %q", s)
		}
		out[i] = c
	}
	return out, nil
}
