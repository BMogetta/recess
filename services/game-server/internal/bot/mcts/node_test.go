package mcts_test

import (
	"math"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

const testPlayerID engine.PlayerID = "player-a"
const otherPlayerID engine.PlayerID = "player-b"

// TestNode_UCB1_Unvisited asserts that an unvisited node returns +Inf.
func TestNode_UCB1_Unvisited(t *testing.T) {
	root := mcts.NewTestNode()
	root.SetVisits(10)

	child := root.NewTestChild(`{"take":1}`, testPlayerID)

	got := child.UCB1(1.41)
	if !math.IsInf(got, 1) {
		t.Errorf("expected +Inf for unvisited node, got %v", got)
	}
}

// TestNode_UCB1_PureExploitation asserts exploitation term with explorationC=0.
func TestNode_UCB1_PureExploitation(t *testing.T) {
	root := mcts.NewTestNode()
	root.SetVisits(10)

	child := root.NewTestChild(`{"take":1}`, testPlayerID)
	child.SetVisits(5)
	child.SetWins(4)

	got := child.UCB1(0)
	want := 0.8 // 4/5
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("UCB1 = %.6f, want %.6f", got, want)
	}
}

// TestNode_UCB1_Standard asserts the full UCB1 formula with a non-zero C.
func TestNode_UCB1_Standard(t *testing.T) {
	root := mcts.NewTestNode()
	root.SetVisits(10)

	child := root.NewTestChild(`{"take":1}`, testPlayerID)
	child.SetVisits(2)
	child.SetWins(1)
	child.SetAvail(10)

	// The exploration term counts the times the move was available, not the
	// parent's visits (IS-MCTS: a move is not legal in every world).
	// exploitation = 1/2 = 0.5
	// exploration  = 1.41 * sqrt(ln(10)/2) = 1.41 * sqrt(1.1513) = 1.41 * 1.0730 ≈ 1.5130
	// total ≈ 2.013
	got := child.UCB1(1.41)
	want := 0.5 + 1.41*math.Sqrt(math.Log(10)/2)
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("UCB1 = %.6f, want %.6f", got, want)
	}
}

// TestNode_Backpropagate_WinForPlayerID asserts that a win for playerID
// accumulates correctly at each node based on which player owns the node.
//
// Tree: root ("") → child (playerA) → grandchild (playerB)
// Backpropagate score=1.0 (playerA wins) with playerID=playerA.
//
// Expected:
//
//	grandchild (playerB): wins += 1-1.0 = 0.0
//	child      (playerA): wins += 1.0
//	root       ("")     : wins += 1-1.0 = 0.0  (root player is "" ≠ playerA)
func TestNode_Backpropagate_WinForPlayerID(t *testing.T) {
	root := mcts.NewTestNode()
	child := root.NewTestChild(`{"take":1}`, testPlayerID)
	grandchild := child.NewTestChild(`{"take":1}`, otherPlayerID)

	grandchild.Backpropagate(1.0, testPlayerID)

	assertNode(t, "grandchild", grandchild, 1, 0.0)
	assertNode(t, "child", child, 1, 1.0)
	assertNode(t, "root", root, 1, 0.0)
}

// TestNode_Backpropagate_LossForPlayerID asserts a loss propagates correctly.
//
// Tree: root ("") → child (playerA) → grandchild (playerB)
// Backpropagate score=0.0 (playerA loses) with playerID=playerA.
//
// Expected:
//
//	grandchild (playerB): wins += 1-0.0 = 1.0
//	child      (playerA): wins += 0.0
//	root       ("")     : wins += 1-0.0 = 1.0
func TestNode_Backpropagate_LossForPlayerID(t *testing.T) {
	root := mcts.NewTestNode()
	child := root.NewTestChild(`{"take":1}`, testPlayerID)
	grandchild := child.NewTestChild(`{"take":1}`, otherPlayerID)

	grandchild.Backpropagate(0.0, testPlayerID)

	assertNode(t, "grandchild", grandchild, 1, 1.0)
	assertNode(t, "child", child, 1, 0.0)
	assertNode(t, "root", root, 1, 1.0)
}

