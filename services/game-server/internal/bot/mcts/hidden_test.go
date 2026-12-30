package mcts_test

import (
	"context"
	"math/rand"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// hiddenState is a two-ply game with hidden information: A picks a move,
// then B plays one of the cards in its hidden hand. Which moves B has
// depends on the determinization, as in any card game.
type hiddenState struct {
	turn  int // 0 = A to move, 1 = B to move, 2 = over
	hand  []int
	aMove string
	bCard int
}

func (s *hiddenState) Clone() bot.BotGameState {
	c := *s
	c.hand = slices.Clone(s.hand)
	return &c
}

func (s *hiddenState) EngineState() engine.GameState { return engine.GameState{} }

// hiddenAdapter counts every ApplyMove with a move that is not legal in the
// state it is applied to.
type hiddenAdapter struct {
	illegal atomic.Int64
	worlds  atomic.Int64
}

func (a *hiddenAdapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	hs := s.(*hiddenState)
	switch hs.turn {
	case 0:
		return []bot.BotMove{"x", "y"}
	case 1:
		out := make([]bot.BotMove, 0, len(hs.hand))
		for _, c := range hs.hand {
			out = append(out, bot.BotMove(strconv.Itoa(c)))
		}
		return out
	}
	return nil
}

func (a *hiddenAdapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	if !slices.Contains(a.ValidMoves(s), m) {
		a.illegal.Add(1)
	}
	next := s.Clone().(*hiddenState)
	switch next.turn {
	case 0:
		next.aMove = string(m)
	case 1:
		next.bCard, _ = strconv.Atoi(string(m))
	}
	next.turn++
	return next
}

func (a *hiddenAdapter) IsTerminal(s bot.BotGameState) bool { return s.(*hiddenState).turn >= 2 }

// Result: A wins with "x" against an even card and with "y" against an odd one.
func (a *hiddenAdapter) Result(s bot.BotGameState, p engine.PlayerID) float64 {
	hs := s.(*hiddenState)
	aWins := (hs.aMove == "x") == (hs.bCard%2 == 0)
	if aWins == (p == playerA) {
		return 1
	}
	return 0
}

func (a *hiddenAdapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	if s.(*hiddenState).turn == 0 {
		return playerA
	}
	return playerB
}

// Determinize deals B two random cards from 1..9.
func (a *hiddenAdapter) Determinize(s bot.BotGameState, _ engine.PlayerID) bot.BotGameState {
	a.worlds.Add(1)
	hs := s.Clone().(*hiddenState)
	hs.hand = []int{rand.Intn(9) + 1, rand.Intn(9) + 1}
	return hs
}

func (a *hiddenAdapter) RolloutPolicy(s bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	return mcts.RandomRolloutPolicy(s, moves)
}

// The tree is shared by every determinization, so a child created for B's
// card in one world is usually illegal in the next. Search must never walk
// into such a child.
func TestSearch_NeverAppliesMovesIllegalInTheWorld(t *testing.T) {
	a := &hiddenAdapter{}
	cfg := bot.BotConfig{Iterations: 2000, ExplorationC: 1.41}
	if _, err := mcts.Search(context.Background(), &hiddenState{}, playerA, a, cfg); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if n := a.illegal.Load(); n != 0 {
		t.Fatalf("Search applied %d moves that were illegal in their determinization", n)
	}
}

// Search samples cfg.Determinizations worlds and no more.
func TestSearch_HonoursDeterminizations(t *testing.T) {
	for _, tc := range []struct{ iterations, dets, want int }{
		{200, 7, 7},
		{200, 0, 200}, // zero: a fresh world every iteration
		{5, 50, 5},    // never more worlds than iterations
	} {
		a := &hiddenAdapter{}
		cfg := bot.BotConfig{Iterations: tc.iterations, Determinizations: tc.dets, ExplorationC: 1.41}
		if _, err := mcts.Search(context.Background(), &hiddenState{}, playerA, a, cfg); err != nil {
			t.Fatalf("Search: %v", err)
		}
		if got := int(a.worlds.Load()); got != tc.want {
			t.Errorf("iterations=%d determinizations=%d: sampled %d worlds, want %d", tc.iterations, tc.dets, got, tc.want)
		}
	}
}
