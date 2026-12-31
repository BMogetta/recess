// Package simgame is a test-only game with simultaneous phases
// (engine.SimultaneousGame). It is never registered in the game registry.
//
// Each round every active player picks a number from 1 to 3 at the same
// time; the picks are added to their scores once all are in. With Roll set,
// each round first has a turn-based roll by the roller, as in a roll-and-write
// game where the active player rolls and everyone uses the roll. After
// Rounds rounds the highest score wins (a tie is a draw), and a game left
// with one player ends with that player winning.
package simgame

import (
	"errors"
	"fmt"
	"slices"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// ID is the game id sessions of this game use.
const ID = "simgame"

// Game implements engine.Game, engine.SimultaneousGame, engine.Withdrawer,
// engine.StateFilter and engine.TurnTimeoutHandler.
type Game struct {
	// Rounds is the number of rounds; 2 when zero.
	Rounds int
	// Roll adds a turn-based roll by the roller before each phase.
	Roll bool
}

var (
	_ engine.Game               = Game{}
	_ engine.SimultaneousGame   = Game{}
	_ engine.Withdrawer         = Game{}
	_ engine.StateFilter        = Game{}
	_ engine.TurnTimeoutHandler = Game{}
)

func (g Game) rounds() int {
	if g.Rounds <= 0 {
		return 2
	}
	return g.Rounds
}

func (Game) ID() string      { return ID }
func (Game) Name() string    { return "Simultaneous test game" }
func (Game) MinPlayers() int { return 2 }
func (Game) MaxPlayers() int { return 4 }

func (g Game) Init(players []engine.Player) (engine.GameState, error) {
	if len(players) < 2 {
		return engine.GameState{}, errors.New("simgame: needs two players")
	}
	ids := make([]any, len(players))
	scores := map[string]any{}
	for i, p := range players {
		ids[i] = string(p.ID)
		scores[string(p.ID)] = float64(0)
	}
	data := map[string]any{
		"players": ids,
		"scores":  scores,
		"choices": map[string]any{},
		"applied": []any{},
		"round":   float64(0),
		"phase":   !g.Roll,
		"roller":  string(players[0].ID),
	}
	current := engine.PlayerID("")
	if g.Roll {
		current = players[0].ID
	}
	return engine.GameState{CurrentPlayerID: current, Data: data}, nil
}

// Players returns the active players of state, in seat order.
func Players(state engine.GameState) []engine.PlayerID {
	raw, _ := state.Data["players"].([]any)
	out := make([]engine.PlayerID, 0, len(raw))
	for _, p := range raw {
		if s, ok := p.(string); ok {
			out = append(out, engine.PlayerID(s))
		}
	}
	return out
}

// Applied returns the players whose picks were applied, in apply order.
func Applied(state engine.GameState) []engine.PlayerID {
	raw, _ := state.Data["applied"].([]any)
	out := make([]engine.PlayerID, 0, len(raw))
	for _, p := range raw {
		if s, ok := p.(string); ok {
			out = append(out, engine.PlayerID(s))
		}
	}
	return out
}

// Score returns player's score in state.
func Score(state engine.GameState, player engine.PlayerID) float64 {
	scores, _ := state.Data["scores"].(map[string]any)
	return num(scores[string(player)])
}

// Round returns the number of rounds played.
func Round(state engine.GameState) int { return int(num(state.Data["round"])) }

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	}
	return 0
}

func inPhase(state engine.GameState) bool {
	phase, _ := state.Data["phase"].(bool)
	return phase
}

func (g Game) ValidateMove(state engine.GameState, move engine.Move) error {
	if !inPhase(state) {
		if roll, _ := move.Payload["roll"].(bool); !roll || len(move.Payload) != 1 {
			return errors.New("simgame: expected a roll")
		}
		return nil
	}
	if !slices.Contains(Players(state), move.PlayerID) {
		return errors.New("simgame: not in the phase")
	}
	choices, _ := state.Data["choices"].(map[string]any)
	if _, done := choices[string(move.PlayerID)]; done {
		return errors.New("simgame: already picked")
	}
	for k, v := range move.Payload {
		switch k {
		case "pick":
			p := num(v)
			if p < 1 || p > 3 || p != float64(int(p)) {
				return fmt.Errorf("simgame: pick %v out of range", v)
			}
		case "note":
			if _, ok := v.(string); !ok {
				return errors.New("simgame: note must be a string")
			}
		default:
			return fmt.Errorf("simgame: unknown field %q", k)
		}
	}
	if _, ok := move.Payload["pick"]; !ok {
		return errors.New("simgame: missing pick")
	}
	return nil
}

func (g Game) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	data := engine.DeepCopyData(state.Data)
	next := engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
	if !inPhase(state) {
		data["phase"] = true
		data["dice"] = num(data["round"]) + 1
		next.CurrentPlayerID = ""
		return next, nil
	}
	choices, _ := data["choices"].(map[string]any)
	if choices == nil {
		choices = map[string]any{}
	}
	choices[string(move.PlayerID)] = num(move.Payload["pick"])
	data["choices"] = choices
	applied, _ := data["applied"].([]any)
	data["applied"] = append(applied, string(move.PlayerID))

	players := Players(next)
	for _, p := range players {
		if _, ok := choices[string(p)]; !ok {
			return next, nil
		}
	}
	g.resolve(&next, players, choices)
	return next, nil
}