// TestNode_Backpropagate_MultipleUpdates asserts accumulation over multiple
// backpropagations.
func TestNode_Backpropagate_MultipleUpdates(t *testing.T) {
	root := mcts.NewTestNode()
	child := root.NewTestChild(`{"take":1}`, testPlayerID)

	child.Backpropagate(1.0, testPlayerID) // child wins+=1.0, root wins+=0.0
	child.Backpropagate(0.0, testPlayerID) // child wins+=0.0, root wins+=1.0
	child.Backpropagate(0.5, testPlayerID) // child wins+=0.5, root wins+=0.5

	assertNode(t, "child", child, 3, 1.5)
	assertNode(t, "root", root, 3, 1.5)
}

// Selection must ignore children whose move is illegal in the current world,
// and count availability only for the legal ones.
func TestNode_SelectChild_OnlyLegalChildren(t *testing.T) {
	root := mcts.NewTestNode()
	a := root.NewTestChild(`{"take":1}`, testPlayerID)
	b := root.NewTestChild(`{"take":2}`, testPlayerID)
	a.SetVisits(10)
	a.SetWins(10) // far better, but illegal in this world
	b.SetVisits(10)
	b.SetWins(1)

	got := root.SelectChild(testPlayerID, []bot.BotMove{`{"take":2}`, `{"take":3}`}, 1.41)
	if got == nil || got.Move() != `{"take":2}` {
		t.Fatalf("SelectChild picked %v, want the only legal child", got)
	}
	if a.Avail() != 1 || b.Avail() != 2 {
		t.Errorf("avail a=%d b=%d, want 1 and 2", a.Avail(), b.Avail())
	}
	if root.SelectChild(testPlayerID, []bot.BotMove{`{"take":3}`}, 1.41) != nil {
		t.Error("SelectChild returned a child although none is legal")
	}
	if u := root.Untried(testPlayerID, []bot.BotMove{`{"take":1}`, `{"take":3}`}); len(u) != 1 || u[0] != `{"take":3}` {
		t.Errorf("Untried = %v, want [take 3]", u)
	}
	if mv := root.MostVisited(testPlayerID, []bot.BotMove{`{"take":2}`}); mv == nil || mv.Move() != `{"take":2}` {
		t.Errorf("MostVisited = %v, want the legal child", mv)
	}
}

// The same move by two different players is two children: who acts next can
// depend on the sampled world, and merging them would credit one player's
// results to the other.
func TestNode_ChildrenAreKeyedByPlayerAndMove(t *testing.T) {
	root := mcts.NewTestNode()
	a := root.NewTestChild(`{"card":"ping"}`, testPlayerID)
	b := root.NewTestChild(`{"card":"ping"}`, otherPlayerID)
	a.SetVisits(3)
	b.SetVisits(7)

	legal := []bot.BotMove{`{"card":"ping"}`}
	if got := root.MostVisited(testPlayerID, legal); got == nil || got.Visits() != 3 {
		t.Errorf("player A's child: got %v", got)
	}
	if got := root.MostVisited(otherPlayerID, legal); got == nil || got.Visits() != 7 {
		t.Errorf("player B's child: got %v", got)
	}
	if u := root.Untried("player-c", legal); len(u) != 1 {
		t.Errorf("a third player's move must be untried, got %v", u)
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func assertNode(t *testing.T, name string, n *mcts.TestNode, wantVisits int, wantWins float64) {
	t.Helper()
	if n.Visits() != wantVisits {
		t.Errorf("%s: visits = %d, want %d", name, n.Visits(), wantVisits)
	}
	if math.Abs(n.Wins()-wantWins) > 1e-9 {
		t.Errorf("%s: wins = %.6f, want %.6f", name, n.Wins(), wantWins)
	}
}
