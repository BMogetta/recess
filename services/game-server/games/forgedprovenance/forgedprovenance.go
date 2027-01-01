// Package forgedprovenance implements Forged Provenance, a bluffing and
// bidding game for 3 to 6 players: dealers stack sealed crates, bid on how
// many they can open without finding a Cursed Forgery, and the highest
// bidder appraises. The rules live in docs/games/forged-provenance.md;
// section numbers in comments refer to that document.
//
// Hidden information: which tiles a player holds, which tiles are in their
// stack and which tile they lost. FilterState sends each player only their
// own tiles and the tiles already revealed; FilterMovePayload hides which
// tile a move placed or discarded; nothing here logs. After the game,
// RedactFinishedState and RedactFinishedMovePayload keep which tile anyone
// lost (and the deal secret) out of the replay for good.
package forgedprovenance

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

func init() {
	games.Register(&ForgedProvenance{})
}

const (
	gameID     = "forgedprovenance"
	minPlayers = 3
	maxPlayers = 6
)

// Move actions (section 5).
const (
	ActionPlace         = "place"
	ActionAdd           = "add"
	ActionBid           = "bid"
	ActionPass          = "pass"
	ActionReveal        = "reveal"
	ActionDiscard       = "discard"
	ActionChooseStarter = "choose_starter"
	ActionTimeout       = "timeout"
)

// ForgedProvenance implements engine.Game, engine.SimultaneousGame,
// engine.StateFilter, engine.MovePayloadFilter, engine.FinishedRedactor,
// engine.TurnTimeoutHandler and engine.Withdrawer.
type ForgedProvenance struct{}

var (
	_ engine.Game               = (*ForgedProvenance)(nil)
	_ engine.SimultaneousGame   = (*ForgedProvenance)(nil)
	_ engine.StateFilter        = (*ForgedProvenance)(nil)
	_ engine.MovePayloadFilter  = (*ForgedProvenance)(nil)
	_ engine.FinishedRedactor   = (*ForgedProvenance)(nil)
	_ engine.TurnTimeoutHandler = (*ForgedProvenance)(nil)
	_ engine.Withdrawer         = (*ForgedProvenance)(nil)
)

func (g *ForgedProvenance) ID() string      { return gameID }
func (g *ForgedProvenance) Name() string    { return "Forged Provenance" }
func (g *ForgedProvenance) MinPlayers() int { return minPlayers }
func (g *ForgedProvenance) MaxPlayers() int { return maxPlayers }

// Init sets up a new game. players[0] starts the first round: the lobby has
// already resolved first_mover_policy, whose default is random (section 4).
func (g *ForgedProvenance) Init(players []engine.Player) (engine.GameState, error) {
	return newGame(players, dealrand.NewSecret())
}

// newGame builds the initial state; the deal secret drives every random
// choice the server makes later.
func newGame(players []engine.Player, secret string) (engine.GameState, error) {
	if len(players) < minPlayers || len(players) > maxPlayers {
		return engine.GameState{}, fmt.Errorf("forged provenance needs %d to %d players, got %d", minPlayers, maxPlayers, len(players))
	}
	w := wireState{DealSecret: secret, Identities: map[string]string{}, Hands: map[string][]string{}}
	for i, p := range players {
		id := string(p.ID)
		if id == "" || slices.Contains(w.Players, id) {
			return engine.GameState{}, errors.New("forged provenance needs distinct players")
		}
		w.Players = append(w.Players, id)
		w.Identities[id] = identities[i]
		w.Hands[id] = []string{tileRelic, tileRelic, tileRelic, tileForgery}
	}
	normalise(&w)
	w.newRound(w.Players[0])
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: "", Data: encodeWire(&w)}, nil
}

// action is a parsed move payload.
type action struct {
	kind   string
	tile   string
	amount int
	player string
}

