// Package sologame is a test-only game with a solo mode (engine.SoloGame).
// It is never registered in the game registry.
//
// Each round every active player scores 1 to 3 points with one move, in seat
// order, or all at once in a simultaneous phase when Phase is set. After
// Rounds rounds the game ends. At a table (two players or more) the highest
// score wins, a tie is a draw, and a table left with one player ends with
// that player winning. Started with one player it runs solo: it ends with a
// team result, a victory at the maximum score (3 per round) and completed
// otherwise.
package sologame

import (
	"errors"
	"fmt"
	"slices"

	"github.com/recess/game-server/internal/domain/engine"
)

// ID is the game id sessions of this game use.
const ID = "sologame"

// pointsPerRound is the most a player can score in one round.
const pointsPerRound = 3

// Game implements engine.Game, engine.SoloGame, engine.Withdrawer and
// engine.SimultaneousGame (the last only matters with Phase set).
type Game struct {
	// Rounds is the number of rounds; 2 when zero.
	Rounds int
	// Phase plays each round as a simultaneous phase.
	Phase bool
	// ForgetTeam makes a solo run end with a plain win instead of a team
	// result, as a buggy plugin would.
	ForgetTeam bool
}

var (
	_ engine.Game             = Game{}
	_ engine.SoloGame         = Game{}
	_ engine.Withdrawer       = Game{}
	_ engine.SimultaneousGame = Game{}
)

func (g Game) rounds() int {
	if g.Rounds <= 0 {
		return 2
	}
	return g.Rounds
}

// MaxScore is the score of a perfect solo run.
func (g Game) MaxScore() int { return g.rounds() * pointsPerRound }

func (Game) ID() string      { return ID }
func (Game) Name() string    { return "Solo test game" }
func (Game) MinPlayers() int { return 2 }
func (Game) MaxPlayers() int { return 3 }

func (g Game) Init(players []engine.Player) (engine.GameState, error) {
	if len(players) == 0 {
		return engine.GameState{}, errors.New("sologame: no players")
	}
	ids := make([]any, len(players))
	scores := map[string]any{}
	for i, p := range players {
		ids[i] = string(p.ID)
		scores[string(p.ID)] = float64(0)
	}
	state := engine.GameState{Data: map[string]any{
		"players": ids,
		"pending": slices.Clone(ids),
		"scores":  scores,
		"round":   float64(0),
		// Recorded at Init, as engine.SoloGame asks of a game that is also a
		// Withdrawer: a table left with one player is not a solo run.
		"solo": len(players) == 1,
	}}
	g.setCurrent(&state)
	return state, nil
}

// Score returns player's score in state.
func Score(state engine.GameState, player engine.PlayerID) int {
	scores, _ := state.Data["scores"].(map[string]any)
	return int(num(scores[string(player)]))
}

func ids(v any) []engine.PlayerID {
	raw, _ := v.([]any)
	out := make([]engine.PlayerID, 0, len(raw))
	for _, x := range raw {
		if s, ok := x.(string); ok {
			out = append(out, engine.PlayerID(s))
		}
	}
	return out
}

