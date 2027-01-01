// Package bureaucracy implements Bureaucracy, a bluffing card game for 2 to
// 6 players with one loser and no single winner. The rules live in
// docs/games/bureaucracy.md; section numbers in comments refer to that
// document.
package bureaucracy

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	games.Register(&Bureaucracy{})
}

const (
	gameID     = "bureaucracy"
	minPlayers = 2
	maxPlayers = 6
)

// Move actions (section 5).
const (
	ActionOffer   = "offer"
	ActionJudge   = "judge"
	ActionLook    = "look"
	ActionPassOn  = "pass_on"
	ActionTimeout = "timeout"
)

// Bureaucracy implements engine.Game, engine.StateFilter,
// engine.MovePayloadFilter, engine.TurnTimeoutHandler and engine.Withdrawer.
type Bureaucracy struct{}

var (
	_ engine.Game               = (*Bureaucracy)(nil)
	_ engine.StateFilter        = (*Bureaucracy)(nil)
	_ engine.MovePayloadFilter  = (*Bureaucracy)(nil)
	_ engine.TurnTimeoutHandler = (*Bureaucracy)(nil)
	_ engine.Withdrawer         = (*Bureaucracy)(nil)
)

func (g *Bureaucracy) ID() string      { return gameID }
func (g *Bureaucracy) Name() string    { return "Bureaucracy" }
func (g *Bureaucracy) MinPlayers() int { return minPlayers }
func (g *Bureaucracy) MaxPlayers() int { return maxPlayers }

// Init deals a new game. players[0] starts the first round: the lobby has
// already resolved first_mover_policy, whose default is random (section 3
// step 4).
func (g *Bureaucracy) Init(players []engine.Player) (engine.GameState, error) {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 0
	}
	return newGame(players, int64(seed))
}

// newGame builds the initial state deterministically from seed (section 3).
func newGame(players []engine.Player, seed int64) (engine.GameState, error) {
	if len(players) < minPlayers || len(players) > maxPlayers {
		return engine.GameState{}, fmt.Errorf("bureaucracy needs %d to %d players, got %d", minPlayers, maxPlayers, len(players))
	}
	ids := make([]string, len(players))
	for i, p := range players {
		if slices.Contains(ids[:i], string(p.ID)) {
			return engine.GameState{}, errors.New("bureaucracy needs distinct players")
		}
		ids[i] = string(p.ID)
	}
	deck := shuffledDeck(rand.New(rand.NewSource(seed)))
	w := wireState{
		Players:  ids,
		Phase:    phaseOffer,
		GameSeed: seed,
		Hands:    map[string][]wireCard{},
		Trays:    map[string][]wireCard{},
	}
	if len(ids) == 2 {
		for _, id := range deck[:twoPlayerRemoved] {
			w.Removed = append(w.Removed, cardWire(id))
		}
		w.RemovedCount = twoPlayerRemoved
		deck = deck[twoPlayerRemoved:]
	}
	// Deal one at a time from the first seat, so the first seats get the
	// extra cards when the deck does not split evenly.
	for i, id := range deck {
		p := ids[i%len(ids)]
		w.Hands[p] = append(w.Hands[p], cardWire(id))
	}
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: encodeWire(&w)}, nil
}

// action is a parsed move payload.
type action struct {
	kind     string
	cardID   int
	to       string
	declared string
	verdict  string
}

