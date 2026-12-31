package borderwatch

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
)

var (
	_ bot.Styler       = (*Adapter)(nil)
	_ bot.RandomSource = (*Adapter)(nil)
)

func TestMoveStyles(t *testing.T) {
	tb := emptyTable(true)
	put(&tb, 0, 0, troopCard(0, 5), troopCard(0, 6))
	put(&tb, 1, 1, troopCard(1, 3))
	give(&tb, 0, troopCard(0, 7), troopCard(2, 2), OrdAmbush, OrdBlizzard)
	fillDeck(&tb)
	st := bot.NewBotState(stateOf(t, tb))
	mv := moves()
	ms := []bot.BotMove{
		mv.place[troopCard(0, 7)][0], // completes a three-card side
		mv.place[troopCard(2, 2)][4], // opens an empty side
		mv.ambush[1][troopCard(1, 3)],
		mv.place[OrdBlizzard][0],
		mv.draw[deckOrder],
		mv.draw[deckTroop],
		mv.claim[0],
	}
	want := []bot.MoveStyle{
		{Risk: 0},
		{Risk: 2.0 / 3},
		{Attack: 1, Risk: 0.5},
		{Attack: 0.5, Risk: 0.5},
		{Risk: 1},
		{},
		{},
	}
	got := NewAdapter().MoveStyles(st, ms)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: got %+v, want %+v", ms[i], got[i], want[i])
		}
	}
}
