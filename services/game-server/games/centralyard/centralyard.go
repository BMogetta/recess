// Package centralyard implements Central Yard, a two-player trading card
// game played over rounds. The rules live in docs/games/central-yard.md;
// section numbers in comments refer to that document.
package centralyard

import (
	"errors"
	"fmt"
	"math/rand"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	games.Register(&CentralYard{})
}

const gameID = "centralyard"

// Phases stored in state Data.
const (
	phasePlaying  = "playing"
	phaseGameOver = "game_over"
)

// Match modes (section 9), selected by the match_mode room setting.
const (
	SettingMatchMode = "match_mode"
	ModeStandard     = "standard"
	ModeQuick        = "quick"
)

// Timeout penalties understood by TimeoutMove.
const (
	penaltyLoseTurn = "lose_turn"
	penaltyLoseGame = "lose_game"
)

// CentralYard implements engine.Game, engine.StateFilter,
// engine.SettingsInitializer, engine.TurnTimeoutHandler and
// engine.LobbySettingsProvider.
type CentralYard struct{}

func (g *CentralYard) ID() string      { return gameID }
func (g *CentralYard) Name() string    { return "Central Yard" }
func (g *CentralYard) MinPlayers() int { return 2 }
func (g *CentralYard) MaxPlayers() int { return 2 }

// Init starts a Standard Match. The lobby calls InitWithSettings instead so
// the room's match_mode applies.
func (g *CentralYard) Init(players []engine.Player) (engine.GameState, error) {
	return g.InitWithSettings(players, nil)
}

// InitWithSettings starts a match in the mode chosen by the match_mode room
// setting. players[0] takes the first turn of round 1: the lobby has already
// resolved first_mover_policy, whose default is random (section 3 step 9).
func (g *CentralYard) InitWithSettings(players []engine.Player, settings map[string]string) (engine.GameState, error) {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 0
	}
	return newMatch(players, settings[SettingMatchMode], int64(seed))
}

// newMatch builds the initial state deterministically from seed.
func newMatch(players []engine.Player, mode string, seed int64) (engine.GameState, error) {
	if len(players) != 2 {
		return engine.GameState{}, fmt.Errorf("centralyard requires exactly 2 players, got %d", len(players))
	}
	if players[0].ID == players[1].ID {
		return engine.GameState{}, errors.New("centralyard requires two distinct players")
	}
	if mode == "" {
		mode = ModeStandard
	}
	if mode != ModeStandard && mode != ModeQuick {
		return engine.GameState{}, fmt.Errorf("centralyard: unknown match mode %q", mode)
	}
	ids := []string{string(players[0].ID), string(players[1].ID)}
	w := wireState{
		Players:    ids,
		Mode:       mode,
		SealsToWin: sealsToWin(mode),
		Seals:      map[string]int{ids[0]: 0, ids[1]: 0},
		Round:      1,
		Phase:      phasePlaying,
		GameSeed:   seed,
		Rounds:     []wireRound{},
	}
	startRound(&w, 0)
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: encodeWire(&w)}, nil
}

func sealsToWin(mode string) int {
	if mode == ModeQuick {
		return 1
	}
	return 2
}

// startRound deals a fresh round for w.Round with starter taking the first
// turn. Each round's shuffle derives from game_seed and the round number, so
// the same initial state plus the move log reproduces every later state.
func startRound(w *wireState, starter int) {
	rng := rand.New(rand.NewSource(w.GameSeed*1000 + int64(w.Round)))
	t := newRoundTable(rng)
	writeTable(w, &t)
	w.RoundStarter = w.Players[starter]
	w.RoundTurns = 0
	w.Phase = phasePlaying
}

// ---------------------------------------------------------------------------
// Moves
// ---------------------------------------------------------------------------

// ValidateMove checks that move is a legal action from section 5 for the
// current player.
func (g *CentralYard) ValidateMove(state engine.GameState, move engine.Move) error {
	w, err := decodeWire(state.Data)
	if err != nil {
		return err
	}
	if w.Phase != phasePlaying {
		return errors.New("the match is over")
	}
	if move.PlayerID != state.CurrentPlayerID {
		return errors.New("it is not your turn")
	}
	p := seatOf(w.Players, string(move.PlayerID))
	if p < 0 {
		return errors.New("you are not playing this match")
	}
	a, err := parseAction(move.Payload)
	if err != nil {
		return err
	}
	if a.Kind == actTimeout {
		if !move.FromTurnTimer {
			return errors.New("timeout moves come only from the turn timer")
		}
		return nil
	}
	t, err := tableFromWire(&w)
	if err != nil {
		return err
	}
	return t.validate(p, a)
}