// parseAction reads a move payload. Shapes:
//
//	{"action":"offer","card_id":17,"to":"<player>","declared":"tax_audit"}
//	{"action":"judge","verdict":"true"}     or "false": the declaration is true / false
//	{"action":"look"}
//	{"action":"pass_on","to":"<player>","declared":"subpoena"}
//	{"action":"timeout"}                     turn timer only
func parseAction(payload map[string]any) (action, error) {
	a := action{cardID: -1}
	a.kind, _ = payload["action"].(string)
	switch a.kind {
	case ActionOffer:
		id, ok := toInt(payload["card_id"])
		if !ok {
			return a, errors.New("offer requires an integer 'card_id'")
		}
		a.cardID = id
		fallthrough
	case ActionPassOn:
		a.to, _ = payload["to"].(string)
		a.declared, _ = payload["declared"].(string)
		if a.to == "" {
			return a, errors.New("this action requires 'to'")
		}
		if typeIndex(a.declared) < 0 {
			return a, fmt.Errorf("unknown dossier type %q", a.declared)
		}
	case ActionJudge:
		a.verdict, _ = payload["verdict"].(string)
		if a.verdict != verdictTrue && a.verdict != verdictFalse {
			return a, errors.New("judge requires 'verdict' \"true\" or \"false\"")
		}
	case ActionLook, ActionTimeout:
	default:
		return a, fmt.Errorf("unknown action %q", a.kind)
	}
	return a, nil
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

// prepare decodes the state and the payload and checks whose turn it is.
func prepare(state engine.GameState, move engine.Move) (wireState, action, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return w, action{}, err
	}
	if w.Phase == phaseOver {
		return w, action{}, errors.New("the game is over")
	}
	if !w.active(string(move.PlayerID)) {
		return w, action{}, errors.New("you are not playing this game")
	}
	if move.PlayerID != state.CurrentPlayerID {
		return w, action{}, errors.New("it is not your turn")
	}
	a, err := parseAction(move.Payload)
	if err != nil {
		return w, action{}, err
	}
	if a.kind == ActionTimeout {
		if !move.FromTurnTimer {
			return w, action{}, errors.New("timeout moves come only from the turn timer")
		}
		a = w.timeoutAction(string(move.PlayerID))
	}
	return w, a, w.validate(string(move.PlayerID), a)
}

// ValidateMove checks that move is legal for the current player (section 5).
func (g *Bureaucracy) ValidateMove(state engine.GameState, move engine.Move) error {
	_, _, err := prepare(state, move)
	return err
}

// ApplyMove applies a validated move. A round spans several moves: the
// offer, then a look and a pass-on per player the card travels through,
// then the judgement that resolves it.
func (g *Bureaucracy) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	w, a, err := prepare(state, move)
	if err != nil {
		return state, err
	}
	current := w.apply(string(move.PlayerID), a)
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: engine.PlayerID(current), Data: encodeWire(&w)}, nil
}

func (w *wireState) validate(p string, a action) error {
	switch w.Phase {
	case phaseOffer:
		if a.kind != ActionOffer {
			return errors.New("start the round by passing a card")
		}
		if !slices.ContainsFunc(w.Hands[p], func(c wireCard) bool { return c.ID == a.cardID }) {
			return errors.New("that card is not in your hand")
		}
		if a.to == p || !w.active(a.to) {
			return errors.New("pass the card to an opponent still in the game")
		}
	case phaseRespond:
		switch a.kind {
		case ActionJudge:
		case ActionLook:
			if len(w.uninvolved(p)) == 0 {
				return errors.New("everyone else has been involved: you must judge")
			}
		default:
			return errors.New("judge the declaration or look at the card")
		}
	case phasePassOn:
		if a.kind != ActionPassOn {
			return errors.New("pass the card on")
		}
		if a.to == p || !w.active(a.to) || slices.Contains(w.Round.Involved, a.to) {
			return errors.New("pass the card to a player not involved in this round")
		}
	default:
		return fmt.Errorf("unknown phase %q", w.Phase)
	}
	return nil
}

