package bench

import (
	"fmt"

	"github.com/recess/game-server/internal/bot/arena"
)

// Metric is a behaviour metric a game reports, to show how configurations
// play and not only how well. It is a ratio of counters summed over every
// seat a configuration played: the sum of Num over the sum of Den, or over
// the number of games when Den is empty.
type Metric struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Num   string `json:"num"`
	Den   string `json:"den,omitempty"`
	// Percent shows the value as a percentage (a share).
	Percent bool `json:"percent,omitempty"`
}

// Counts are the counters one move adds: Mover for the seat that moved, All
// for every seat (a round starting, say).
type Counts struct {
	Mover, All map[string]float64
}

// BehaviourStats is one configuration's behaviour metrics. A metric whose
// denominator stayed at zero is left out of Values.
type BehaviourStats struct {
	Name   string             `json:"name"`
	Games  int                `json:"games"`
	Values map[string]float64 `json:"values,omitempty"`
}

// validateMetrics checks a game's metric declarations.
func validateMetrics(id string, ms []Metric) error {
	seen := map[string]bool{}
	for _, m := range ms {
		if m.Name == "" || m.Label == "" || m.Num == "" {
			return fmt.Errorf("bench: game %s: a metric needs a name, a label and a numerator", id)
		}
		if seen[m.Name] {
			return fmt.Errorf("bench: game %s: duplicate metric %q", id, m.Name)
		}
		seen[m.Name] = true
	}
	return nil
}

// countMove adds the counters of ev to counters, one map per seat.
func countMove(count func(arena.MoveEvent) Counts, ev arena.MoveEvent, seat int, counters []map[string]float64) {
	c := count(ev)
	for k, v := range c.Mover {
		counters[seat][k] += v
	}
	for k, v := range c.All {
		for s := range counters {
			counters[s][k] += v
		}
	}
}

// analyzeBehaviour fills res.Behaviour from the counters in res.Games and
// the metric definitions in res.Metrics.
func analyzeBehaviour(res *Result, index map[string]int) {
	res.Behaviour = nil
	if len(res.Metrics) == 0 {
		return
	}
	n := len(res.Configurations)
	sums := make([]map[string]float64, n)
	games := make([]int, n)
	for i := range sums {
		sums[i] = map[string]float64{}
	}
	for _, g := range res.Games {
		if len(g.Counters) != len(g.Seats) {
			continue
		}
		for s, name := range g.Seats {
			i := index[name]
			games[i]++
			for k, v := range g.Counters[s] {
				sums[i][k] += v
			}
		}
	}
	res.Behaviour = make([]BehaviourStats, n)
	for i, c := range res.Configurations {
		b := BehaviourStats{Name: c.Name, Games: games[i]}
		for _, m := range res.Metrics {
			den := float64(games[i])
			if m.Den != "" {
				den = sums[i][m.Den]
			}
			if den == 0 {
				continue
			}
			if b.Values == nil {
				b.Values = map[string]float64{}
			}
			b.Values[m.Name] = round4(sums[i][m.Num] / den)
		}
		res.Behaviour[i] = b
	}
}
