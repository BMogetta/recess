package main

import (
	"path/filepath"
	"testing"
)

func TestStrengthFileFor(t *testing.T) {
	top := t.TempDir()
	want := filepath.Join(top, "services", "game-server", "internal", "bot", "strength", "measured.json")
	cases := map[string]string{
		"":                                       want,
		filepath.Join(top, "benchmarks", "bots"): want,
		filepath.Join(top, "elsewhere"):          "",
	}
	for out, w := range cases {
		if got := strengthFileFor(top, out); got != w {
			t.Errorf("out %q: %q, want %q", out, got, w)
		}
	}
}
