package rootaccess

import (
	"slices"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
)

// Two-player matches; bots see the filtered state, as the bot-runner does.
func init() {
	bench.Register(bench.Game{
		Game: &RootAccess{},
		Deal: func(seed int64, players []engine.Player, _ map[string]string) (engine.GameState, error) {
			state, err := (&RootAccess{}).Init(players)
			if err != nil {
				return state, err
			}
			state.Data["game_seed"] = int(seed)
			return dealRound(state, getStringSlice(state.Data, "players"), players[0].ID), nil
		},
		NewAdapter: func(cfg bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return newSeeded(cfg.Personality, seed)
		},
		Params:   slices.Concat(bench.SearchParams(), bench.PersonalityParams(), bench.MemoryParams()),
		Filtered: true,
		Metrics: []bench.Metric{
			{Name: "targeted_share", Label: "Plays that target an opponent", Num: "targeted", Den: "plays", Percent: true},
			{Name: "firewall_share", Label: "Firewall among plays", Num: "firewall", Den: "plays", Percent: true},
			{Name: "encrypted_key_share", Label: "Encrypted Key among plays", Num: "encrypted_key", Den: "plays", Percent: true},
			{Name: "plays", Label: "Card plays per game", Num: "plays"},
		},
		Count: countMove,
	})
}

// countMove reads the counters of the bench metrics from a move payload. The
// Debugger's follow-up choice is not a card play.
func countMove(ev arena.MoveEvent) bench.Counts {
	c := map[string]float64{}
	card, _ := ev.Move.Payload["card"].(string)
	if card == "" || card == "debugger_resolve" {
		return bench.Counts{Mover: c}
	}
	c["plays"] = 1
	// Reboot may target the player itself, which is no attack.
	if t, _ := ev.Move.Payload["target_player_id"].(string); t != "" && t != string(ev.Player) {
		c["targeted"] = 1
	}
	switch CardName(card) {
	case CardFirewall:
		c["firewall"] = 1
	case CardEncryptedKey:
		c["encrypted_key"] = 1
	}
	return bench.Counts{Mover: c}
}
