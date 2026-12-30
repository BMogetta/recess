package main

import (
	"testing"
	"time"
)

func TestLoadMatchmakerConfig(t *testing.T) {
	cases := []struct {
		name       string
		tick       string
		spread     string
		wantTick   time.Duration
		wantSpread bool
	}{
		{"defaults", "", "", defaultTickInterval, false},
		{"valid", "1s", "20", time.Second, true},
		{"zero spread is valid", "2s", "0", 2 * time.Second, true},
		{"zero tick keeps default", "0s", "", defaultTickInterval, false},
		{"negative tick keeps default", "-1s", "", defaultTickInterval, false},
		{"malformed tick keeps default", "soon", "", defaultTickInterval, false},
		{"negative spread ignored", "", "-5", defaultTickInterval, false},
		{"NaN spread ignored", "", "NaN", defaultTickInterval, false},
		{"Inf spread ignored", "", "+Inf", defaultTickInterval, false},
		{"malformed spread ignored", "", "fast", defaultTickInterval, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MATCHMAKER_TICK_INTERVAL", tc.tick)
			t.Setenv("MATCHMAKER_SPREAD_PER_SEC", tc.spread)
			tick, opts := loadMatchmakerConfig()
			if tick != tc.wantTick {
				t.Errorf("tick = %s, want %s", tick, tc.wantTick)
			}
			if got := len(opts) == 1; got != tc.wantSpread {
				t.Errorf("spread option set = %v, want %v", got, tc.wantSpread)
			}
		})
	}
}
