package centralyard

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
)

var (
	_ bot.Styler       = (*Adapter)(nil)
	_ bot.RandomSource = (*Adapter)(nil)
)

func TestMoveStyles(t *testing.T) {
	tb := baseTable()
	goods := []Card{}
	for g := Card(0); g < numGoods; g++ {
		goods = append(goods, g)
	}
	a, b := goods[0], goods[1]
	tb.Market = marketOf(a, b, Guard, Guard, a)
	tb.Hands[0] = hand(a, a, b)
	tb.Known[1][b] = 1
	tb.Favors[0], tb.Favors[1] = 1, 2
	st := bot.NewBotState(stateWith(t, tb, scenario{}))
	ms := []bot.BotMove{
		sellMove(a, 2),
		sellMove(b, 1),
		`{"action":"take_good","slot":0}`,
		`{"action":"take_good","slot":1}`,
		exchangeMove([]int{0, 1}, []Card{Guard, Guard}),
		`{"action":"take_guards"}`,
	}
	want := []bot.MoveStyle{
		{},
		{Attack: 1},
		{Risk: 0.5},
		{Attack: 1, Risk: 0.5},
		{Attack: 0.5, Risk: 1},
		{Attack: 1},
	}
	got := NewAdapter().MoveStyles(st, ms)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: got %+v, want %+v", ms[i], got[i], want[i])
		}
	}
}