// parseAction reads a move payload. Shapes:
//
//	{"action":"place","tile":"relic"}        opening tile (simultaneous)
//	{"action":"add","tile":"forgery"}        another tile on the own stack
//	{"action":"bid","amount":3}              open or raise the bidding
//	{"action":"pass"}
//	{"action":"reveal","owner":"<player>"}   the top tile of a rival's stack
//	{"action":"discard","tile":"relic"}      the tile lost to the own forgery
//	{"action":"choose_starter","player":"<player>"}
//	{"action":"timeout"}                     turn timer only
func parseAction(payload map[string]any) (action, error) {
	a := action{}
	a.kind, _ = payload["action"].(string)
	switch a.kind {
	case ActionPlace, ActionAdd, ActionDiscard:
		a.tile, _ = payload["tile"].(string)
		if a.tile != tileRelic && a.tile != tileForgery {
			return a, errors.New("this action requires 'tile' \"relic\" or \"forgery\"")
		}
	case ActionBid:
		n, ok := toInt(payload["amount"])
		if !ok {
			return a, errors.New("bid requires an integer 'amount'")
		}
		a.amount = n
	case ActionReveal:
		a.player, _ = payload["owner"].(string)
		if a.player == "" {
			return a, errors.New("reveal requires 'owner'")
		}
	case ActionChooseStarter:
		a.player, _ = payload["player"].(string)
		if a.player == "" {
			return a, errors.New("choose_starter requires 'player'")
		}
	case ActionPass, ActionTimeout:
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

// payload is the move payload of a.
func (a action) payload() map[string]any {
	p := map[string]any{"action": a.kind}
	switch a.kind {
	case ActionPlace, ActionAdd, ActionDiscard:
		p["tile"] = a.tile
	case ActionBid:
		p["amount"] = a.amount
	case ActionReveal:
		p["owner"] = a.player
	case ActionChooseStarter:
		p["player"] = a.player
	}
	return p
}

// prepare decodes the state and the payload and checks that the mover may
// act: in the opening any live player who has not placed yet, otherwise
// only the current player.
func prepare(state engine.GameState, move engine.Move) (wireState, action, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return w, action{}, err
	}
	p := string(move.PlayerID)
	if w.Phase == phaseOver {
		return w, action{}, errors.New("the game is over")
	}
	if !slices.Contains(w.Players, p) {
		return w, action{}, errors.New("you are not playing this game")
	}
	if w.Phase == phaseOpening {
		if !slices.Contains(w.opening(), p) {
			return w, action{}, errors.New("you have already placed your opening crate")
		}
	} else if move.PlayerID != state.CurrentPlayerID {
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
		a = w.timeoutAction(p)
	}
	return w, a, w.validate(p, a)
}

// ValidateMove checks that move is legal (section 5). In the opening it
// depends only on the mover's own tiles, never on other players' choices.
func (g *ForgedProvenance) ValidateMove(state engine.GameState, move engine.Move) error {
	_, _, err := prepare(state, move)
	return err
}

// ApplyMove applies a validated move.
func (g *ForgedProvenance) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	w, a, err := prepare(state, move)
	if err != nil {
		return state, err
	}
	current := w.apply(string(move.PlayerID), a)
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: engine.PlayerID(current), Data: encodeWire(&w)}, nil
}

// opening returns the live players who still owe their opening tile, in
// seat order.
func (w *wireState) opening() []string {
	if w.Phase != phaseOpening {
		return nil
	}
	var out []string
	for _, p := range w.livePlayers() {
		if !slices.Contains(w.Placed, p) {
			out = append(out, p)
		}
	}
	return out
}

// validate checks a for p. Error messages never name a tile kind: they
// reach logs and must not say what a player holds.
func (w *wireState) validate(p string, a action) error {
	hasTile := func() error {
		if !slices.Contains(w.Hands[p], a.tile) {
			return errors.New("that crate is not in your hand")
		}
		return nil
	}
	switch w.Phase {
	case phaseOpening:
		if a.kind != ActionPlace {
			return errors.New("place your opening crate")
		}
		return hasTile()
	case phasePlacement:
		switch a.kind {
		case ActionAdd:
			return hasTile()
		case ActionBid:
			if a.amount < 1 || a.amount > w.tableTotal() {
				return fmt.Errorf("bid from 1 to %d", w.tableTotal())
			}
			return nil
		}
		return errors.New("add a crate to your stack or open the bidding")
	case phaseBidding:
		switch a.kind {
		case ActionPass:
			return nil
		case ActionBid:
			if a.amount <= w.Bid || a.amount > w.tableTotal() {
				return fmt.Errorf("raise to between %d and %d, or pass", w.Bid+1, w.tableTotal())
			}
			return nil
		}
		return errors.New("raise the bid or pass")
	case phaseAppraisal:
		if a.kind != ActionReveal {
			return errors.New("reveal the top crate of a stack")
		}
		if a.player == p || !w.live(a.player) || w.StackCounts[a.player] == 0 {
			return errors.New("reveal the top crate of a rival's stack that still has face-down crates")
		}
		return nil
	case phaseDiscard:
		if a.kind != ActionDiscard {
			return errors.New("choose the crate you lose")
		}
		return hasTile()
	case phaseChooseStarter:
		if a.kind != ActionChooseStarter {
			return errors.New("choose who starts the next round")
		}
		if !w.live(a.player) {
			return errors.New("choose a player still in the game")
		}
		return nil
	}
	return fmt.Errorf("unknown phase %q", w.Phase)
}

