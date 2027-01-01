package config

import (
	"maps"
	"slices"
	"testing"
)

func TestParseOrigins(t *testing.T) {
	cases := []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{" , ,", nil},
		{"https://a.example", []string{"https://a.example"}},
		{" https://a.example , http://localhost ,", []string{"http://localhost", "https://a.example"}},
	}
	for _, c := range cases {
		got := ParseOrigins(c.raw)
		if c.want == nil {
			if got != nil {
				t.Errorf("ParseOrigins(%q) = %v, want nil", c.raw, got)
			}
			continue
		}
		if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, c.want) {
			t.Errorf("ParseOrigins(%q) = %v, want %v", c.raw, keys, c.want)
		}
	}
}

func TestAllowedOriginsReadsEnv(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", "https://a.example")
	if _, ok := AllowedOrigins()["https://a.example"]; !ok {
		t.Fatal("ALLOWED_ORIGINS entry missing")
	}
}