// ApplyMove applies a validated move, refills the Market, checks the
// round end conditions and, when a round ends, scores it and either deals
// the next round or ends the match.
func (g *CentralYard) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return state, err
	}
	p := seatOf(w.Players, string(move.PlayerID))
	if p < 0 {
		return state, errors.New("you are not playing this match")
	}
	a, err := parseAction(move.Payload)
	if err != nil {
		return state, err
	}
	other := w.Players[1-p]

	if a.Kind == actTimeout {
		if !move.FromTurnTimer {
			return state, errors.New("timeout moves come only from the turn timer")
		}
		w.RoundTurns++
		w.LastAction = &wireLastAction{PlayerID: w.Players[p], Action: ActionTimeout, Penalty: a.Penalty}
		if a.Penalty == penaltyLoseGame {
			w.Forfeit = w.Players[p]
			w.WinnerID = other
			w.Phase = phaseGameOver
			return engine.GameState{CurrentPlayerID: engine.PlayerID(other), Data: encodeWire(&w)}, nil
		}
		// A lost turn draws nothing and sells nothing, so it counts toward
		// the no-progress rule like an exchange does.
		t, err := tableFromWire(&w)
		if err != nil {
			return state, err
		}
		next := other
		roundOver := t.pass()
		writeTable(&w, &t)
		if roundOver {
			next = resolveRound(&w, &t, reasonNoProgress)
		}
		return engine.GameState{CurrentPlayerID: engine.PlayerID(next), Data: encodeWire(&w)}, nil
	}

	t, err := tableFromWire(&w)
	if err != nil {
		return state, err
	}
	if err := t.validate(p, a); err != nil {
		return state, err
	}
	rec := outcome{Tier: -1}
	roundOver := t.apply(p, a, &rec)
	w.LastAction = lastActionWire(w.Players[p], a, &rec)
	w.RoundTurns++
	writeTable(&w, &t)

	next := other
	if roundOver {
		next = resolveRound(&w, &t, t.endReason())
	}
	return engine.GameState{CurrentPlayerID: engine.PlayerID(next), Data: encodeWire(&w)}, nil
}

func lastActionWire(playerID string, a action, rec *outcome) *wireLastAction {
	la := &wireLastAction{PlayerID: playerID, Refilled: rec.Refilled}
	switch a.Kind {
	case actTakeGood:
		la.Action = ActionTakeGood
		la.Slots = []int{a.Slot}
		la.Taken = cardList(rec.Taken)
	case actExchange:
		la.Action = ActionExchange
		la.Slots = append([]int(nil), a.TakeSlots...)
		la.Taken = cardList(rec.Taken)
		la.Given = cardList(rec.Given)
	case actTakeGuards:
		la.Action = ActionTakeGuards
		la.Taken = cardList(rec.Taken)
	case actSell:
		la.Action = ActionSell
		la.Good = a.Good.String()
		la.Count = a.Count
		for _, v := range rec.Tokens {
			la.Tokens = append(la.Tokens, int(v))
		}
		if rec.Tier >= 0 {
			la.BonusTier = tierNames[rec.Tier]
		}
	}
	return la
}

// resolveRound scores the finished round (section 7), awards the Respect
// Seal and either ends the match (section 8) or deals the next round. It
// returns the player who moves next.
func resolveRound(w *wireState, t *table, reason string) string {
	s, yard := t.scores()
	winner, decidedBy := roundWinner(s)

	summary := wireRound{
		Round:     w.Round,
		DecidedBy: decidedBy,
		Reason:    reason,
		Scores:    map[string]wireScore{},
		Earned:    map[string]wireEarned{},
	}
	if yard >= 0 {
		summary.YardControlHolder = w.Players[yard]
	}
	for p, id := range w.Players {
		summary.Scores[id] = wireScore(s[p])
		summary.Earned[id] = earnedToWire(t, p, true)
	}
	if winner >= 0 {
		summary.WinnerID = w.Players[winner]
		w.Seals[summary.WinnerID]++
	}
	summary.Seals = map[string]int{w.Players[0]: w.Seals[w.Players[0]], w.Players[1]: w.Seals[w.Players[1]]}
	w.Rounds = append(w.Rounds, summary)
	w.LastRound = &summary

	if winner >= 0 && w.Seals[summary.WinnerID] >= w.SealsToWin {
		w.Phase = phaseGameOver
		w.WinnerID = summary.WinnerID
		return summary.WinnerID
	}
	if winner < 0 && w.Mode == ModeQuick {
		// A Quick Match that stays tied after both tie-breakers is a draw.
		w.Phase = phaseGameOver
		return w.Players[0]
	}

	// The loser of the round starts the next one (section 3 step 9). After
	// a full tie there is no loser, so the start alternates.
	starter := 1 - winner
	if winner < 0 {
		starter = 1 - seatOf(w.Players, w.RoundStarter)
	}
	w.Round++
	startRound(w, starter)
	return w.Players[starter]
}

