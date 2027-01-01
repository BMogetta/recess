package bench_test

import (
	"slices"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench"
)

func paramNames(ps []bench.Param) []string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = p.Name
	}
	return names
}

// The heuristic games set only the personality weights, and the weights
// write the profile fields their adapters read.
func TestWeightParams(t *testing.T) {
	for _, id := range []string{"bureaucracy", "forgedprovenance"} {
		if got := paramNames(lookup(t, id).Params); !slices.Equal(got, []string{"aggressiveness", "risk_aversion"}) {
			t.Errorf("%s params = %v", id, got)
		}
	}
	if got := paramNames(bench.PersonalityParams()); !slices.Equal(got, []string{"aggressiveness", "risk_aversion", "style_margin"}) {
		t.Errorf("PersonalityParams = %v", got)
	}

	var cfg bot.BotConfig
	for _, p := range bench.WeightParams() {
		p.Apply(&cfg, 0.25)
	}
	if cfg.Personality.Aggressiveness != 0.25 || cfg.Personality.RiskAversion != 0.25 {
		t.Errorf("weights not applied: %+v", cfg.Personality)
	}
}