// apply carries out a validated action for p and returns the player to act
// next ("" during the opening).
func (w *wireState) apply(p string, a action) string {
	switch a.kind {
	case ActionPlace:
		w.Hands[p], _ = removeTile(w.Hands[p], a.tile)
		w.Stacks[p] = append(w.Stacks[p], a.tile)
		w.Placed = append(w.Placed, p)
		if len(w.opening()) > 0 {
			return ""
		}
		w.Phase = phasePlacement
		w.Placed = []string{}
		return w.Starter
	case ActionAdd:
		w.Hands[p], _ = removeTile(w.Hands[p], a.tile)
		w.Stacks[p] = append(w.Stacks[p], a.tile)
		return nextLive(w, w.Players, p)
	case ActionBid:
		w.Bid, w.Bidder = a.amount, p
		w.Bids = append(w.Bids, wireBid{Player: p, Amount: a.amount})
		if a.amount == w.tableTotal() {
			return w.startAppraisal(p)
		}
		w.Phase = phaseBidding
		return w.nextBidder(p)
	case ActionPass:
		w.Passed = append(w.Passed, p)
		w.Bids = append(w.Bids, wireBid{Player: p, Amount: 0})
		if len(w.inBidding()) == 1 {
			return w.startAppraisal(w.Bidder)
		}
		return w.nextBidder(p)
	case ActionReveal:
		return w.reveal(a.player)
	case ActionDiscard:
		return w.loseTile(p, a.tile, true)
	case ActionChooseStarter:
		return w.newRound(a.player)
	}
	return p
}

// inBidding returns the live players who have not passed.
func (w *wireState) inBidding() []string {
	var out []string
	for _, q := range w.livePlayers() {
		if !slices.Contains(w.Passed, q) {
			out = append(out, q)
		}
	}
	return out
}

// nextBidder returns the next live player after p who has not passed.
func (w *wireState) nextBidder(p string) string {
	start := slices.Index(w.Players, p)
	for k := 1; k <= len(w.Players); k++ {
		q := w.Players[(start+k+len(w.Players))%len(w.Players)]
		if w.live(q) && !slices.Contains(w.Passed, q) {
			return q
		}
	}
	return p
}

// startAppraisal hands the appraisal to a (section 5.3): their own stack is
// revealed first, top to bottom, which needs no choice, so it happens at
// once. The appraisal stops at a Cursed Forgery or when the bid is reached.
func (w *wireState) startAppraisal(a string) string {
	w.Phase = phaseAppraisal
	w.Appraiser = a
	w.Reveals = []wireReveal{}
	for len(w.Stacks[a]) > 0 {
		if next, done := w.revealTop(a); done {
			return next
		}
	}
	return a
}

// reveal turns over the top tile of owner's stack for the appraiser.
func (w *wireState) reveal(owner string) string {
	next, _ := w.revealTop(owner)
	return next
}

// revealTop turns over the top tile of owner's stack and resolves the
// appraisal when it ends. done reports that it ended.
func (w *wireState) revealTop(owner string) (next string, done bool) {
	stack := w.Stacks[owner]
	tile := stack[len(stack)-1]
	w.Stacks[owner] = slices.Clone(stack[:len(stack)-1])
	w.Reveals = append(w.Reveals, wireReveal{Owner: owner, Tile: tile})
	switch {
	case tile == tileForgery:
		return w.endAppraisal(false, owner), true
	case len(w.Reveals) == w.Bid:
		return w.endAppraisal(true, ""), true
	}
	return w.Appraiser, false
}

