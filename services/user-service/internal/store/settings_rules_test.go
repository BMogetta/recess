package store

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/recess/shared/schemas"
)

type schemaProperty struct {
	Type    any      `json:"type"`
	Enum    []string `json:"enum"`
	Pattern string   `json:"pattern"`
	Minimum *float64 `json:"minimum"`
	Maximum *float64 `json:"maximum"`
}

func settingSchemaProperties(t *testing.T) map[string]schemaProperty {
	t.Helper()
	raw, err := schemas.FS.ReadFile("defs/player_setting_map.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Properties map[string]schemaProperty `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Properties
}

// The Go rules and the schema enums are one contract: a value one accepts
// and the other refuses would either fail the upsert or break clients that
// validate the response.
func TestSettingRulesMatchSchema(t *testing.T) {
	props := settingSchemaProperties(t)
	seen := map[string]bool{}
	for _, s := range enumSettings {
		seen[s.key] = true
		p, ok := props[s.key]
		if !ok {
			t.Errorf("%s: not in the schema", s.key)
			continue
		}
		if !slices.Equal(p.Enum, s.values) {
			t.Errorf("%s: Go values %v, schema enum %v", s.key, s.values, p.Enum)
		}
		if s.failClosed != "" && !slices.Contains(s.values, s.failClosed) {
			t.Errorf("%s: fail-closed value %q is not allowed", s.key, s.failClosed)
		}
	}
	for _, s := range volumeSettings {
		seen[s.key] = true
		p := props[s.key]
		if p.Minimum == nil || *p.Minimum != volumeMin || p.Maximum == nil || *p.Maximum != volumeMax {
			t.Errorf("%s: schema bounds %v..%v, want %v..%v", s.key, p.Minimum, p.Maximum, volumeMin, volumeMax)
		}
	}
	// Every free string setting is either an enum checked above or bounded
	// by a pattern; every number is a volume.
	for key, p := range props {
		switch p.Type {
		case "string":
			if !seen[key] && p.Pattern == "" {
				t.Errorf("%s: string setting with neither an enum nor a pattern", key)
			}
			if p.Enum != nil && !seen[key] {
				t.Errorf("%s: enum setting missing from enumSettings", key)
			}
		case "number":
			if !seen[key] {
				t.Errorf("%s: number setting missing from volumeSettings", key)
			}
		}
	}
}

// Each rule points at the struct field whose JSON name is its key.
func TestSettingRulesPointAtTheirField(t *testing.T) {
	for _, s := range enumSettings {
		var m PlayerSettingMap
		v := "x"
		*s.field(&m) = &v
		if got := setJSONKeys(t, m); !slices.Equal(got, []string{s.key}) {
			t.Errorf("%s: field sets %v", s.key, got)
		}
	}
	for _, s := range volumeSettings {
		var m PlayerSettingMap
		v := 0.5
		*s.field(&m) = &v
		if got := setJSONKeys(t, m); !slices.Equal(got, []string{s.key}) {
			t.Errorf("%s: field sets %v", s.key, got)
		}
	}
}

func setJSONKeys(t *testing.T, m PlayerSettingMap) []string {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	return keys
}

func TestPlayerSettingMapValidate(t *testing.T) {
	str := func(s string) *string { return &s }
	num := func(f float64) *float64 { return &f }
	valid := []PlayerSettingMap{
		{},
		{Theme: str("ivory"), Language: str("es"), FontSize: str("large"), AllowDMs: str("nobody")},
		{VolumeMaster: num(0), VolumeMusic: num(1), VolumeSFX: num(0.25)},
	}
	for i, m := range valid {
		if err := m.Validate(); err != nil {
			t.Errorf("valid[%d]: %v", i, err)
		}
	}
	invalid := []PlayerSettingMap{
		{Theme: str("dark")},
		{Language: str("fr")},
		{FontSize: str("huge")},
		{AllowDMs: str("everyone")},
		{AllowGameInvites: str("nobody")},
		{UISoundProfile: str("quiet")},
		{VolumeMaster: num(1.5)},
		{VolumeUI: num(-0.1)},
	}
	for i, m := range invalid {
		if err := m.Validate(); !errors.Is(err, ErrInvalidSetting) {
			t.Errorf("invalid[%d]: got %v, want ErrInvalidSetting", i, err)
		}
	}
	// The error carries no key or value.
	if strings.Contains(ErrInvalidSetting.Error(), "theme") {
		t.Fatal("error names a key")
	}
}

func TestNormalizeStored(t *testing.T) {
	str := func(s string) *string { return &s }
	num := func(f float64) *float64 { return &f }
	stored := PlayerSettingMap{
		Theme:            str("dark"),
		Language:         str("es"),
		AllowDMs:         str("everyone"),
		AllowGameInvites: str("strangers"),
		UISoundProfile:   str("quiet"),
		LobbyMusic:       str("disco"),
		VolumeMaster:     num(7),
		VolumeSFX:        num(0.5),
	}
	normalizeStored(&stored)
	got := mergeSettings(defaultPlayerSettings(), stored)

	want := defaultPlayerSettings()
	want.Language = str("es")
	want.AllowDMs = str(AllowDMsNobody)
	want.AllowGameInvites = str(AllowGameInvitesFriendsOnly)
	want.UISoundProfile = str("minimal")
	want.VolumeSFX = num(0.5)
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Fatalf("normalized settings\n got %s\nwant %s", gotJSON, wantJSON)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("normalized settings still invalid: %v", err)
	}
}

// The defaults themselves pass the rules, so a player without a row never
// reads a value the schema refuses.
func TestDefaultSettingsAreValid(t *testing.T) {
	d := defaultPlayerSettings()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
}
