// Package mcts implements IS-MCTS (Information Set Monte Carlo Tree Search).
// It is game-agnostic: callers provide a bot.BotAdapter for their specific game.
//
// Usage:
//
//	move, err := mcts.Search(ctx, state, playerID, adapter, cfg)
//
// Search stops at cfg.Iterations or when ctx is done, whichever comes first.
// It does not apply cfg.MaxThinkTime itself: bot.BotPlayer.DecideMove wraps
// ctx with that deadline, and direct callers that want a wall-clock limit
// must do the same:
//
//	ctx, cancel := context.WithTimeout(ctx, cfg.MaxThinkTime)
//	defer cancel()
//	move, err := mcts.Search(ctx, state, playerID, adapter, cfg)
package mcts

import (
	"context"
	"math/rand"
	"sort"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// ErrNoMoves is re-exported from bot for callers that import only this package.
// The canonical sentinel lives in bot.ErrNoMoves to avoid an import cycle.
var ErrNoMoves = bot.ErrNoMoves

// Search runs IS-MCTS from root for playerID and returns the best move found.
//
// cfg.Determinizations worlds are sampled up front with adapter.Determinize
// (one per iteration when it is zero or larger than cfg.Iterations), and the
// iterations cycle through them. Per iteration:
//
//  1. Determinize   : take the next sampled world.
//  2. Select        : walk the tree via UCB1 among the children whose move is
//     legal in that world, until a node has a legal move with no child.
//  3. Expand        : add one child for such a move.
//  4. Rollout       : simulate to terminal using adapter.RolloutPolicy.
//  5. Backpropagate : propagate result up the tree from playerID's perspective.
//
// Final move: the root's most visited child among root's legal moves (robust
// child criterion) when cfg.MoveTemperature() and the profile's StyleMargin
// are 0. Otherwise temperature samples among the root moves by value and
// style lets Aggressiveness and RiskAversion pick among near-best moves,
// through the adapter's bot.Styler signals; chooseFinal documents the rule.
// Sampling draws from the adapter's bot.RandomSource when it has one, so a
// seeded bot replays identically. cfg.MoveTemperature() includes the bot's
// tilt (cfg.Tilt), which Search updates first from the robust child's value.
//
// ctx is checked at the top of every iteration.
func Search(
	ctx context.Context,
	root bot.BotGameState,
	playerID engine.PlayerID,
	adapter bot.BotAdapter,
	cfg bot.BotConfig,
) (bot.BotMove, error) {
	rootMoves := adapter.ValidMoves(root)
	if len(rootMoves) == 0 {
		return "", bot.ErrNoMoves
	}
	rootNode := grow(ctx, root, playerID, adapter, cfg, nil)
	move := finalMove(rootNode, root, adapter.CurrentPlayer(root), rootMoves, adapter, cfg)
	if move == "" {
		// Every iteration was cancelled before a single expansion. Fall back
		// to the first legal move rather than returning an error, so the bot
		// never deadlocks a live game.
		return rootMoves[0], nil
	}
	return move, nil
}

// MoveStat is what a search learned about one root move.
type MoveStat struct {
	Move   bot.BotMove
	Visits int
	// Value is the mean result for the searching player over the visits
	// through this move, in [0, 1].
	Value float64
}

// Evaluate runs the same search as Search and returns the statistics of
// every root move it visited, most visited first (ties in ValidMoves
// order). When only is non-empty the root plays exactly those moves, so the
// whole budget goes below them: each gets a value estimate as precise as
// the budget allows, instead of the few visits UCB1 leaves a weak move. The
// caller vouches that they are legal for the root player in every world;
// they need not be among ValidMoves, since an adapter may prune legal moves
// it judges weak. The bot benchmark uses it as its reference evaluator.
func Evaluate(
	ctx context.Context,
	root bot.BotGameState,
	playerID engine.PlayerID,
	adapter bot.BotAdapter,
	cfg bot.BotConfig,
	only []bot.BotMove,
) ([]MoveStat, error) {
	rootMoves := adapter.ValidMoves(root)
	if len(rootMoves) == 0 {
		return nil, bot.ErrNoMoves
	}
	if len(only) > 0 {
		rootMoves = only
	}
	rootNode := grow(ctx, root, playerID, adapter, cfg, only)
	actor := adapter.CurrentPlayer(root)
	var out []MoveStat
	for _, m := range rootMoves {
		if c := rootNode.child(actor, m); c != nil && c.visits > 0 {
			out = append(out, MoveStat{Move: m, Visits: c.visits, Value: c.wins / float64(c.visits)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Visits > out[j].Visits })
	return out, nil
}

// grow runs the search iterations and returns the root of the tree. A
// non-empty rootOnly replaces the root's moves.
func grow(
	ctx context.Context,
	root bot.BotGameState,
	playerID engine.PlayerID,
	adapter bot.BotAdapter,
	cfg bot.BotConfig,
	rootOnly []bot.BotMove,
) *node {
	rootNode := newNode(nil, "", "")
	// Worlds are kept only when they are reused; with Determinizations unset
	// every iteration samples (and drops) its own.
	reuse := cfg.Determinizations > 0 && cfg.Determinizations < cfg.Iterations
	var worlds []bot.BotGameState

	for i := 0; i < cfg.Iterations; i++ {
		if ctx.Err() != nil {
			break
		}

		// 1. Determinize: a fully observable world consistent with what
		//    playerID can legally know. Worlds are sampled lazily so a search
		//    cut short by ctx does not pay for worlds it never uses.
		var det bot.BotGameState
		switch {
		case !reuse:
			det = adapter.Determinize(root.Clone(), playerID)
		case len(worlds) < cfg.Determinizations:
			worlds = append(worlds, adapter.Determinize(root.Clone(), playerID))
			// Adapters must not mutate their input, but a kept world is
			// reused, so the search gets its own copy.
			det = worlds[len(worlds)-1].Clone()
		default:
			det = worlds[i%len(worlds)].Clone()
		}

		// 2 & 3. Select + Expand.
		n, state := selectAndExpand(rootNode, det, adapter, cfg.ExplorationC, rootOnly)

		// 4. Rollout.
		score := rollout(state, adapter, playerID)

		// 5. Backpropagate.
		n.backpropagate(score, playerID)
	}
	return rootNode
}

// selectAndExpand walks the tree from n using UCB1 over the children legal in
// state until it reaches a node with an untried legal move, then expands one.
// Returns the new (or terminal) node and the game state at that node.
func selectAndExpand(
	n *node,
	state bot.BotGameState,
	adapter bot.BotAdapter,
	explorationC float64,
	rootOnly []bot.BotMove,
) (*node, bot.BotGameState) {
	for {
		if adapter.IsTerminal(state) {
			return n, state
		}

		// Guard: a non-terminal state with no legal moves is a dead end.
		var legal []bot.BotMove
		if len(rootOnly) > 0 && n.parent == nil {
			legal = rootOnly
		} else {
			legal = adapter.ValidMoves(state)
		}
		if len(legal) == 0 {
			return n, state
		}

		// The player acting is the current player before the move.
		actingPlayer := adapter.CurrentPlayer(state)
		n.markAvailable(actingPlayer, legal)
		if untried := n.untried(actingPlayer, legal); len(untried) > 0 {
			move := untried[len(untried)-1]
			return n.expand(move, actingPlayer), adapter.ApplyMove(state, move)
		}

		best := n.selectChild(actingPlayer, legal, explorationC)
		state = adapter.ApplyMove(state, best.move)
		n = best
	}
}

// rollout simulates from state to a terminal state using adapter.RolloutPolicy
// and returns the result score for playerID (1.0 win, 0.0 loss, 0.5 draw).
func rollout(
	state bot.BotGameState,
	adapter bot.BotAdapter,
	playerID engine.PlayerID,
) float64 {
	for !adapter.IsTerminal(state) {
		moves := adapter.ValidMoves(state)
		if len(moves) == 0 {
			break
		}
		move := adapter.RolloutPolicy(state, moves)
		state = adapter.ApplyMove(state, move)
	}
	return adapter.Result(state, playerID)
}

// RandomRolloutPolicy is a convenience helper that adapters can delegate to
// when they have no heuristic to apply. It selects a uniformly random move.
func RandomRolloutPolicy(_ bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	return moves[rand.Intn(len(moves))]
}
