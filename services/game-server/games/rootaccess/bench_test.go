package rootaccess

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
		{map[string]any{"card": "ping", "target_player_id": "p2", "guess": "root"}, map[string]float64{"plays": 1, "targeted": 1}},
		{map[string]any{"card": "reboot", "target_player_id": "p1"}, map[string]float64{"plays": 1}},
		{map[string]any{"card": "firewall"}, map[string]float64{"plays": 1, "firewall": 1}},
		{map[string]any{"card": "encrypted_key"}, map[string]float64{"plays": 1, "encrypted_key": 1}},
		{map[string]any{"card": "debugger_resolve", "keep": "ping"}, map[string]float64{}},
	} {
		got := countMove(arena.MoveEvent{Player: "p1", Move: engine.Move{PlayerID: "p1", Payload: c.payload}})
		if !maps.Equal(got.Mover, c.want) {
			t.Errorf("%v: got %v, want %v", c.payload, got.Mover, c.want)
		}
	}
}