// apply carries out a validated action for p and returns the player to act
// next.
func (w *wireState) apply(p string, a action) string {
	switch a.kind {
	case ActionOffer:
		w.Hands[p], _ = removeCard(w.Hands[p], a.cardID)
		card := cardWire(a.cardID)
		w.Round = &wireRound{
			Number:   w.RoundsPlayed + 1,
			Starter:  p,
			Sender:   p,
			Receiver: a.to,
			Declared: a.declared,
			Card:     &card,
			Involved: []string{p, a.to},
			SeenBy:   []string{p},
			Chain:    []wirePass{{From: p, To: a.to, Declared: a.declared}},
		}
		w.Phase = phaseRespond
		return a.to
	case ActionLook:
		if !slices.Contains(w.Round.SeenBy, p) {
			w.Round.SeenBy = append(w.Round.SeenBy, p)
		}
		w.Phase = phasePassOn
		return p
	case ActionPassOn:
		r := w.Round
		r.Sender, r.Receiver, r.Declared = p, a.to, a.declared
		r.Involved = append(r.Involved, a.to)
		r.Chain = append(r.Chain, wirePass{From: p, To: a.to, Declared: a.declared})
		w.Phase = phaseRespond
		return a.to
	case ActionJudge:
		return w.judge(a.verdict)
	}
	return p
}

// judge reveals the card and gives it to the sender when the verdict is
// right, to the receiver when it is wrong (section 7).
func (w *wireState) judge(verdict string) string {
	r := w.Round
	truth := r.Card.Type == r.Declared
	correct := (verdict == verdictTrue) == truth
	taker := r.Receiver
	if correct {
		taker = r.Sender
	}
	w.LastRound = &wireResolution{
		Number:   r.Number,
		Card:     *r.Card,
		Declared: r.Declared,
		Sender:   r.Sender,
		Judge:    r.Receiver,
		Verdict:  verdict,
		Correct:  correct,
		Taker:    taker,
		Chain:    r.Chain,
	}
	w.Trays[taker] = append(w.Trays[taker], *r.Card)
	w.Round = nil
	w.RoundsPlayed++
	return w.startRound(taker, typeOf(w.LastRound.Card.ID))
}

// startRound hands the next round to p, who just took a card of type typ,
// unless p meets a loser condition (section 8).
func (w *wireState) startRound(p string, typ int) string {
	switch {
	case typ >= 0 && w.trayCount(p, typ) >= sanctionCount:
		w.end(p, endSanction)
		w.SanctionType = typeNames[typ]
	case len(w.Hands[p]) == 0:
		w.end(p, endEmptyHand)
	default:
		w.Phase = phaseOffer
	}
	return p
}

// end finishes the game with loser as the one loser. On a table of two the
// other player is the winner.
func (w *wireState) end(loser, reason string) {
	w.Phase = phaseOver
	w.LoserID = loser
	w.EndReason = reason
	if len(w.Players) == 2 {
		w.WinnerID = seatsAfter(w.Players, loser)[0]
	}
}

// timeoutAction is the action the turn timer plays for p (section 10): a
// card of the hand to the next seat, declaring a type, both drawn from the
// game seed (a fixed card would follow id order and so type order, and a
// fixed truthful declaration would tell every player the verdict); a
// verdict of true; a pass to the next uninvolved seat with the same
// declaration.
func (w *wireState) timeoutAction(p string) action {
	switch w.Phase {
	case phaseOffer:
		if len(w.Hands[p]) == 0 {
			return action{kind: ActionTimeout}
		}
		hand := w.Hands[p]
		rng := rand.New(rand.NewSource(w.GameSeed + int64(w.RoundsPlayed)))
		c := hand[rng.Intn(len(hand))]
		declared := typeNames[rng.Intn(numTypes)]
		return action{kind: ActionOffer, cardID: c.ID, to: seatsAfter(w.Players, p)[0], declared: declared}
	case phasePassOn:
		if next := w.uninvolved(p); len(next) > 0 {
			return action{kind: ActionPassOn, to: next[0], declared: w.Round.Declared}
		}
	}
	return action{kind: ActionJudge, verdict: verdictTrue}
}

// IsOver reports the end of the game (section 8). A loser leaves every other
// player still in the game a winner; the result names the winner only when
// one player is left besides the loser, or when everyone else withdrew.
func (g *Bureaucracy) IsOver(state engine.GameState) (bool, engine.Result) {
	phase, _ := state.Data["phase"].(string)
	if phase != phaseOver {
		return false, engine.Result{}
	}
	res := engine.Result{Status: engine.ResultWin}
	if loser, _ := state.Data["loser_id"].(string); loser != "" {
		id := engine.PlayerID(loser)
		res.LoserID = &id
	}
	if winner, _ := state.Data["winner_id"].(string); winner != "" {
		id := engine.PlayerID(winner)
		res.WinnerID = &id
	}
	return true, res
}