// endAppraisal records the result and returns every tile to its owner's
// hand (section 6), then scores the success or starts the loss.
func (w *wireState) endAppraisal(success bool, forgeryOwner string) string {
	a := w.Appraiser
	w.LastAppraisal = &wireAppraisal{
		Round:        w.Round,
		Appraiser:    a,
		Bid:          w.Bid,
		Reveals:      slices.Clone(w.Reveals),
		Success:      success,
		ForgeryOwner: forgeryOwner,
	}
	w.returnTiles()
	if success {
		w.Seals[a]++
		if w.Seals[a] >= sealsToWin {
			return w.end(a, endSeals)
		}
		return w.newRound(a)
	}
	hand := w.Hands[a]
	if forgeryOwner == a {
		if count(hand, tileRelic) > 0 && count(hand, tileForgery) > 0 {
			w.Phase = phaseDiscard
			return a
		}
		// One kind left: nothing to choose.
		return w.loseTile(a, hand[0], true)
	}
	return w.loseTile(a, hand[w.rng("loss").IntN(len(hand))], false)
}

// returnTiles puts every stacked and revealed tile back in its owner's
// hand.
func (w *wireState) returnTiles() {
	for _, r := range w.Reveals {
		if slices.Contains(w.Players, r.Owner) {
			w.Hands[r.Owner] = append(w.Hands[r.Owner], r.Tile)
		}
	}
	for _, p := range w.Players {
		w.Hands[p] = sortedHand(append(w.Hands[p], w.Stacks[p]...))
		w.Stacks[p] = []string{}
	}
	w.Reveals = []wireReveal{}
}

// loseTile removes tile from the appraiser a for good (section 6) and
// decides who starts next (section 7). own reports that a's own Cursed
// Forgery stopped the appraisal.
func (w *wireState) loseTile(a, tile string, own bool) string {
	w.Hands[a], _ = removeTile(w.Hands[a], tile)
	last := w.LastAppraisal
	last.Lost = true
	last.LostTile = tile
	if len(w.Hands[a]) > 0 {
		return w.newRound(a)
	}
	last.Eliminated = true
	w.Eliminated = append(w.Eliminated, a)
	if live := w.livePlayers(); len(live) == 1 {
		return w.end(live[0], endLastPlayer)
	}
	if own {
		w.Phase = phaseChooseStarter
		return a
	}
	return w.newRound(last.ForgeryOwner)
}

// newRound starts round Round+1 with starter (section 5.1): everyone
// places an opening tile at once, so nobody is on the move.
func (w *wireState) newRound(starter string) string {
	w.Round++
	w.Starter = starter
	w.Phase = phaseOpening
	w.Placed = []string{}
	w.Bid, w.Bidder = 0, ""
	w.Passed = []string{}
	w.Bids = []wireBid{}
	w.Appraiser = ""
	w.Reveals = []wireReveal{}
	return ""
}

func (w *wireState) end(winner, reason string) string {
	w.Phase = phaseOver
	w.WinnerID = winner
	w.EndReason = reason
	return winner
}

// rng returns the random source for one server choice of this round:
// purpose tells the choices of a round apart. It derives from the hidden
// deal secret, so a replay of the move log reproduces every choice.
func (w *wireState) rng(purpose string) *rand.Rand {
	return dealrand.Rand(w.DealSecret, purpose, w.Round)
}

// timeoutAction is what the turn timer plays for p (section 9): a tile at
// random in the opening and the discard (a fixed pick would tell rivals
// what the player holds), the lowest bid in placement, a pass in bidding,
// the next rival stack clockwise in the appraisal and the next seat when
// choosing a starter.
func (w *wireState) timeoutAction(p string) action {
	// Each phase draws from its own stream: the opening and the discard of
	// one round may see the same hand, and a shared stream would discard
	// the tile the timer opened with.
	pick := func(phase string) string {
		hand := w.Hands[p]
		if len(hand) == 0 {
			return tileRelic
		}
		return hand[w.rng("timeout:"+phase+":"+p).IntN(len(hand))]
	}
	switch w.Phase {
	case phaseOpening:
		return action{kind: ActionPlace, tile: pick(phaseOpening)}
	case phasePlacement:
		return action{kind: ActionBid, amount: 1}
	case phaseBidding:
		return action{kind: ActionPass}
	case phaseAppraisal:
		start := slices.Index(w.Players, p)
		for k := 1; k < len(w.Players); k++ {
			q := w.Players[(start+k)%len(w.Players)]
			if w.live(q) && w.StackCounts[q] > 0 {
				return action{kind: ActionReveal, player: q}
			}
		}
	case phaseDiscard:
		return action{kind: ActionDiscard, tile: pick(phaseDiscard)}
	case phaseChooseStarter:
		return action{kind: ActionChooseStarter, player: nextLive(w, w.Players, p)}
	}
	return action{kind: ActionTimeout}
}

