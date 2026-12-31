package forgedprovenance

import (
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
)

// The bot is a heuristic policy (bot.Decider) that reads only the two
// personality weights, so those are the only parameters a configuration may
// set. The game needs three players, so each pairing plays at tables of
// three (see bench.Schedule); bots see the filtered state, as the
// bot-runner does.
func init() {
	bench.Register(bench.Game{
		Game: &ForgedProvenance{},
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
			{Name: "forgery_share", Label: "Forgeries among crates placed", Num: "forgeries", Den: "placements", Percent: true},
			{Name: "bid_share", Label: "Placement turns that open the bidding", Num: "opens", Den: "placement_turns", Percent: true},
			{Name: "raise_share", Label: "Raises among bidding turns", Num: "raises", Den: "bidding_turns", Percent: true},
			{Name: "safe_reveals", Label: "Relics among chosen reveals", Num: "relics", Den: "reveals", Percent: true},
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
	case ActionPlace, ActionAdd:
		c["placements"] = 1
		if ev.Move.Payload["tile"] == tileForgery {
			c["forgeries"] = 1
		}
	case ActionBid:
		if before.Phase == phaseBidding {
			c["bidding_turns"], c["raises"] = 1, 1
		} else {
			c["opens"] = 1
		}
	case ActionPass:
		c["bidding_turns"] = 1
	case ActionReveal:
		c["reveals"] = 1
		if owner, _ := ev.Move.Payload["owner"].(string); owner != "" {
			if stack := before.Stacks[owner]; len(stack) > 0 && stack[len(stack)-1] == tileRelic {
				c["relics"] = 1
			}
		}
	}
	if before.Phase == phasePlacement {
		c["placement_turns"] = 1
	}
	return bench.Counts{Mover: c}
}
