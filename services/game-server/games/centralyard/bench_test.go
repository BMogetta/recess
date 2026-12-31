package centralyard

import (
	"maps"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

func TestCountMove(t *testing.T) {
	for _, c := range []struct {
		payload map[string]any
		turns   any
		mover   map[string]float64
		all     map[string]float64
	}{
		{map[string]any{"action": "sell", "good": "GOOD_TEA", "count": 3.0}, 4.0, map[string]float64{"sales": 1, "sold": 3}, nil},
		{map[string]any{"action": "exchange", "take_slots": []any{0.0}, "give": []any{"GOOD_TEA"}}, 0, map[string]float64{"exchanges": 1}, map[string]float64{"rounds": 1}},
		{map[string]any{"action": "take_guards"}, 0.0, map[string]float64{"take_guards": 1}, map[string]float64{"rounds": 1}},
		{map[string]any{"action": "take_good", "slot": 2.0}, 7, map[string]float64{}, nil},
	} {
		ev := arena.MoveEvent{
			Before: engine.GameState{Data: map[string]any{"round_turns": c.turns}},
			Move:   engine.Move{Payload: c.payload},
		}
		got := countMove(ev)
		if !maps.Equal(got.Mover, c.mover) || !maps.Equal(got.All, c.all) {
			t.Errorf("%v at round_turns %v: got %v / %v, want %v / %v", c.payload, c.turns, got.Mover, got.All, c.mover, c.all)
		}
	}
}