// IsOver reports the match result once a player holds enough Respect Seals,
// a Quick Match ended tied, or a player forfeited on timeout.
func (g *CentralYard) IsOver(state engine.GameState) (bool, engine.Result) {
	phase, _ := state.Data["phase"].(string)
	if phase != phaseGameOver {
		return false, engine.Result{}
	}
	winner, _ := state.Data["winner_id"].(string)
	if winner == "" {
		return true, engine.Result{Status: engine.ResultDraw}
	}
	pid := engine.PlayerID(winner)
	return true, engine.Result{Status: engine.ResultWin, WinnerID: &pid}
}

// TimeoutMove implements engine.TurnTimeoutHandler. lose_turn passes the
// turn without acting; lose_game forfeits the match. Any other penalty is
// treated as lose_turn.
func (g *CentralYard) TimeoutMove(penalty string) map[string]any {
	if penalty != penaltyLoseGame {
		penalty = penaltyLoseTurn
	}
	return map[string]any{"action": ActionTimeout, "penalty": penalty}
}

// ---------------------------------------------------------------------------
// FilterState
// ---------------------------------------------------------------------------

// FilterState hides what section 1 says a player cannot see: the opponent's
// hand (the count stays), the Supply Deck order (the count stays) and the
// values of Bonus Tokens, both in the stacks and earned ones, until the
// round is revealed. Spectators (playerID == "") see no hand at all. The
// shuffle seed is always removed because it would reveal every deal.
func (g *CentralYard) FilterState(state engine.GameState, playerID engine.PlayerID) engine.GameState {
	w, err := decodeWire(state.Data)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{}}
	}
	if w.Hands == nil {
		w.Hands = map[string][]string{}
	}
	if w.Earned == nil {
		w.Earned = map[string]wireEarned{}
	}
	for _, id := range w.Players {
		if id != string(playerID) {
			w.Hands[id] = []string{}
		}
	}
	w.Deck = []string{}
	w.GameSeed = 0
	for tier := range w.BonusStacks {
		w.BonusStacks[tier] = []int{}
	}
	if w.Phase != phaseGameOver {
		for id, e := range w.Earned {
			for i := range e.Bonus {
				e.Bonus[i].Value = nil
			}
			w.Earned[id] = e
		}
	}
	data := encodeWire(&w)
	delete(data, "game_seed")
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
}

// ---------------------------------------------------------------------------
// Payload parsing
// ---------------------------------------------------------------------------

// parseAction turns a move payload into an action. Payload shapes:
//
//	{"action":"take_good","slot":3}
//	{"action":"exchange","take_slots":[0,4],"give":["UTIL_GUARD","GOOD_TEA"]}
//	{"action":"take_guards"}
//	{"action":"sell","good":"GOOD_TEA","count":3}
//	{"action":"timeout","penalty":"lose_turn"}
func parseAction(payload map[string]any) (action, error) {
	kind, _ := payload["action"].(string)
	switch kind {
	case ActionTakeGood:
		slot, ok := toInt(payload["slot"])
		if !ok {
			return action{}, errors.New("take_good requires an integer 'slot'")
		}
		return action{Kind: actTakeGood, Slot: slot}, nil

	case ActionExchange:
		rawSlots, _ := payload["take_slots"].([]any)
		slots := make([]int, 0, len(rawSlots))
		for _, v := range rawSlots {
			n, ok := toInt(v)
			if !ok {
				return action{}, errors.New("take_slots must be integers")
			}
			slots = append(slots, n)
		}
		if ints, ok := payload["take_slots"].([]int); ok {
			slots = append(slots, ints...)
		}
		give, err := toCards(payload["give"])
		if err != nil {
			return action{}, err
		}
		return action{Kind: actExchange, TakeSlots: slots, Give: give}, nil

	case ActionTakeGuards:
		return action{Kind: actTakeGuards}, nil

	case ActionSell:
		name, _ := payload["good"].(string)
		c, ok := parseCard(name)
		if !ok {
			return action{}, fmt.Errorf("unknown good %q", name)
		}
		count, ok := toInt(payload["count"])
		if !ok {
			return action{}, errors.New("sell requires an integer 'count'")
		}
		return action{Kind: actSell, Good: c, Count: count}, nil

	case ActionTimeout:
		penalty, _ := payload["penalty"].(string)
		if penalty != penaltyLoseGame {
			penalty = penaltyLoseTurn
		}
		return action{Kind: actTimeout, Penalty: penalty}, nil
	}
	return action{}, fmt.Errorf("unknown action %q", kind)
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
				return nil, errors.New("give must be a list of card names")
			}
			names = append(names, s)
		}
	case nil:
	default:
		return nil, errors.New("give must be a list of card names")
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
