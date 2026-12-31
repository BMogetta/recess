package containmentprotocol

import (
	"maps"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

func TestCountMove(t *testing.T) {
	for _, c := range []struct {
		payload map[string]any
		want    map[string]float64
	}{
		{map[string]any{"action": "clue", "target": "p2", "color": "RED"}, map[string]float64{"turns": 1, "clues": 1}},
		{map[string]any{"action": "play", "card_id": 12.0}, map[string]float64{"turns": 1, "plays": 1}},
		{map[string]any{"action": "discard", "card_id": 3.0}, map[string]float64{"turns": 1, "discards": 1}},
	} {
		got := countMove(arena.MoveEvent{Move: engine.Move{Payload: c.payload}})
		if !maps.Equal(got.Mover, c.want) {
			t.Errorf("%v: got %v, want %v", c.payload, got.Mover, c.want)
		}
	}
}
