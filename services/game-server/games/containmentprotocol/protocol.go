// Package containmentprotocol implements Containment Protocol, a cooperative
// card game for 2 to 5 players who cannot see their own hands. The rules
// live in docs/games/containment-protocol.md; section numbers in comments
// refer to that document.
package containmentprotocol

import (
	"errors"
	"fmt"
	"math/rand"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/shared/platform/randutil"
)

func init() {
	games.Register(&Protocol{})
}

const (
	gameID     = "containmentprotocol"
	minPlayers = 2
	maxPlayers = 5
)

// Game modes (section 9), selected by the variant room setting.
const (
	SettingVariant  = "variant"
	VariantBase     = "base"
	VariantAdvanced = "advanced"
)

// Timeout penalties understood by TimeoutMove.
const (
	penaltyLoseTurn = "lose_turn"
	penaltyLoseGame = "lose_game"
)

// Protocol implements engine.Game, engine.CooperativeGame,
// engine.StateFilter, engine.SettingsInitializer, engine.TurnTimeoutHandler
// and engine.LobbySettingsProvider.
type Protocol struct{}

var (
	_ engine.Game                  = (*Protocol)(nil)
	_ engine.CooperativeGame       = (*Protocol)(nil)
	_ engine.StateFilter           = (*Protocol)(nil)
	_ engine.SettingsInitializer   = (*Protocol)(nil)
	_ engine.TurnTimeoutHandler    = (*Protocol)(nil)
	_ engine.LobbySettingsProvider = (*Protocol)(nil)
)

func (g *Protocol) ID() string      { return gameID }
func (g *Protocol) Name() string    { return "Containment Protocol" }
func (g *Protocol) MinPlayers() int { return minPlayers }
func (g *Protocol) MaxPlayers() int { return maxPlayers }

// Init starts a Base Mode game. The lobby calls InitWithSettings instead so
// the room's variant applies.
func (g *Protocol) Init(players []engine.Player) (engine.GameState, error) {
	return g.InitWithSettings(players, nil)
}

// InitWithSettings deals a game in the mode chosen by the variant setting.
// players[0] takes the first turn: the lobby has already resolved
// first_mover_policy, whose default is random (section 3 step 5).
func (g *Protocol) InitWithSettings(players []engine.Player, settings map[string]string) (engine.GameState, error) {
	seed, err := randutil.Intn(1 << 31)
	if err != nil {
		seed = 0
	}
	return newGame(players, settings[SettingVariant], int64(seed))
}

// newGame builds the initial state deterministically from seed.
func newGame(players []engine.Player, variant string, seed int64) (engine.GameState, error) {
	if len(players) < minPlayers || len(players) > maxPlayers {
		return engine.GameState{}, fmt.Errorf("containmentprotocol needs 2 to 5 players, got %d", len(players))
	}
	seen := map[engine.PlayerID]bool{}
	ids := make([]string, len(players))
	for i, p := range players {
		if seen[p.ID] {
			return engine.GameState{}, errors.New("containmentprotocol needs distinct players")
		}
		seen[p.ID] = true
		ids[i] = string(p.ID)
	}
	if variant == "" {
		variant = VariantBase
	}
	colors := 5
	switch variant {
	case VariantBase:
	case VariantAdvanced:
		colors = 6
	default:
		return engine.GameState{}, fmt.Errorf("containmentprotocol: unknown variant %q", variant)
	}
	rng := rand.New(rand.NewSource(seed))
	t := newTable(len(players), colors, newDeck(colors, rng))
	w := wireState{Players: ids, Variant: variant, GameSeed: seed}
	writeTable(&w, t)
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: encodeWire(&w)}, nil
}

// ValidateMove checks that move is a legal action from section 5 for the
// current player.
func (g *Protocol) ValidateMove(state engine.GameState, move engine.Move) error {
	_, t, p, a, err := g.prepare(state, move)
	if err != nil {
		return err
	}
	return t.validate(p, a)
}

// ApplyMove applies a validated move, advances the turn and checks the end
// conditions (sections 4 and 8).
func (g *Protocol) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	w, t, p, a, err := g.prepare(state, move)
	if err != nil {
		return state, err
	}
	if err := t.validate(p, a); err != nil {
		return state, err
	}
	t.apply(p, a)
	writeTable(&w, t)
	return engine.GameState{CurrentPlayerID: engine.PlayerID(w.Players[t.Current]), Data: encodeWire(&w)}, nil
}

// prepare decodes the state and the move payload and checks whose turn it is.
func (g *Protocol) prepare(state engine.GameState, move engine.Move) (wireState, *table, int, action, error) {
	w, err := decodeWire(state.Data)
	if err != nil {
		return w, nil, 0, action{}, err
	}
	if w.Phase != phasePlaying {
		return w, nil, 0, action{}, errors.New("the game is over")
	}
	if move.PlayerID != state.CurrentPlayerID {
		return w, nil, 0, action{}, errors.New("it is not your turn")
	}
	p := seatOf(w.Players, string(move.PlayerID))
	if p < 0 {
		return w, nil, 0, action{}, errors.New("you are not playing this game")
	}
	a, err := parseAction(move.Payload, w.Players)
	if err != nil {
		return w, nil, 0, action{}, err
	}
	if a.Kind == actTimeout && !move.FromTurnTimer {
		return w, nil, 0, action{}, errors.New("timeout moves come only from the turn timer")
	}
	t, err := tableFromWire(&w, string(state.CurrentPlayerID))
	if err != nil {
		return w, nil, 0, action{}, err
	}
	return w, t, p, a, nil
}

