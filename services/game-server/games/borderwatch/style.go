package borderwatch

import "github.com/recess/game-server/internal/bot"

// Float64 implements bot.RandomSource with the adapter's seeded source, so
// a temperature draw replays with the bot's seed.
func (a *Adapter) Float64() float64 { return a.float() }

// MoveStyles implements bot.Styler. It reads only the posts and the move,
// never the opponent's hand or the decks.
//
//   - Attack: Ambush and Defector take a card off the opponent's side (1);
//     Blizzard and Trench change a contested post under both sides (0.5).
//   - Risk: a card placed on a side is speculative in proportion to the
//     room left on that side after it (completing a side is 0, opening an
//     empty three-card side 0.67); drawing from the Order deck is a gamble
//     on a situational card (1), the Troop deck the steady draw (0);
//     terrain, Scout Report and Maneuvers sit in the middle (0.5); claims,
//     returns and passes are safe (0).
func (a *Adapter) MoveStyles(s bot.BotGameState, ms []bot.BotMove) []bot.MoveStyle {
	out := make([]bot.MoveStyle, len(ms))
	ss, ok := sim(s)
	if !ok {
		return out
	}
	t := &ss.t
	seat := int(t.current)
	for i, m := range ms {
		act, ok := parseMove(m)
		if !ok {
			continue
		}
		switch act.kind {
		case actDraw, actScoutDraw:
			if act.deck == deckOrder {
				out[i].Risk = 1
			}
		case actPlay:
			out[i] = playStyle(t, seat, act)
		}
	}
	return out
}

func playStyle(t *table, seat int, act action) bot.MoveStyle {
	switch c := act.card; {
	case c == OrdAmbush || c == OrdDefector:
		return bot.MoveStyle{Attack: 1, Risk: 0.5}
	case c.isTerrain():
		return bot.MoveStyle{Attack: 0.5, Risk: 0.5}
	case c == OrdScout || c == OrdRedeploy:
		return bot.MoveStyle{Risk: 0.5}
	case c.placesOnSide() && act.post >= 0 && int(act.post) < numPosts:
		po := &t.posts[act.post]
		capacity := po.capacity()
		left := capacity - int(po.sides[seat].n) - 1
		return bot.MoveStyle{Risk: float64(max(left, 0)) / float64(capacity)}
	}
	return bot.MoveStyle{}
}
