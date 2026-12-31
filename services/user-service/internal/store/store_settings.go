package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// PlayerSettings holds a player's stored preferences merged over defaults.
type PlayerSettings struct {
	PlayerID  uuid.UUID        `json:"player_id"`
	Settings  PlayerSettingMap `json:"settings"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// PlayerSettingMap is the flat key/value map serialized into the JSONB column.
// All fields are pointers — nil means "use the application default".
type PlayerSettingMap struct {
	// Appearance
	Theme        *string `json:"theme,omitempty"`
	Language     *string `json:"language,omitempty"`
	ReduceMotion *bool   `json:"reduce_motion,omitempty"`
	FontSize     *string `json:"font_size,omitempty"`
	FontFamily   *string `json:"font_family,omitempty"`
	Accent       *string `json:"accent,omitempty"`
	Density      *string `json:"density,omitempty"`
	HighContrast *bool   `json:"high_contrast,omitempty"`
	ColorVision  *string `json:"color_vision,omitempty"`
	// AnimationSpeed "none" implies reduce motion on every client.
	AnimationSpeed *string `json:"animation_speed,omitempty"`
	// FriendsEntry places the friends entry: "floating" (the bottom-left
	// button) or "header" (an item in the app header).
	FriendsEntry *string `json:"friends_entry,omitempty"`
	// HandCardSize scales the cards of the player's own hand in every card
	// game: "small", "medium" or "large".
	HandCardSize *string `json:"hand_card_size,omitempty"`
	// TablePerspective draws the game table "flat" (seen from above) or
	// "tilted" (the felt and the far seat lean away in perspective).
	TablePerspective *string `json:"table_perspective,omitempty"`
	// HandSort sorts the player's own hand, per card game id: "drawn",
	// "value", "suit" or "type". A missing game keeps draw order; the client
	// offers only the orders that make sense for each game.
	HandSort map[string]string `json:"hand_sort,omitempty"`
	// TableStyle is the game table surface: "material" (each game's own,
	// such as the Borderwatch map) or "felt" (the theme's plain felt).
	TableStyle *string `json:"table_style,omitempty"`
	// CursorStyle is the mouse cursor set: "system" (the operating system's
	// own cursors) or one of the bundled sets ("clean", "ink", "tabletop").
	CursorStyle *string `json:"cursor_style,omitempty"`
	// EmojiSkinTone is "default" or one of the five Fitzpatrick tones. The
	// sender's client applies it when inserting an emoji; messages store the
	// final emoji, so other players see exactly what was sent.
	EmojiSkinTone *string `json:"emoji_skin_tone,omitempty"`

	// Keyboard
	// Hotkeys holds the player's rebound shortcuts: action id (for example
	// "global.chat") to a TanStack Hotkeys chord string, or null for an
	// action the player unbound. Only bindings that differ from the client's
	// defaults are stored; the client owns the action list, so unknown ids
	// are kept and ignored by clients that do not know them.
	Hotkeys map[string]*string `json:"hotkeys,omitempty"`
	// SingleKeyShortcuts false turns off shortcuts that are a single
	// character key (WCAG 2.1.4); chords with Ctrl or Cmd keep working.
	SingleKeyShortcuts *bool `json:"single_key_shortcuts,omitempty"`

	// Notifications
	NotifyDM            *bool `json:"notify_dm,omitempty"`
	NotifyGameInvite    *bool `json:"notify_game_invite,omitempty"`
	NotifyFriendRequest *bool `json:"notify_friend_request,omitempty"`
	NotifySound         *bool `json:"notify_sound,omitempty"`

	// Do not disturb: a daily window (HH:MM, end may be before start to wrap
	// past midnight) in TimeZone, an IANA zone; empty means the device zone.
	// Clients evaluate it: notifications are still stored and delivered,
	// they just play no sound (nor show a toast, once incoming
	// notifications get toasts).
	DNDEnabled *bool   `json:"dnd_enabled,omitempty"`
	DNDStart   *string `json:"dnd_start,omitempty"`
	DNDEnd     *string `json:"dnd_end,omitempty"`
	TimeZone   *string `json:"time_zone,omitempty"`

	// Audio
	MuteAll             *bool    `json:"mute_all,omitempty"`
	VolumeMaster        *float64 `json:"volume_master,omitempty"`
	VolumeSFX           *float64 `json:"volume_sfx,omitempty"`
	VolumeUI            *float64 `json:"volume_ui,omitempty"`
	VolumeNotifications *float64 `json:"volume_notifications,omitempty"`
	VolumeMusic         *float64 `json:"volume_music,omitempty"`
	// UISoundProfile picks the sound set of the global UI sounds (buttons,
	// chat, alerts, match found): "classic", "tabletop", "minimal", "retro"
	// or "off". A stored "quiet", the old name of "minimal", reads as
	// "minimal".
	// Game sounds are fixed per game and not affected.
	UISoundProfile *string `json:"ui_sound_profile,omitempty"`
	// LobbyMusic picks the background music outside a game: a lobby music
	// profile ("tavern", "lounge", "retro", "nature") or "off". Game music is fixed per game.
	LobbyMusic *string `json:"lobby_music,omitempty"`

	// Gameplay
	ShowMoveHints    *bool `json:"show_move_hints,omitempty"`
	ConfirmMove      *bool `json:"confirm_move,omitempty"`
	ShowTimerWarning *bool `json:"show_timer_warning,omitempty"`

	// Privacy
	ShowOnlineStatus *bool `json:"show_online_status,omitempty"`
	// AllowDMs is "anyone", "friends_only" or "nobody"; enforced by
	// CanSendDirectMessage, which chat-service calls before storing a DM.
	AllowDMs *string `json:"allow_dms,omitempty"`
	// AllowGameInvites is "anyone" or "friends_only"; enforced by
	// CanInviteToGame, which every invite creator must call.
	AllowGameInvites *string `json:"allow_game_invites,omitempty"`
}

// Allowed values for AllowDMs. Any other stored value behaves as anyone.
const (
	AllowDMsAnyone      = "anyone"
	AllowDMsFriendsOnly = "friends_only"
	AllowDMsNobody      = "nobody"
)

// UI sound profile values: "quiet" was renamed "minimal". Migration 031
// rewrites stored rows; a row an older user-service writes during the
// rollout still reads as "minimal".
const (
	legacyQuietSounds = "quiet"
	minimalSounds     = "minimal"
)

// Lobby music values the settings schema accepts. A stored value outside
// this set (a profile removed after the player chose it) reads as the
// default, so clients that validate responses against the schema keep
// working. Keep in step with the lobby_music enum in
// shared/schemas/defs/player_setting_map.json.
var lobbyMusicValues = map[string]bool{
	"tavern": true, "lounge": true, "retro": true, "nature": true, "off": true,
}

// Allowed values for AllowGameInvites.
const (
	AllowGameInvitesAnyone      = "anyone"
	AllowGameInvitesFriendsOnly = "friends_only"
)

func defaultPlayerSettings() PlayerSettingMap {
	t := true
	f := false
	dark := "dark"
	en := "en"
	medium := "medium"
	anyone := AllowDMsAnyone
	vol1 := 1.0
	house := "house"
	defaultAccent := "default"
	comfortable := "comfortable"
	defaultVision := "default"
	normal := "normal"
	floating := "floating"
	material := "material"
	systemCursor := "system"
	flat := "flat"
	defaultSkinTone := "default"
	classicSounds := "classic"
	tavernMusic := "tavern"
	dndStart := "22:00"
	dndEnd := "08:00"
	deviceZone := ""
	invitesAnyone := AllowGameInvitesAnyone

	return PlayerSettingMap{
		Theme:               &dark,
		Language:            &en,
		ReduceMotion:        &f,
		FontSize:            &medium,
		FontFamily:          &house,
		Accent:              &defaultAccent,
		Density:             &comfortable,
		HighContrast:        &f,
		ColorVision:         &defaultVision,
		AnimationSpeed:      &normal,
		FriendsEntry:        &floating,
		HandCardSize:        &medium,
		TableStyle:          &material,
		CursorStyle:         &systemCursor,
		TablePerspective:    &flat,
		EmojiSkinTone:       &defaultSkinTone,
		SingleKeyShortcuts:  &t,
		NotifyDM:            &t,
		NotifyGameInvite:    &t,
		NotifyFriendRequest: &t,
		NotifySound:         &t,
		DNDEnabled:          &f,
		DNDStart:            &dndStart,
		DNDEnd:              &dndEnd,
		TimeZone:            &deviceZone,
		MuteAll:             &f,
		VolumeMaster:        &vol1,
		VolumeSFX:           &vol1,
		VolumeUI:            &vol1,
		VolumeNotifications: &vol1,
		VolumeMusic:         &vol1,
		UISoundProfile:      &classicSounds,
		LobbyMusic:          &tavernMusic,
		ShowMoveHints:       &t,
		ConfirmMove:         &f,
		ShowTimerWarning:    &t,
		ShowOnlineStatus:    &t,
		AllowDMs:            &anyone,
		AllowGameInvites:    &invitesAnyone,
	}
}

func (s *pgStore) GetPlayerSettings(ctx context.Context, playerID uuid.UUID) (PlayerSettings, error) {
	var raw []byte
	var updatedAt time.Time
	err := s.db.QueryRow(ctx,
		`SELECT settings, updated_at FROM player_settings WHERE player_id = $1`,
		playerID,
	).Scan(&raw, &updatedAt)

	defaults := defaultPlayerSettings()
	if err != nil {
		return PlayerSettings{
			PlayerID:  playerID,
			Settings:  defaults,
			UpdatedAt: time.Time{},
		}, nil
	}

	var stored PlayerSettingMap
	if err := json.Unmarshal(raw, &stored); err != nil {
		return PlayerSettings{}, fmt.Errorf("GetPlayerSettings: unmarshal: %w", err)
	}

	return PlayerSettings{
		PlayerID:  playerID,
		Settings:  mergeSettings(defaults, stored),
		UpdatedAt: updatedAt,
	}, nil
}

func (s *pgStore) UpsertPlayerSettings(ctx context.Context, playerID uuid.UUID, settings PlayerSettingMap) (PlayerSettings, error) {
	raw, err := json.Marshal(settings)
	if err != nil {
		return PlayerSettings{}, fmt.Errorf("UpsertPlayerSettings: marshal: %w", err)
	}

	var updatedAt time.Time
	err = s.db.QueryRow(ctx,
		`INSERT INTO player_settings (player_id, settings, updated_at)
		 VALUES ($1, $2, NOW())
		 ON CONFLICT (player_id) DO UPDATE
		   SET settings   = EXCLUDED.settings,
		       updated_at = NOW()
		 RETURNING updated_at`,
		playerID, raw,
	).Scan(&updatedAt)
	if err != nil {
		return PlayerSettings{}, fmt.Errorf("UpsertPlayerSettings: %w", err)
	}

	return PlayerSettings{
		PlayerID:  playerID,
		Settings:  settings,
		UpdatedAt: updatedAt,
	}, nil
}

// GetPresenceVisibility returns show_online_status for each player: true
// unless the player stored false. Players without a settings row (or without
// the key) get the default, visible.
func (s *pgStore) GetPresenceVisibility(ctx context.Context, playerIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(playerIDs))
	for _, id := range playerIDs {
		out[id] = true
	}
	if len(playerIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT player_id FROM player_settings
		 WHERE player_id = ANY($1) AND settings->>'show_online_status' = 'false'`,
		playerIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("GetPresenceVisibility: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("GetPresenceVisibility scan: %w", err)
		}
		out[id] = false
	}
	return out, rows.Err()
}

