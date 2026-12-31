package centralyard

import "github.com/recess/game-server/internal/bot"

// Float64 implements bot.RandomSource with the adapter's seeded source, so
// a temperature draw replays with the bot's seed.
func (a *Adapter) Float64() float64 { return a.float() }

// MoveStyles implements bot.Styler. It reads the market, the mover's own
// hand and the cards the opponent is publicly known to hold, never the
// opponent's real hand.
//
//   - Attack, the share of the move aimed at the opponent's collection: a
//     sale of a good the opponent is known to hold races it for the top
//     tokens, and taking such a good denies it (1 for the move, or the
//     share of taken cards in an exchange). Taking the Guards when that
//     wins the Favors majority contests Yard Control (1).
//   - Risk, the sure points left on the table: a sale cashes in (0),
//     taking one good postpones (0.5), and an exchange gives cards away to
//     build bigger sets later (1). Taking the Guards is the safe play (0).
func (a *Adapter) MoveStyles(s bot.BotGameState, ms []bot.BotMove) []bot.MoveStyle {
	out := make([]bot.MoveStyle, len(ms))
	ss, ok := sim(s)
	if !ok {
		return out
	}
	t := &ss.t
	p := ss.current
	opp := 1 - p
	known := func(c Card) bool { return c.isGood() && t.Known[opp][c] > 0 }
	for i, m := range ms {
		act, ok := a.parse(m)
		if !ok {
			continue
		}
		switch act.Kind {
		case actSell:
			if known(act.Good) {
				out[i].Attack = 1
			}
		case actTakeGood:
			out[i].Risk = 0.5
			if act.Slot >= 0 && act.Slot < len(t.Market) && known(t.Market[act.Slot]) {
				out[i].Attack = 1
			}
		case actExchange:
			out[i].Risk = 1
			denied := 0
			for _, slot := range act.TakeSlots {
				if slot >= 0 && slot < len(t.Market) && known(t.Market[slot]) {
					denied++
				}
			}
			if n := len(act.TakeSlots); n > 0 {
				out[i].Attack = float64(denied) / float64(n)
			}
		case actTakeGuards:
			if t.Favors[p] <= t.Favors[opp] && int(t.Favors[p])+t.marketGuards() > int(t.Favors[opp]) {
				out[i].Attack = 1
			}
		}
	}
	return out
}
