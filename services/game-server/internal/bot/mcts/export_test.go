// export_test.go exposes unexported node internals for white-box unit tests.
// This file is compiled only during `go test`.
package mcts

import (
	"math"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// TestNode wraps the internal node type so node_test.go can construct and
// inspect nodes without exporting node itself.
type TestNode struct {
	n *node
}

// NewTestNode creates a root TestNode.
func NewTestNode() *TestNode {
	return &TestNode{n: newNode(nil, "", "")}
}

// NewTestChild creates a child TestNode attached to parent.
func (tn *TestNode) NewTestChild(move bot.BotMove, player engine.PlayerID) *TestNode {
	return &TestNode{n: tn.n.expand(move, player)}
}

// SelectChild marks availability and calls the internal selectChild, as the
// search does; nil when no child is legal.
func (tn *TestNode) SelectChild(player engine.PlayerID, legal []bot.BotMove, explorationC float64) *TestNode {
	tn.n.markAvailable(player, legal)
	if c := tn.n.selectChild(player, legal, explorationC); c != nil {
		return &TestNode{n: c}
	}
	return nil
}

// MostVisited calls the internal mostVisited; nil when no child is legal.
func (tn *TestNode) MostVisited(player engine.PlayerID, legal []bot.BotMove) *TestNode {
	if c := tn.n.mostVisited(player, legal); c != nil {
		return &TestNode{n: c}
	}
	return nil
}

// Untried calls the internal untried.
func (tn *TestNode) Untried(player engine.PlayerID, legal []bot.BotMove) []bot.BotMove {
	return tn.n.untried(player, legal)
}

// Move returns the move that led to this node.
func (tn *TestNode) Move() bot.BotMove { return tn.n.move }

// Avail returns how often the node was available for selection.
func (tn *TestNode) Avail() int { return tn.n.avail }

// SetAvail sets the availability count.
func (tn *TestNode) SetAvail(a int) { tn.n.avail = a }

// Backpropagate calls the internal backpropagate method.
func (tn *TestNode) Backpropagate(score float64, playerID engine.PlayerID) {
	tn.n.backpropagate(score, playerID)
}

// Visits returns the node's visit count.
func (tn *TestNode) Visits() int { return tn.n.visits }

// Wins returns the node's cumulative win score.
func (tn *TestNode) Wins() float64 { return tn.n.wins }

// UCB1 exposes the UCB1 calculation.
func (tn *TestNode) UCB1(explorationC float64) float64 { return tn.n.UCB1(explorationC) }

// SetVisits and SetWins allow tests to set up specific scenarios.
func (tn *TestNode) SetVisits(v int)   { tn.n.visits = v }
func (tn *TestNode) SetWins(w float64) { tn.n.wins = w }

// PosInf returns positive infinity, used in UCB1 assertions.
func PosInf() float64 { return math.Inf(1) }