// resolve scores a complete phase and moves to the next round.
func (g Game) resolve(state *engine.GameState, players []engine.PlayerID, choices map[string]any) {
	data := state.Data
	scores, _ := data["scores"].(map[string]any)
	for _, p := range players {
		scores[string(p)] = num(scores[string(p)]) + num(choices[string(p)])
	}
	data["choices"] = map[string]any{}
	round := num(data["round"]) + 1
	data["round"] = round
	if int(round) >= g.rounds() {
		data["phase"] = false
		state.CurrentPlayerID = ""
		return
	}
	if !g.Roll {
		return
	}
	data["phase"] = false
	roller := nextAfter(players, engine.PlayerID(fmt.Sprint(data["roller"])))
	data["roller"] = string(roller)
	state.CurrentPlayerID = roller
}

func nextAfter(players []engine.PlayerID, p engine.PlayerID) engine.PlayerID {
	i := slices.Index(players, p)
	return players[(i+1)%len(players)]
}

func (g Game) IsOver(state engine.GameState) (bool, engine.Result) {
	players := Players(state)
	if len(players) == 1 {
		w := players[0]
		return true, engine.Result{Status: engine.ResultWin, WinnerID: &w}
	}
	if Round(state) < g.rounds() {
		return false, engine.Result{}
	}
	var best []engine.PlayerID
	top := -1.0
	for _, p := range players {
		switch s := Score(state, p); {
		case s > top:
			top, best = s, []engine.PlayerID{p}
		case s == top:
			best = append(best, p)
		}
	}
	if len(best) != 1 {
		return true, engine.Result{Status: engine.ResultDraw}
	}
	return true, engine.Result{Status: engine.ResultWin, WinnerID: &best[0]}
}

func (g Game) SimultaneousPlayers(state engine.GameState) []engine.PlayerID {
	if !inPhase(state) || len(Players(state)) < 2 {
		return nil
	}
	return Players(state)
}

func (Game) SimultaneousTimeoutMove(engine.GameState, engine.PlayerID, string) map[string]any {
	return map[string]any{"pick": 1}
}

func (Game) TimeoutMove(string) map[string]any { return map[string]any{"roll": true} }

func (g Game) Withdraw(state engine.GameState, player engine.PlayerID) (engine.GameState, error) {
	players := Players(state)
	i := slices.Index(players, player)
	if i < 0 {
		return state, errors.New("simgame: player not in the game")
	}
	data := engine.DeepCopyData(state.Data)
	next := engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: data}
	rest := slices.Delete(slices.Clone(players), i, i+1)
	ids := make([]any, len(rest))
	for j, p := range rest {
		ids[j] = string(p)
	}
	data["players"] = ids
	choices, _ := data["choices"].(map[string]any)
	delete(choices, string(player))
	if len(rest) < 2 {
		data["phase"] = false
		next.CurrentPlayerID = ""
		return next, nil
	}
	if fmt.Sprint(data["roller"]) == string(player) {
		roller := players[(i+1)%len(players)]
		data["roller"] = string(roller)
		if !inPhase(state) {
			next.CurrentPlayerID = roller
		}
	}
	return next, nil
}

// FilterState hides nothing: the game has no hidden information. It is
// implemented so broadcasts take the per-viewer path.
func (Game) FilterState(state engine.GameState, _ engine.PlayerID) engine.GameState {
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: engine.DeepCopyData(state.Data)}
}

// Adapter is a bot for the game: it picks Pick in a phase and rolls
// otherwise. It implements bot.Decider, so no search runs.
type Adapter struct{ Pick int }

var (
	_ bot.BotAdapter = Adapter{}
	_ bot.Decider    = Adapter{}
)

func (a Adapter) move(s bot.BotGameState) bot.BotMove {
	if inPhase(s.EngineState()) {
		pick := a.Pick
		if pick == 0 {
			pick = 2
		}
		m, _ := bot.MoveFromPayload(map[string]any{"pick": pick})
		return m
	}
	m, _ := bot.MoveFromPayload(map[string]any{"roll": true})
	return m
}

func (a Adapter) Decide(s bot.BotGameState, _ engine.PlayerID) (bot.BotMove, error) {
	return a.move(s), nil
}
func (a Adapter) ValidMoves(s bot.BotGameState) []bot.BotMove { return []bot.BotMove{a.move(s)} }
func (Adapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	return s.Clone()
}

// IsTerminal is true only once a single player is left: the runtime never
// fires a bot on a finished session, so the round count does not matter.
func (Adapter) IsTerminal(s bot.BotGameState) bool {
	return len(Players(s.EngineState())) < 2
}
func (Adapter) Result(bot.BotGameState, engine.PlayerID) float64 { return 0.5 }
func (Adapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return s.EngineState().CurrentPlayerID
}
func (Adapter) Determinize(s bot.BotGameState, _ engine.PlayerID) bot.BotGameState { return s }
func (Adapter) RolloutPolicy(_ bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	return moves[0]
}