func toAny(players []engine.PlayerID) []any {
	out := make([]any, len(players))
	for i, p := range players {
		out[i] = string(p)
	}
	return out
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

func solo(state engine.GameState) bool {
	s, _ := state.Data["solo"].(bool)
	return s
}

func (g Game) setCurrent(state *engine.GameState) {
	pending := ids(state.Data["pending"])
	state.CurrentPlayerID = ""
	if !g.Phase && len(pending) > 0 {
		state.CurrentPlayerID = pending[0]
	}
}

func (g Game) ValidateMove(state engine.GameState, move engine.Move) error {
	pending := ids(state.Data["pending"])
	if !slices.Contains(pending, move.PlayerID) {
		return errors.New("not your move")
	}
	if !g.Phase && pending[0] != move.PlayerID {
		return errors.New("not your turn")
	}
	if p := num(move.Payload["points"]); p < 1 || p > pointsPerRound {
		return fmt.Errorf("points must be 1 to %d", pointsPerRound)
	}
	return nil
}

func (g Game) ApplyMove(state engine.GameState, move engine.Move) (engine.GameState, error) {
	next := clone(state)
	scores := next.Data["scores"].(map[string]any)
	scores[string(move.PlayerID)] = num(scores[string(move.PlayerID)]) + num(move.Payload["points"])
	pending := ids(next.Data["pending"])
	pending = slices.DeleteFunc(pending, func(p engine.PlayerID) bool { return p == move.PlayerID })
	next.Data["pending"] = toAny(pending)
	g.closeRound(&next)
	return next, nil
}

// closeRound starts the next round once nobody owes a move in this one.
func (g Game) closeRound(state *engine.GameState) {
	if len(ids(state.Data["pending"])) == 0 {
		round := num(state.Data["round"]) + 1
		state.Data["round"] = round
		if int(round) < g.rounds() {
			state.Data["pending"] = toAny(ids(state.Data["players"]))
		}
	}
	g.setCurrent(state)
}

func (g Game) IsOver(state engine.GameState) (bool, engine.Result) {
	players := ids(state.Data["players"])
	if solo(state) {
		if int(num(state.Data["round"])) < g.rounds() {
			return false, engine.Result{}
		}
		score := Score(state, players[0])
		if g.ForgetTeam {
			winner := players[0]
			return true, engine.Result{Status: engine.ResultWin, WinnerID: &winner}
		}
		outcome := engine.TeamCompleted
		if score == g.MaxScore() {
			outcome = engine.TeamVictory
		}
		return true, engine.CooperativeResult(outcome, score, g.MaxScore())
	}
	if len(players) == 1 {
		winner := players[0]
		return true, engine.Result{Status: engine.ResultWin, WinnerID: &winner}
	}
	if int(num(state.Data["round"])) < g.rounds() {
		return false, engine.Result{}
	}
	best, bestScore, tie := players[0], -1, false
	for _, p := range players {
		switch s := Score(state, p); {
		case s > bestScore:
			best, bestScore, tie = p, s, false
		case s == bestScore:
			tie = true
		}
	}
	if tie {
		return true, engine.Result{Status: engine.ResultDraw}
	}
	return true, engine.Result{Status: engine.ResultWin, WinnerID: &best}
}

// SoloAbandonedResult is a defeat at the score reached so far.
func (g Game) SoloAbandonedResult(state engine.GameState) engine.TeamResult {
	players := ids(state.Data["players"])
	score := 0
	if len(players) > 0 {
		score = Score(state, players[0])
	}
	return engine.TeamResult{Outcome: engine.TeamDefeat, Score: score, MaxScore: g.MaxScore()}
}

func (g Game) Withdraw(state engine.GameState, player engine.PlayerID) (engine.GameState, error) {
	players := ids(state.Data["players"])
	if !slices.Contains(players, player) {
		return engine.GameState{}, errors.New("sologame: player not in game")
	}
	next := clone(state)
	drop := func(p engine.PlayerID) bool { return p == player }
	next.Data["players"] = toAny(slices.DeleteFunc(players, drop))
	next.Data["pending"] = toAny(slices.DeleteFunc(ids(next.Data["pending"]), drop))
	g.closeRound(&next)
	return next, nil
}

func (g Game) SimultaneousPlayers(state engine.GameState) []engine.PlayerID {
	if !g.Phase {
		return nil
	}
	return ids(state.Data["pending"])
}

func (Game) SimultaneousTimeoutMove(engine.GameState, engine.PlayerID, string) map[string]any {
	return map[string]any{"points": float64(1)}
}

func clone(state engine.GameState) engine.GameState {
	scores := map[string]any{}
	for k, v := range state.Data["scores"].(map[string]any) {
		scores[k] = v
	}
	return engine.GameState{
		CurrentPlayerID: state.CurrentPlayerID,
		Data: map[string]any{
			"players": slices.Clone(state.Data["players"].([]any)),
			"pending": slices.Clone(state.Data["pending"].([]any)),
			"scores":  scores,
			"round":   state.Data["round"],
			"solo":    state.Data["solo"],
		},
	}
}
