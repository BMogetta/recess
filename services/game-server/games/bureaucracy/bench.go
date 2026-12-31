package bureaucracy

import (
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
)

// The bot is a heuristic policy (bot.Decider) that reads only the two
// personality weights, so those are the only parameters a configuration may
// set. Matches are two-player round robins; bots see the filtered state, as
// the bot-runner does.
func init() {
	bench.Register(bench.Game{
		Game: &Bureaucracy{},
		Deal: func(seed int64, players []engine.Player, _ map[string]string) (engine.GameState, error) {
			return newGame(players, seed)
		},
		NewAdapter: func(cfg bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return newSeededAdapter(cfg.Personality, seed)
		},
		Params: []bench.Param{
			{Name: "aggressiveness", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.Aggressiveness = v }},
			{Name: "risk_aversion", Min: 0, Max: 1, Apply: func(c *bot.BotConfig, v float64) { c.Personality.RiskAversion = v }},
		},
		Filtered: true,
		Metrics: []bench.Metric{
			{Name: "bluff_share", Label: "Bluffs among declarations", Num: "bluffs", Den: "declarations", Percent: true},
			{Name: "pass_share", Label: "Pass-ons among responses", Num: "looks", Den: "responses", Percent: true},
			{Name: "judge_accuracy", Label: "Correct verdicts", Num: "correct", Den: "judgements", Percent: true},
			{Name: "rounds", Label: "Rounds started per seat per game", Num: "offers"},
		},
		Count: countMove,
	})
}

// countMove reads the counters of the bench metrics from a move and the full
// state around it.
func countMove(ev arena.MoveEvent) bench.Counts {
	c := map[string]float64{}
	before, err := decodeWire(ev.Before.Data)
	if err != nil {
		return bench.Counts{Mover: c}
	}
	switch ev.Move.Payload["action"] {
	case ActionOffer:
		c["offers"], c["declarations"] = 1, 1
		if id, ok := toInt(ev.Move.Payload["card_id"]); ok && validCard(id) && typeName(id) != ev.Move.Payload["declared"] {
			c["bluffs"] = 1
		}
	case ActionPassOn:
		c["declarations"] = 1
		if before.Round != nil && before.Round.Card != nil && before.Round.Card.Type != ev.Move.Payload["declared"] {
			c["bluffs"] = 1
		}
	case ActionLook:
		c["responses"], c["looks"] = 1, 1
	case ActionJudge:
		c["responses"], c["judgements"] = 1, 1
		if after, err := decodeWire(ev.After.Data); err == nil && after.LastRound != nil && after.LastRound.Correct {
			c["correct"] = 1
		}
	}
	return bench.Counts{Mover: c}
}
