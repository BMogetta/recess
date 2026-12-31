package bench

import (
	"context"
	"math/rand"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// The anchors are code-stable: they use only the adapter's rules
// (ValidMoves, ApplyMove, IsTerminal, Result, Determinize), never its
// search, heuristics or rollout policy, so a change to IS-MCTS or to an
// adapter's heuristics does not move them. Changing a game's rules or its
// move generation does, which is the point: their ratings over commits show
// when that happened.

// GreedyPlayouts is how many uniform random playouts the greedy anchor runs
// per legal move. Changing it changes the anchor and breaks comparisons with
// earlier runs.
const GreedyPlayouts = 8

// maxPlayoutPlies stops a playout that does not end; it scores as a draw.
const maxPlayoutPlies = 1000

// randomSearch returns a SearchFunc that picks a uniform random legal move.
func randomSearch(rng *rand.Rand) bot.SearchFunc {
	return func(_ context.Context, root bot.BotGameState, _ engine.PlayerID, a bot.BotAdapter, _ bot.BotConfig) (bot.BotMove, error) {
		moves := a.ValidMoves(root)
		if len(moves) == 0 {
			return "", bot.ErrNoMoves
		}
		return moves[rng.Intn(len(moves))], nil
	}
}

// greedySearch returns a SearchFunc that looks one move ahead: each legal
// move is scored by the mean result of GreedyPlayouts uniform random
// playouts from a fresh determinization, and the best scoring move wins
// (the first one on ties, in ValidMoves order).
func greedySearch(rng *rand.Rand) bot.SearchFunc {
	return func(ctx context.Context, root bot.BotGameState, me engine.PlayerID, a bot.BotAdapter, _ bot.BotConfig) (bot.BotMove, error) {
		moves := a.ValidMoves(root)
		if len(moves) == 0 {
			return "", bot.ErrNoMoves
		}
		best, bestScore := moves[0], -1.0
		for _, m := range moves {
			if ctx.Err() != nil {
				break
			}
			total := 0.0
			for range GreedyPlayouts {
				world := a.Determinize(root.Clone(), me)
				if !contains(a.ValidMoves(world), m) {
					// The move needs hidden information this world denies;
					// count the playout as a loss.
					continue
				}
				total += playout(a.ApplyMove(world, m), a, me, rng)
			}
			if score := total / GreedyPlayouts; score > bestScore {
				best, bestScore = m, score
			}
		}
		return best, nil
	}
}

func playout(s bot.BotGameState, a bot.BotAdapter, me engine.PlayerID, rng *rand.Rand) float64 {
	for range maxPlayoutPlies {
		if a.IsTerminal(s) {
			return a.Result(s, me)
		}
		moves := a.ValidMoves(s)
		if len(moves) == 0 {
			return 0.5
		}
		s = a.ApplyMove(s, moves[rng.Intn(len(moves))])
	}
	return 0.5
}

func contains(moves []bot.BotMove, m bot.BotMove) bool {
	for _, x := range moves {
		if x == m {
			return true
		}
	}
	return false
}

// searchOnly hides an adapter's Decider, so BotPlayer.DecideMove runs the
// injected SearchFunc (an anchor) instead of the game's own policy.
type searchOnly struct{ bot.BotAdapter }
