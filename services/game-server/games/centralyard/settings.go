package centralyard

import "github.com/recess/game-server/internal/domain/engine"

// LobbySettings implements engine.LobbySettingsProvider. match_mode picks
// between the two modes of section 9; InitWithSettings reads it.
func (g *CentralYard) LobbySettings() []engine.LobbySetting {
	return append([]engine.LobbySetting{
		{
			Key:         SettingMatchMode,
			Label:       "Match",
			Description: "Standard is best of 3 rounds (first to 2 Respect Seals). Quick is a single round.",
			Type:        engine.SettingTypeSelect,
			Default:     ModeStandard,
			Options: []engine.SettingOption{
				{Value: ModeStandard, Label: "Standard (best of 3)"},
				{Value: ModeQuick, Label: "Quick (1 round)"},
			},
		},
	}, engine.DefaultLobbySettings()...)
}
