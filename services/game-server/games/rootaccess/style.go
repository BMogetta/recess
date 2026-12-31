package rootaccess

import "github.com/recess/game-server/internal/bot"

// Float64 implements bot.RandomSource with the adapter's source (seeded for
// the benchmark), so a temperature draw replays with the bot's seed.
func (a *Adapter) Float64() float64 { return a.float() }

// MoveStyles implements bot.Styler from the move alone; it reads only who
// is to move.
//
//   - Attack: a play that targets an opponent (1), the signal the rollout
//     heuristic and the targeted-plays metric also use. Reboot on oneself
//     is no attack.
//   - Risk: Buffer Overflow can knock out the player who plays it (1); a
//     Ping guess, Swap (which hands over one's card) and an Encrypted Key
//     played by choice (a bluff) are gambles (0.5); Firewall, the
//     protection card, and the rest are safe (0).
func (a *Adapter) MoveStyles(s bot.BotGameState, ms []bot.BotMove) []bot.MoveStyle {
	out := make([]bot.MoveStyle, len(ms))
	self := string(s.EngineState().CurrentPlayerID)
	for i, m := range ms {
		payload, err := a.payload(m)
		if err != nil {
			continue
		}
		target, _ := payload["target_player_id"].(string)
		if target != "" && target != self {
			out[i].Attack = 1
		}
		card, _ := payload["card"].(string)
		switch CardName(card) {
		case CardBufferOverflow:
			out[i].Risk = 1
		case CardPing:
			// Without a target there is no guess to gamble on.
			if target != "" {
				out[i].Risk = 0.5
			}
		case CardSwap, CardEncryptedKey:
			out[i].Risk = 0.5
		}
	}
	return out
}