// TimeoutMove implements engine.TurnTimeoutHandler. Whatever the penalty,
// the timer plays the default action of the phase (see timeoutAction): the
// game has no turn to skip, and a forfeit would end it for every player.
func (g *Bureaucracy) TimeoutMove(string) map[string]any {
	return map[string]any{"action": ActionTimeout}
}

// Withdraw implements engine.Withdrawer (section 10). The player's hand
// leaves the game unseen and their tray stays face up on the table. A card
// in flight that they passed or are holding goes to the other player of
// that hand-off, who starts the next round with it; a player who looked at
// the card and has nobody left to pass it to does the same. The last player
// left wins.
func (g *Bureaucracy) Withdraw(state engine.GameState, playerID engine.PlayerID) (engine.GameState, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return state, err
	}
	p := string(playerID)
	if w.Phase == phaseOver {
		return state, errors.New("the game is over")
	}
	if !w.active(p) {
		return state, fmt.Errorf("player %s is not in the game", p)
	}
	next := seatsAfter(w.Players, p)[0]
	current := string(state.CurrentPlayerID)

	w.Removed = append(w.Removed, w.Hands[p]...)
	w.RemovedCount += len(w.Hands[p])
	w.Hands[p] = []wireCard{}
	w.Players = slices.DeleteFunc(slices.Clone(w.Players), func(id string) bool { return id == p })
	w.Withdrawn = append(w.Withdrawn, p)

	if len(w.Players) == 1 {
		w.Phase = phaseOver
		w.WinnerID = w.Players[0]
		w.EndReason = endLastPlayer
		w.Round = nil
		w.syncCounts()
		return engine.GameState{CurrentPlayerID: engine.PlayerID(w.Players[0]), Data: encodeWire(&w)}, nil
	}

	if r := w.Round; r != nil {
		holder := ""
		switch {
		case p == r.Receiver:
			holder = r.Sender
		case p == r.Sender:
			holder = r.Receiver
		case w.Phase == phasePassOn && len(w.uninvolved(r.Receiver)) == 0:
			holder = r.Receiver
		}
		if holder != "" {
			w.Hands[holder] = append(w.Hands[holder], *r.Card)
			w.Round = nil
			// The cut round keeps its number; the next one gets a new one.
			w.RoundsPlayed++
			current = w.startRound(holder, -1)
		}
	} else if current == p {
		current = w.startRound(next, -1)
	}
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: engine.PlayerID(current), Data: encodeWire(&w)}, nil
}

// FilterState hides what section 1 says a player cannot see: the other
// hands (counts stay), the cards out of play, the shuffle seed and the card
// in flight unless the viewer chose it or looked at it. Spectators
// (playerID == "") see no hand and no card in flight.
func (g *Bureaucracy) FilterState(state engine.GameState, playerID engine.PlayerID) engine.GameState {
	w, err := decodeWire(state.Data)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{}}
	}
	viewer := string(playerID)
	for id := range w.Hands {
		if id != viewer || viewer == "" {
			w.Hands[id] = []wireCard{}
		}
	}
	w.Removed = []wireCard{}
	w.GameSeed = 0
	if r := w.Round; r != nil && (viewer == "" || !slices.Contains(r.SeenBy, viewer)) {
		r.Card = nil
	}
	data := encodeWire(&w)
	delete(data, "game_seed")
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
}

// FilterMovePayload hides which card an offer passed from everyone but the
// player who passed it.
func (g *Bureaucracy) FilterMovePayload(payload map[string]any, mover, viewer engine.PlayerID) map[string]any {
	if viewer == mover || payload["action"] != ActionOffer {
		return payload
	}
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		if k != "card_id" {
			out[k] = v
		}
	}
	return out
}