func mergeSettings(defaults, stored PlayerSettingMap) PlayerSettingMap {
	m := defaults
	if stored.Theme != nil {
		m.Theme = stored.Theme
	}
	if stored.Language != nil {
		m.Language = stored.Language
	}
	if stored.ReduceMotion != nil {
		m.ReduceMotion = stored.ReduceMotion
	}
	if stored.FontSize != nil {
		m.FontSize = stored.FontSize
	}
	mergePtr(&m.FontFamily, stored.FontFamily)
	mergePtr(&m.Accent, stored.Accent)
	mergePtr(&m.Density, stored.Density)
	mergePtr(&m.HighContrast, stored.HighContrast)
	mergePtr(&m.ColorVision, stored.ColorVision)
	mergePtr(&m.AnimationSpeed, stored.AnimationSpeed)
	mergePtr(&m.FriendsEntry, stored.FriendsEntry)
	mergePtr(&m.HandCardSize, stored.HandCardSize)
	mergePtr(&m.TablePerspective, stored.TablePerspective)
	if stored.HandSort != nil {
		m.HandSort = stored.HandSort
	}
	mergePtr(&m.TableStyle, stored.TableStyle)
	mergePtr(&m.CursorStyle, stored.CursorStyle)
	mergePtr(&m.EmojiSkinTone, stored.EmojiSkinTone)
	if stored.Hotkeys != nil {
		m.Hotkeys = stored.Hotkeys
	}
	mergePtr(&m.SingleKeyShortcuts, stored.SingleKeyShortcuts)
	mergePtr(&m.DNDEnabled, stored.DNDEnabled)
	mergePtr(&m.DNDStart, stored.DNDStart)
	mergePtr(&m.DNDEnd, stored.DNDEnd)
	mergePtr(&m.TimeZone, stored.TimeZone)
	mergePtr(&m.AllowGameInvites, stored.AllowGameInvites)
	mergePtr(&m.UISoundProfile, stored.UISoundProfile)
	if m.UISoundProfile != nil && *m.UISoundProfile == legacyQuietSounds {
		minimal := minimalSounds
		m.UISoundProfile = &minimal
	}
	if stored.LobbyMusic != nil && lobbyMusicValues[*stored.LobbyMusic] {
		m.LobbyMusic = stored.LobbyMusic
	}
	if stored.NotifyDM != nil {
		m.NotifyDM = stored.NotifyDM
	}
	if stored.NotifyGameInvite != nil {
		m.NotifyGameInvite = stored.NotifyGameInvite
	}
	if stored.NotifyFriendRequest != nil {
		m.NotifyFriendRequest = stored.NotifyFriendRequest
	}
	if stored.NotifySound != nil {
		m.NotifySound = stored.NotifySound
	}
	if stored.MuteAll != nil {
		m.MuteAll = stored.MuteAll
	}
	if stored.VolumeMaster != nil {
		m.VolumeMaster = stored.VolumeMaster
	}
	if stored.VolumeSFX != nil {
		m.VolumeSFX = stored.VolumeSFX
	}
	if stored.VolumeUI != nil {
		m.VolumeUI = stored.VolumeUI
	}
	if stored.VolumeNotifications != nil {
		m.VolumeNotifications = stored.VolumeNotifications
	}
	if stored.VolumeMusic != nil {
		m.VolumeMusic = stored.VolumeMusic
	}
	if stored.ShowMoveHints != nil {
		m.ShowMoveHints = stored.ShowMoveHints
	}
	if stored.ConfirmMove != nil {
		m.ConfirmMove = stored.ConfirmMove
	}
	if stored.ShowTimerWarning != nil {
		m.ShowTimerWarning = stored.ShowTimerWarning
	}
	if stored.ShowOnlineStatus != nil {
		m.ShowOnlineStatus = stored.ShowOnlineStatus
	}
	if stored.AllowDMs != nil {
		m.AllowDMs = stored.AllowDMs
	}
	return m
}

// mergePtr overwrites *dst with src when the player stored a value.
func mergePtr[T any](dst **T, src *T) {
	if src != nil {
		*dst = src
	}
}
