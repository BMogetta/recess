package rootaccess

import (
	"github.com/recess/game-server/internal/bot"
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
		Params:   append(bench.SearchParams(), bench.PersonalityParams()...),
		Filtered: true,
	})
}
