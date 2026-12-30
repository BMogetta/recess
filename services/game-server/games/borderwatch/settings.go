package borderwatch

import "github.com/recess/game-server/internal/domain/engine"

// LobbySettings implements engine.LobbySettingsProvider. game_mode picks
// between the two modes of section 9; InitWithSettings reads it.
func (g *Borderwatch) LobbySettings() []engine.LobbySetting {
	return append([]engine.LobbySetting{
		{
			Key:         SettingGameMode,
			Label:       "Mode",
			Description: "Base uses the 54 troop cards and 6-card hands. Orders adds the 10 order cards in their own deck and 7-card hands.",
			Type:        engine.SettingTypeSelect,
			Default:     ModeBase,
			Options: []engine.SettingOption{
				{Value: ModeBase, Label: "Base"},
				{Value: ModeOrders, Label: "Orders"},
			},
		},
	}, engine.DefaultLobbySettings()...)
}
