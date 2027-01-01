package store

import (
	"errors"
	"slices"
)

// ErrInvalidSetting is returned by PlayerSettingMap.Validate. It carries no
// key or value, so a response built from it echoes nothing back.
var ErrInvalidSetting = errors.New("invalid setting value")

// enumSetting is a string setting that takes one value of a fixed set. The
// sets must match the enums of shared/schemas/defs/player_setting_map.json;
// TestSettingRulesMatchSchema compares them.
type enumSetting struct {
	key    string
	field  func(*PlayerSettingMap) **string
	values []string
	// failClosed, when set, is the value an unknown stored value reads as,
	// instead of dropping it for the default. Privacy settings use their most
	// restrictive value, so a bad row never opens them up.
	failClosed string
}

var enumSettings = []enumSetting{
	{key: "theme", field: func(m *PlayerSettingMap) **string { return &m.Theme }, values: []string{"obsidian", "parchment", "slate", "ivory"}},
	{key: "language", field: func(m *PlayerSettingMap) **string { return &m.Language }, values: []string{"en", "es"}},
	{key: "font_size", field: func(m *PlayerSettingMap) **string { return &m.FontSize }, values: []string{"small", "medium", "large"}},
	{key: "font_family", field: func(m *PlayerSettingMap) **string { return &m.FontFamily }, values: []string{"house", "atkinson", "opendyslexic", "serif"}},
	{key: "accent", field: func(m *PlayerSettingMap) **string { return &m.Accent }, values: []string{"default", "rose", "teal", "azure", "violet"}},
	{key: "density", field: func(m *PlayerSettingMap) **string { return &m.Density }, values: []string{"comfortable", "compact"}},
	{key: "color_vision", field: func(m *PlayerSettingMap) **string { return &m.ColorVision }, values: []string{"default", "protanopia", "deuteranopia", "tritanopia"}},
	{key: "animation_speed", field: func(m *PlayerSettingMap) **string { return &m.AnimationSpeed }, values: []string{"normal", "fast", "none"}},
	{key: "friends_entry", field: func(m *PlayerSettingMap) **string { return &m.FriendsEntry }, values: []string{"floating", "header"}},
	{key: "hand_card_size", field: func(m *PlayerSettingMap) **string { return &m.HandCardSize }, values: []string{"small", "medium", "large"}},
	{key: "table_perspective", field: func(m *PlayerSettingMap) **string { return &m.TablePerspective }, values: []string{"flat", "tilted"}},
	{key: "table_style", field: func(m *PlayerSettingMap) **string { return &m.TableStyle }, values: []string{"material", "felt"}},
	{key: "cursor_style", field: func(m *PlayerSettingMap) **string { return &m.CursorStyle }, values: []string{"system", "clean", "ink", "tabletop"}},
	{key: "emoji_skin_tone", field: func(m *PlayerSettingMap) **string { return &m.EmojiSkinTone }, values: []string{"default", "light", "medium-light", "medium", "medium-dark", "dark"}},
	{key: "ui_sound_profile", field: func(m *PlayerSettingMap) **string { return &m.UISoundProfile }, values: []string{"classic", "tabletop", "minimal", "retro", "off"}},
	{key: "lobby_music", field: func(m *PlayerSettingMap) **string { return &m.LobbyMusic }, values: []string{"tavern", "lounge", "retro", "nature", "off"}},
	{key: "allow_dms", field: func(m *PlayerSettingMap) **string { return &m.AllowDMs }, values: []string{AllowDMsAnyone, AllowDMsFriendsOnly, AllowDMsNobody}, failClosed: AllowDMsNobody},
	{key: "allow_game_invites", field: func(m *PlayerSettingMap) **string { return &m.AllowGameInvites }, values: []string{AllowGameInvitesAnyone, AllowGameInvitesFriendsOnly}, failClosed: AllowGameInvitesFriendsOnly},
}

// Volume settings are a gain from 0 (silent) to 1 (full).
const (
	volumeMin = 0.0
	volumeMax = 1.0
)

// volumeSettings lists the volume fields by schema key.
var volumeSettings = []struct {
	key   string
	field func(*PlayerSettingMap) **float64
}{
	{"volume_master", func(m *PlayerSettingMap) **float64 { return &m.VolumeMaster }},
	{"volume_sfx", func(m *PlayerSettingMap) **float64 { return &m.VolumeSFX }},
	{"volume_ui", func(m *PlayerSettingMap) **float64 { return &m.VolumeUI }},
	{"volume_notifications", func(m *PlayerSettingMap) **float64 { return &m.VolumeNotifications }},
	{"volume_music", func(m *PlayerSettingMap) **float64 { return &m.VolumeMusic }},
}

// Validate reports ErrInvalidSetting when an enum-like setting holds a value
// outside its set or a volume is outside 0..1. The route's JSON schema
// refuses the same input; this keeps the rule where the handler can see it.
func (m *PlayerSettingMap) Validate() error {
	for _, s := range enumSettings {
		if v := *s.field(m); v != nil && !slices.Contains(s.values, *v) {
			return ErrInvalidSetting
		}
	}
	for _, s := range volumeSettings {
		if v := *s.field(m); v != nil && !validVolume(*v) {
			return ErrInvalidSetting
		}
	}
	return nil
}

// normalizeStored cleans a stored map before it is merged over the
// defaults, so reads only ever return values the schema allows: a value
// outside its set (a row written before the set shrank, or by hand) is
// dropped for the default, or for the most restrictive value on privacy
// settings; an out-of-range volume is dropped.
func normalizeStored(m *PlayerSettingMap) {
	if m.UISoundProfile != nil && *m.UISoundProfile == legacyQuietSounds {
		minimal := minimalSounds
		m.UISoundProfile = &minimal
	}
	for _, s := range enumSettings {
		p := s.field(m)
		if *p == nil || slices.Contains(s.values, **p) {
			continue
		}
		if s.failClosed != "" {
			v := s.failClosed
			*p = &v
			continue
		}
		*p = nil
	}
	for _, s := range volumeSettings {
		if p := s.field(m); *p != nil && !validVolume(**p) {
			*p = nil
		}
	}
	m.GameSettings = normalizeGameSettings(m.GameSettings)
}

// gameSettingRules lists the per-game settings the server knows, each with
// the check for its value type. They must match the game_settings block of
// shared/schemas/defs/player_setting_map.json (TestGameSettingRulesMatchSchema).
var gameSettingRules = map[string]map[string]func(any) bool{
	"rootaccess": {"play_without_confirmation": isBool},
}

func isBool(v any) bool {
	_, ok := v.(bool)
	return ok
}

// normalizeGameSettings drops games, keys and values the current schema does
// not know, for example a setting removed or renamed after it was stored.
// Clients validate the response against the schema and refuse anything else,
// so stale stored data must never reach them. It returns nil when nothing is
// left.
func normalizeGameSettings(in map[string]map[string]any) map[string]map[string]any {
	var out map[string]map[string]any
	for game, values := range in {
		rules, ok := gameSettingRules[game]
		if !ok {
			continue
		}
		for key, v := range values {
			valid, ok := rules[key]
			if !ok || !valid(v) {
				continue
			}
			if out == nil {
				out = map[string]map[string]any{}
			}
			if out[game] == nil {
				out[game] = map[string]any{}
			}
			out[game][key] = v
		}
	}
	return out
}

func validVolume(v float64) bool { return v >= volumeMin && v <= volumeMax }