// IsOver reports the end of the game (section 8): a second Authentication
// Seal, or a single player left.
func (g *ForgedProvenance) IsOver(state engine.GameState) (bool, engine.Result) {
	phase, _ := state.Data["phase"].(string)
	if phase != phaseOver {
		return false, engine.Result{}
	}
	winner, _ := state.Data["winner_id"].(string)
	if winner == "" {
		return true, engine.Result{Status: engine.ResultDraw}
	}
	id := engine.PlayerID(winner)
	return true, engine.Result{Status: engine.ResultWin, WinnerID: &id}
}

// SimultaneousPlayers implements engine.SimultaneousGame: in the opening,
// the live players who have not placed their opening tile, in seat order.
func (g *ForgedProvenance) SimultaneousPlayers(state engine.GameState) []engine.PlayerID {
	if phase, _ := state.Data["phase"].(string); phase != phaseOpening {
		return nil
	}
	w, err := decodeWire(state.Data)
	if err != nil {
		return nil
	}
	var out []engine.PlayerID
	for _, p := range w.opening() {
		out = append(out, engine.PlayerID(p))
	}
	return out
}

// SimultaneousTimeoutMove implements engine.SimultaneousGame: the timer
// places a tile at random from the player's hand.
func (g *ForgedProvenance) SimultaneousTimeoutMove(engine.GameState, engine.PlayerID, string) map[string]any {
	return map[string]any{"action": ActionTimeout}
}

// TimeoutMove implements engine.TurnTimeoutHandler. Whatever the penalty,
// the timer plays the default action of the phase (see timeoutAction): a
// forfeit would end the game for every player.
func (g *ForgedProvenance) TimeoutMove(string) map[string]any {
	return map[string]any{"action": ActionTimeout}
}

// Withdraw implements engine.Withdrawer (section 9). The leaver's tiles
// leave the game unseen. A round whose auction or appraisal depended on
// them (they lead the bidding or appraise, the bid no longer fits on the
// table, or an appraisal is under way) is called off: every tile goes back
// to its owner and a new round starts. The last player left wins.
func (g *ForgedProvenance) Withdraw(state engine.GameState, playerID engine.PlayerID) (engine.GameState, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return state, err
	}
	p := string(playerID)
	if w.Phase == phaseOver {
		return state, errors.New("the game is over")
	}
	if !slices.Contains(w.Players, p) {
		return state, fmt.Errorf("player %s is not in the game", p)
	}
	seats := slices.Clone(w.Players)
	current := string(state.CurrentPlayerID)
	// An eliminated dealer has no crates: no round depends on them.
	wasLive := w.live(p)

	// The leaver's revealed tiles leave with them.
	w.Reveals = slices.DeleteFunc(w.Reveals, func(r wireReveal) bool { return r.Owner == p })
	w.Hands[p], w.Stacks[p] = []string{}, []string{}
	w.HandCounts[p], w.StackCounts[p], w.TileCounts[p] = 0, 0, 0
	w.Players = slices.DeleteFunc(w.Players, func(id string) bool { return id == p })
	w.Eliminated = slices.DeleteFunc(w.Eliminated, func(id string) bool { return id == p })
	w.Placed = slices.DeleteFunc(w.Placed, func(id string) bool { return id == p })
	w.Passed = slices.DeleteFunc(w.Passed, func(id string) bool { return id == p })
	w.Withdrawn = append(w.Withdrawn, p)
	next := nextLive(&w, seats, p)

	if live := w.livePlayers(); len(live) == 1 {
		current = w.end(live[0], endLastPlayer)
		w.syncCounts()
		return engine.GameState{CurrentPlayerID: engine.PlayerID(current), Data: encodeWire(&w)}, nil
	}
	if w.Starter == p {
		w.Starter = next
	}
	callOff := func(starter string) string {
		w.returnTiles()
		return w.newRound(starter)
	}
	// nextBidderFrom finds the bidder after the leaver in the seat order
	// they were part of.
	nextBidderFrom := func() string {
		start := slices.Index(seats, p)
		for k := 1; k < len(seats); k++ {
			q := seats[(start+k)%len(seats)]
			if w.live(q) && !slices.Contains(w.Passed, q) {
				return q
			}
		}
		return next
	}
	switch {
	case !wasLive && w.Phase != phaseChooseStarter:
		// Nothing changes for the others.
	case w.Phase == phasePlacement:
		if current == p {
			current = next
		}
	case w.Phase == phaseBidding:
		switch {
		case w.Bidder == p:
			current = callOff(next)
		case w.Bid > w.tableTotal():
			current = callOff(w.Bidder)
		case w.Bid == w.tableTotal(), len(w.inBidding()) == 1:
			current = w.startAppraisal(w.Bidder)
		case current == p:
			current = nextBidderFrom()
		}
	case w.Phase == phaseAppraisal:
		starter := w.Appraiser
		if starter == p {
			starter = next
		}
		current = callOff(starter)
	case w.Phase == phaseDiscard:
		if w.Appraiser == p {
			current = w.newRound(next)
		}
	case w.Phase == phaseChooseStarter:
		if w.Appraiser == p {
			current = w.newRound(next)
		}
	}
	w.syncCounts()
	return engine.GameState{CurrentPlayerID: engine.PlayerID(current), Data: encodeWire(&w)}, nil
}

