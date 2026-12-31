package borderwatch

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
		{map[string]any{"action": "claim", "post": 3.0}, map[string]float64{"claims": 1}},
		{map[string]any{"action": "play", "card": "CRIMSON_5", "post": 3.0}, map[string]float64{"plays": 1}},
		{map[string]any{"action": "play", "card": "ORD_CHAMPION", "post": 1.0}, map[string]float64{"plays": 1, "orders": 1, "wild": 1}},
		{map[string]any{"action": "play", "card": "ORD_AMBUSH", "post": 2.0, "target": "SAPPHIRE_9"}, map[string]float64{"plays": 1, "orders": 1, "maneuvers": 1}},
		{map[string]any{"action": "play", "card": "ORD_SCOUT"}, map[string]float64{"plays": 1, "orders": 1}},
		{map[string]any{"action": "draw", "deck": "order"}, map[string]float64{"draws": 1, "order_draws": 1}},
		{map[string]any{"action": "scout_draw", "deck": "troop"}, map[string]float64{"draws": 1}},
		{map[string]any{"action": "pass"}, map[string]float64{}},
	} {
		got := countMove(arena.MoveEvent{Move: engine.Move{Payload: c.payload}})
		if !maps.Equal(got.Mover, c.want) || got.All != nil {
			t.Errorf("%v: got %v / %v, want %v", c.payload, got.Mover, got.All, c.want)
		}
	}
}
