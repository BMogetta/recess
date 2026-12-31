package mcts_test

import (
	"context"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/mcts"
)

// With a pile of 2, taking 1 wins and taking 2 loses at once.
func TestEvaluate_ValuesEveryVisitedRootMove(t *testing.T) {
	cfg := mediumCfg()
	stats, err := mcts.Evaluate(context.Background(), newTakeAwayState(2, playerA), playerA, takeAwayAdapter{}, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 2 {
		t.Fatalf("stats %+v, want both root moves", stats)
	}
	if stats[0].Move != `{"take":1}` || stats[0].Value < 0.99 {
		t.Errorf("best %+v, want take 1 valued as a win", stats[0])
	}
	if stats[1].Value > 0.01 {
		t.Errorf("take 2 valued %v, want a loss", stats[1].Value)
	}
	if stats[0].Visits+stats[1].Visits != cfg.Iterations {
		t.Errorf("visits %d + %d, want %d", stats[0].Visits, stats[1].Visits, cfg.Iterations)
	}
}

func TestEvaluate_RestrictedRootSpendsTheWholeBudget(t *testing.T) {
	cfg := mediumCfg()
	only := []bot.BotMove{`{"take":2}`}
	stats, err := mcts.Evaluate(context.Background(), newTakeAwayState(2, playerA), playerA, takeAwayAdapter{}, cfg, only)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 || stats[0].Move != only[0] || stats[0].Visits != cfg.Iterations || stats[0].Value != 0 {
		t.Fatalf("stats %+v, want only take 2 with every visit and value 0", stats)
	}
}

func TestEvaluate_NoMoves(t *testing.T) {
	if _, err := mcts.Evaluate(context.Background(), newTakeAwayState(0, playerA), playerA, takeAwayAdapter{}, mediumCfg(), nil); err != mcts.ErrNoMoves {
		t.Errorf("got %v, want ErrNoMoves", err)
	}
}