// IsOver reports the team result once the game has ended: victory when every
// stack is complete, defeat (score 0) on the 3rd fault or an abandoned game,
// completed with the stack total after the final round.
func (g *Protocol) IsOver(state engine.GameState) (bool, engine.Result) {
	phase, _ := state.Data["phase"].(string)
	if phase != phaseGameOver {
		return false, engine.Result{}
	}
	outcome, _ := state.Data["outcome"].(string)
	score, _ := toInt(state.Data["score"])
	maxScore, _ := toInt(state.Data["max_score"])
	team := engine.TeamCompleted
	switch outcome {
	case outcomeVictory:
		team = engine.TeamVictory
	case outcomeDefeat:
		team = engine.TeamDefeat
	}
	return true, engine.CooperativeResult(team, score, maxScore)
}

// AbandonedResult implements engine.CooperativeGame: a game the platform
// ends early (a surrender or a ready timeout) is a defeat with score 0.
func (g *Protocol) AbandonedResult(state engine.GameState) engine.TeamResult {
	maxScore, ok := toInt(state.Data["max_score"])
	if !ok || maxScore == 0 {
		maxScore = 5 * maxValue
	}
	return engine.TeamResult{Outcome: engine.TeamDefeat, Score: 0, MaxScore: maxScore}
}

// TimeoutMove implements engine.TurnTimeoutHandler. lose_turn makes the
// player take an automatic safe action (see table.timeoutAction); lose_game
// ends the game as a team defeat. Any other penalty is treated as lose_turn.
func (g *Protocol) TimeoutMove(penalty string) map[string]any {
	if penalty != penaltyLoseGame {
		penalty = penaltyLoseTurn
	}
	return map[string]any{"action": ActionTimeout, "penalty": penalty}
}

// FilterState hides what section 1 says a player cannot see: their own hand
// (each card keeps its ID and clue knowledge) and the Module Deck (the count
// stays). Anyone not seated (spectators, playerID == "", and any other
// caller of the session endpoints) sees no card identity until the game is
// over: otherwise a player could read their own hand from a second account.
// Once the game is over every hand is revealed. The shuffle seed is always
// removed because it would reveal every card.
func (g *Protocol) FilterState(state engine.GameState, playerID engine.PlayerID) engine.GameState {
	w, err := decodeWire(state.Data)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{}}
	}
	if w.Phase != phaseGameOver {
		seated := seatOf(w.Players, string(playerID)) >= 0
		for id, hand := range w.Hands {
			if seated && id != string(playerID) {
				continue
			}
			for i := range hand {
				hand[i].Color = ""
				hand[i].Value = 0
			}
		}
	}
	w.Deck = []wireCard{}
	data := encodeWire(&w)
	delete(data, "game_seed")
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
}

// LobbySettings implements engine.LobbySettingsProvider. variant picks
// between the two modes of section 9; InitWithSettings reads it.
func (g *Protocol) LobbySettings() []engine.LobbySetting {
	return append([]engine.LobbySetting{
		{
			Key:         SettingVariant,
			Label:       "Mode",
			Description: "Base uses 5 cable colors (max score 25). Advanced adds the multicolor cables as a 6th system (max score 30).",
			Type:        engine.SettingTypeSelect,
			Default:     VariantBase,
			Options: []engine.SettingOption{
				{Value: VariantBase, Label: "Base (5 systems)"},
				{Value: VariantAdvanced, Label: "Advanced (6 systems, multicolor)"},
			},
		},
	}, engine.DefaultLobbySettings()...)
}

// ---------------------------------------------------------------------------
// Payload parsing
// ---------------------------------------------------------------------------

// parseAction turns a move payload into an action. Payload shapes:
//
//	{"action":"clue","target":"<player id>","color":"RED"}
//	{"action":"clue","target":"<player id>","value":3}
//	{"action":"play","card_id":12}
//	{"action":"discard","card_id":12}
//	{"action":"timeout","penalty":"lose_turn"}
func parseAction(payload map[string]any, players []string) (action, error) {
	kind, _ := payload["action"].(string)
	switch kind {
	case ActionClue:
		target, _ := payload["target"].(string)
		seat := seatOf(players, target)
		if seat < 0 {
			return action{}, errors.New("clue requires a 'target' player in this game")
		}
		colorName, hasColor := payload["color"].(string)
		value, hasValue := toInt(payload["value"])
		if hasColor == hasValue {
			return action{}, errors.New("a clue names either a 'color' or a 'value'")
		}
		if hasValue {
			if value < 1 || value > maxValue {
				return action{}, errors.New("a value clue names a value from 1 to 5")
			}
			return action{Kind: actClue, Target: seat, Color: noColor, Value: int8(value)}, nil
		}
		c, ok := parseColor(colorName)
		if !ok {
			return action{}, fmt.Errorf("unknown color %q", colorName)
		}
		return action{Kind: actClue, Target: seat, Color: c}, nil

	case ActionPlay, ActionDiscard:
		id, ok := toInt(payload["card_id"])
		if !ok {
			return action{}, fmt.Errorf("%s requires an integer 'card_id'", kind)
		}
		a := action{Kind: actPlay, CardID: id}
		if kind == ActionDiscard {
			a.Kind = actDiscard
		}
		return a, nil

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
	case int64:
		return int(n), true
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}
