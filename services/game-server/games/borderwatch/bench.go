package borderwatch

import (
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/domain/engine"
)

// Base mode by default; bots see the filtered state, as the bot-runner does.
func init() {
	bench.Register(bench.Game{
		Game:     &Borderwatch{},
		Settings: map[string]string{SettingGameMode: ModeBase},
		Deal: func(seed int64, players []engine.Player, settings map[string]string) (engine.GameState, error) {
			return newGame(players, settings[SettingGameMode], seed)
		},
		NewAdapter: func(cfg bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
			return newSeededAdapter(cfg.Personality, seed)
		},
		Params:   append(bench.SearchParams(), bench.PersonalityParams()...),
		Filtered: true,
	})
}
