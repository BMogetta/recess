package mcts

import (
	"math"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// node is a single node in the IS-MCTS tree.
//
// One tree is shared by every determinization, so a node's children are the
// moves seen from it in any sampled world. Which of them are legal depends on
// the world: an opponent's moves depend on its sampled hand. Selection only
// considers the children legal in the current world, and avail counts how
// often a child was legal when its parent was visited, so UCB1 measures exploration
// against the times the move could actually have been picked (Cowling,
// Powley and Whitehouse, "Information Set Monte Carlo Tree Search", 2012).
//
// wins stores cumulative score from playerID's perspective: the same playerID
// that is passed to Search and threaded through backpropagate. Each node
// accumulates wins for the player who made node.move when that player is
// playerID, and 1-score otherwise.
type node struct {
	move   bot.BotMove     // move that led to this node; zero value for root
	player engine.PlayerID // player who made node.move

	parent   *node
	children []*node
	byKey    map[childKey]*node

	visits int
	avail  int     // times this node was available for selection at its parent
	wins   float64 // cumulative score from playerID's perspective
}

// childKey identifies a child by who moves and what. Who acts next can depend
// on the sampled world (in Root Access, whether a player is still in the
// round depends on the hands), and two players can make moves with the same
// payload; keying by move alone would merge their statistics.
type childKey struct {
	player engine.PlayerID
	move   bot.BotMove
}

// newNode allocates a node. A new child starts available once: it was a
// candidate in the world that created it.
func newNode(parent *node, move bot.BotMove, player engine.PlayerID) *node {
	return &node{move: move, player: player, parent: parent, avail: 1}
}

// UCB1 returns the Upper Confidence Bound score for this node.
// Unvisited nodes return +Inf so they are always selected first.
// explorationC is the exploration constant (√2 ≈ 1.41 is canonical).
func (n *node) UCB1(explorationC float64) float64 {
	if n.visits == 0 {
		return math.Inf(1)
	}
	exploitation := n.wins / float64(n.visits)
	exploration := explorationC * math.Sqrt(math.Log(float64(n.avail))/float64(n.visits))
	return exploitation + exploration
}

// child returns the child reached when player makes move, or nil.
func (n *node) child(player engine.PlayerID, move bot.BotMove) *node {
	return n.byKey[childKey{player, move}]
}

// untried returns player's legal moves that have no child yet.
func (n *node) untried(player engine.PlayerID, legal []bot.BotMove) []bot.BotMove {
	var out []bot.BotMove
	for _, m := range legal {
		if n.child(player, m) == nil {
			out = append(out, m)
		}
	}
	return out
}

// markAvailable counts every existing child legal in this world as available
// for selection, whether this iteration selects among them or expands a new
// move instead.
func (n *node) markAvailable(player engine.PlayerID, legal []bot.BotMove) {
	for _, m := range legal {
		if c := n.child(player, m); c != nil {
			c.avail++
		}
	}
}

// selectChild returns the child legal in this world with the highest UCB1.
// Callers mark availability first. Returns nil if no child is legal.
func (n *node) selectChild(player engine.PlayerID, legal []bot.BotMove, explorationC float64) *node {
	var best *node
	bestScore := math.Inf(-1)
	for _, m := range legal {
		c := n.child(player, m)
		if c == nil {
			continue
		}
		if s := c.UCB1(explorationC); best == nil || s > bestScore {
			best, bestScore = c, s
		}
	}
	return best
}

// mostVisited returns the child with the highest visit count among player's
// moves in legal. Used for final move selection. Returns nil if none.
func (n *node) mostVisited(player engine.PlayerID, legal []bot.BotMove) *node {
	var best *node
	for _, m := range legal {
		if c := n.child(player, m); c != nil && (best == nil || c.visits > best.visits) {
			best = c
		}
	}
	return best
}

// expand creates a child for move, attaches it to n, and returns it.
//
// childPlayer is the player who acted to reach the child
// (adapter.CurrentPlayer of the state BEFORE the move was applied).
func (n *node) expand(move bot.BotMove, childPlayer engine.PlayerID) *node {
	child := newNode(n, move, childPlayer)
	n.children = append(n.children, child)
	if n.byKey == nil {
		n.byKey = make(map[childKey]*node)
	}
	n.byKey[childKey{childPlayer, move}] = child
	return child
}

// backpropagate walks from this node to the root, incrementing visit counts
// and accumulating the score from playerID's perspective.
//
// score is the result for playerID (1.0 win, 0.0 loss, 0.5 draw).
// Each node accumulates wins when its player matches playerID, and 1-score
// otherwise, so UCB1 at every level reflects the correct player's interest.
func (n *node) backpropagate(score float64, playerID engine.PlayerID) {
	for current := n; current != nil; current = current.parent {
		current.visits++
		if current.player == playerID {
			current.wins += score
		} else {
			current.wins += 1.0 - score
		}
	}
}
