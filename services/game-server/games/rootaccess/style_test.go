package rootaccess

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

var (
	_ bot.Styler       = (*Adapter)(nil)
	_ bot.RandomSource = (*Adapter)(nil)
)

func TestMoveStyles(t *testing.T) {
	const me, opp = "p1", "p2"
	st := bot.NewBotState(engine.GameState{CurrentPlayerID: me, Data: map[string]any{}})
	ms := []bot.BotMove{
		makePingMove(opp, CardRoot),
		makeMoveWithTarget(CardBufferOverflow, opp),
		makeMoveWithTarget(CardReboot, me),
		makeMoveWithTarget(CardReboot, opp),
		makeMoveNoTarget(CardFirewall),
		makeMoveWithTarget(CardSwap, opp),
		makeMoveNoTarget(CardEncryptedKey),
		makeMoveNoTarget(CardPing),
	}
	want := []bot.MoveStyle{
		{Attack: 1, Risk: 0.5},
		{Attack: 1, Risk: 1},
		{},
		{Attack: 1},
		{},
		{Attack: 1, Risk: 0.5},
		{Risk: 0.5},
		{},
	}
	got := New().MoveStyles(st, ms)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: got %+v, want %+v", ms[i], got[i], want[i])
		}
	}
}
