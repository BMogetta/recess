package centralyard

import (
	"slices"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// Quick matches by default (one round) to keep runs short; bots see the
// filtered state, as the bot-runner does.
func init() {
	bench.Register(bench.Game{
		Game:     &CentralYard{},
		Settings: map[string]string{SettingMatchMode: ModeQuick},
		Deal: func(seed int64, players []engine.Player, settings map[string]string) (engine.GameState, error) {
			return newMatch(players, settings[SettingMatchMode], dealrand.SecretFromSeed(seed))
		},
		NewAdapter: func(cfg bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return newSeededAdapter(cfg.Personality, seed)
		},
		Params:   slices.Concat(bench.SearchParams(), bench.PersonalityParams(), bench.MemoryParams()),
		Filtered: true,
		Metrics: []bench.Metric{
			{Name: "sale_size", Label: "Cards per sale", Num: "sold", Den: "sales"},
			{Name: "sales", Label: "Sales per round", Num: "sales", Den: "rounds"},
			{Name: "exchanges", Label: "Exchanges per round", Num: "exchanges", Den: "rounds"},
			{Name: "guards", Label: "Take-guards turns per round", Num: "take_guards", Den: "rounds"},
		},
		Count: countMove,
	})
}

// countMove reads the counters of the bench metrics from a move payload. A
// move made with round_turns at zero opens a round, for both seats.
func countMove(ev arena.MoveEvent) bench.Counts {
	c := map[string]float64{}
	p := ev.Move.Payload
	switch p["action"] {
	case ActionSell:
		n, _ := toInt(p["count"])
		c["sales"], c["sold"] = 1, float64(n)
	case ActionExchange:
		c["exchanges"] = 1
	case ActionTakeGuards:
		c["take_guards"] = 1
	}
	var all map[string]float64
	if turns, ok := toInt(ev.Before.Data["round_turns"]); ok && turns == 0 {
		all = map[string]float64{"rounds": 1}
	}
	return bench.Counts{Mover: c, All: all}
}