// FilterState hides what section 3 says a player cannot see: every other
// player's hand and face-down stack (the counts stay), which tile the last
// appraiser lost unless the viewer is that appraiser, and the deal secret
// behind the server's random choices. Spectators (playerID == "") see no tile that is
// not face up.
func (g *ForgedProvenance) FilterState(state engine.GameState, playerID engine.PlayerID) engine.GameState {
	w, err := decodeWire(state.Data)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{}}
	}
	viewer := string(playerID)
	for id := range w.Hands {
		if id != viewer || viewer == "" {
			w.Hands[id] = []string{}
		}
	}
	for id := range w.Stacks {
		if id != viewer || viewer == "" {
			w.Stacks[id] = []string{}
		}
	}
	if a := w.LastAppraisal; a != nil && (viewer == "" || a.Appraiser != viewer) {
		a.LostTile = ""
	}
	w.DealSecret = ""
	data := encodeWire(&w)
	delete(data, dealrand.StateKey)
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
}

// FilterMovePayload hides which tile a placement or a discard was from
// everyone but the player who made it.
func (g *ForgedProvenance) FilterMovePayload(payload map[string]any, mover, viewer engine.PlayerID) map[string]any {
	if viewer == mover {
		return payload
	}
	if _, ok := payload["tile"]; !ok {
		return payload
	}
	return withoutTile(payload)
}

// withoutTile returns a copy of payload without its "tile".
func withoutTile(payload map[string]any) map[string]any {
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		if k != "tile" {
			out[k] = v
		}
	}
	return out
}

// RedactFinishedState hides from a finished session's replay what stays
// secret after the game (section 11, decision 10): which tile each player
// lost and the deal secret behind the server's random choices. Which tile was lost
// also shows in the loser's later hand and stack, so a player who owns
// fewer than four tiles has both emptied (the counts stay). A full set is
// always the public three relics and one forgery (newGame), so showing it
// tells nothing; dealing any other mix would break this rule. Tiles
// revealed during an appraisal were public and stay.
func (g *ForgedProvenance) RedactFinishedState(state engine.GameState) engine.GameState {
	w, err := decodeWire(state.Data)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{}}
	}
	for id := range w.Hands {
		if w.TileCounts[id] < tilesPerPlayer {
			w.Hands[id] = []string{}
		}
	}
	for id := range w.Stacks {
		if w.TileCounts[id] < tilesPerPlayer {
			w.Stacks[id] = []string{}
		}
	}
	if a := w.LastAppraisal; a != nil {
		a.LostTile = ""
	}
	w.DealSecret = ""
	data := encodeWire(&w)
	delete(data, dealrand.StateKey)
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
}

// RedactFinishedMovePayload drops the tile of every placement, addition and
// discard from a finished session's replay. A discard names the lost tile,
// and a later placement can show which tile a player kept; the payload
// alone does not tell whether its mover had lost a tile, so every one goes.
func (g *ForgedProvenance) RedactFinishedMovePayload(payload map[string]any) map[string]any {
	if _, ok := payload["tile"]; !ok {
		return payload
	}
	return withoutTile(payload)
}
