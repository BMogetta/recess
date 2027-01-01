package borderwatch

import (
	"slices"
	"strings"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

// Base mode by default; bots see the filtered state, as the bot-runner does.
func init() {
	bench.Register(bench.Game{
		Game:     &Borderwatch{},
		Settings: map[string]string{SettingGameMode: ModeBase},
		Deal: func(seed int64, players []engine.Player, settings map[string]string) (engine.GameState, error) {
			return newGame(players, settings[SettingGameMode], dealrand.SecretFromSeed(seed))
		},
		NewAdapter: func(cfg bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return newSeededAdapter(cfg.Personality, seed)
		},
		Params:   slices.Concat(bench.SearchParams(), bench.PersonalityParams(), bench.MemoryParams()),
		Filtered: true,
		Metrics: []bench.Metric{
			{Name: "order_share", Label: "Order cards among plays", Num: "orders", Den: "plays", Percent: true},
			{Name: "maneuvers", Label: "Maneuvers (Redeploy, Ambush, Defector) per game", Num: "maneuvers"},
			{Name: "wild_troops", Label: "Wild Troops played per game", Num: "wild"},
			{Name: "claims", Label: "Claims per game", Num: "claims"},
			{Name: "order_draws", Label: "Draws (Scout Report included) from the Order deck", Num: "order_draws", Den: "draws", Percent: true},
		},
		Count: countMove,
	})
}

// countMove reads the counters of the bench metrics from a move payload.
func countMove(ev arena.MoveEvent) bench.Counts {
	c := map[string]float64{}
	p := ev.Move.Payload
	switch p["action"] {
	case ActionClaim:
		c["claims"] = 1
	case ActionPlay:
		c["plays"] = 1
		name, _ := p["card"].(string)
		card, ok := parseCard(name)
		if !ok || !card.isOrder() {
			break
		}
		c["orders"] = 1
		switch {
		case card.isWild():
			c["wild"] = 1
		case card == OrdRedeploy || card == OrdAmbush || card == OrdDefector:
			c["maneuvers"] = 1
		}
	case ActionDraw, ActionScoutDraw:
		c["draws"] = 1
		if deck, _ := p["deck"].(string); strings.EqualFold(deck, "order") {
			c["order_draws"] = 1
		}
	}
	return bench.Counts{Mover: c}
}
