// Package bot provides an IS-MCTS (Information Set Monte Carlo Tree Search)
// engine for game-playing bots. The engine is game-agnostic — each game
// implements BotAdapter to plug into the search.
package bot

import (
	"github.com/recess/game-server/internal/domain/engine"
)

// BotGameState is a snapshot of a game at a point in time.
// It wraps engine.GameState and adds Clone(), which is required by the MCTS
// engine to branch the state thousands of times without aliasing.
type BotGameState interface {
	// Clone returns a fully independent deep copy of this state.
	// No references (maps, slices, pointers) may be shared between the
	// original and the clone — aliasing causes silent race conditions in
	// parallel MCTS.
	Clone() BotGameState

	// EngineState returns the underlying engine.GameState.
	// Adapters use this to read game-specific fields from Data.
	EngineState() engine.GameState
}

// BotMove is an opaque move identifier.
// It is the JSON-serialized form of the move payload map[string]any,
// making it comparable and usable as a map key.
// Example: `{"card":"guard","target_player_id":"...","guess":"priest"}`
type BotMove string

// BotAdapter is the bridge between the MCTS engine and a specific game.
// Each game must implement this interface to enable bot support.
//
// Contract for Search callers: always check IsTerminal before calling
// Search. Search returns ErrNoMoves if ValidMoves returns empty, but
// the canonical guard is IsTerminal.
type BotAdapter interface {
	// ValidMoves returns all legal moves for the current player in state s.
	// The returned slice must be non-nil and non-empty for non-terminal states.
	ValidMoves(s BotGameState) []BotMove

	// ApplyMove applies move m to state s and returns the resulting new state.
	// Must NOT mutate s — always return a new BotGameState.
	ApplyMove(s BotGameState, m BotMove) BotGameState

	// IsTerminal returns true if the game is over (win, loss, draw, or no
	// legal moves remain).
	IsTerminal(s BotGameState) bool

	// Result returns a score in [0.0, 1.0] for playerID at a terminal state.
	// Canonical values: 1.0 = win, 0.0 = loss, 0.5 = draw.
	// Called only when IsTerminal returns true.
	Result(s BotGameState, playerID engine.PlayerID) float64

	// CurrentPlayer returns the ID of the player whose turn it is.
	CurrentPlayer(s BotGameState) engine.PlayerID

	// Determinize fills in hidden information (e.g. opponent's hand in Love
	// Letter) with a random sample consistent with what observer can legally
	// know. For games with no hidden information (TicTacToe), this is an
	// identity function that returns s unchanged.
	Determinize(s BotGameState, observer engine.PlayerID) BotGameState

	// RolloutPolicy selects a move during a simulation rollout.
	// moves is guaranteed non-empty when called.
	// The default (random) implementation is sufficient for most games;
	// adapters may override this for guided (heuristic) playouts.
	// The Personality field in BotConfig can inform heuristic weight; the
	// final move choice applies style separately (see Styler).
	RolloutPolicy(s BotGameState, moves []BotMove) BotMove
}

// Decider is an optional BotAdapter extension for games whose bot picks its
// move with a direct policy instead of a tree search (for example a
// cooperative game played by conventions). When an adapter implements it,
// BotPlayer.DecideMove calls Decide and skips the search. Decide must only
// use what playerID can see in s.
type Decider interface {
	Decide(s BotGameState, playerID engine.PlayerID) (BotMove, error)
}

// MoveStyle describes how a move plays, for root-level style. Both signals
// are in [0, 1].
type MoveStyle struct {
	// Attack is how much the move acts against an opponent (targets,
	// removes or denies something of theirs) rather than building one's own
	// position.
	Attack float64
	// Risk is how much the move gambles: commits to an uncertain outcome or
	// postpones a sure gain for a larger one. 0 is the safe choice.
	Risk float64
}

// Styler is an optional BotAdapter extension that rates the style of root
// moves. When the bot's StyleMargin is above zero, the final move choice
// uses it to let Aggressiveness and RiskAversion pick among near-best moves
// (see mcts.Search). Adapters without it play no root-level style.
type Styler interface {
	// MoveStyles returns one MoveStyle per move, for the player to move in
	// s. s is the root state the search started from: the full server state
	// for room bots, so MoveStyles must only read what that player may see.
	MoveStyles(s BotGameState, moves []BotMove) []MoveStyle
}

// RandomSource is an optional BotAdapter extension for adapters that own a
// random source (seeded for the benchmark). The final move choice draws
// from it when it samples, so a seeded bot replays identically; without it
// the choice uses the process-wide source.
type RandomSource interface {
	// Float64 returns a uniform value in [0, 1). It must be safe for
	// concurrent use.
	Float64() float64
}
