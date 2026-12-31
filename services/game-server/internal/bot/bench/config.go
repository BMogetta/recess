package bench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/recess/game-server/internal/bot"
)

// Anchor configuration names. Every run includes both, so ratings from
// different runs share a reference: the random bot is pinned at 0.
const (
	AnchorRandom = "random"
	AnchorGreedy = "greedy"
)

// Configuration kinds.
const (
	KindRandom = "random" // uniform random legal move
	KindGreedy = "greedy" // one-ply lookahead over uniform random playouts
	KindBot    = "bot"    // the game's real bot: IS-MCTS or its Decider
)

// Config is a run's configuration file.
type Config struct {
	// Deals per pairing. A head-to-head pairing plays each deal twice
	// with the seats swapped; a cooperative configuration plays each deal
	// once at a full table.
	Deals int `json:"deals"`
	// Seed is the run seed every game and bot seed derives from.
	Seed int64 `json:"seed"`
	// Settings override the game's default room settings.
	Settings map[string]string `json:"settings,omitempty"`
	// TableSize is the seat count of a cooperative table; zero means the
	// game's default.
	TableSize int `json:"table_size,omitempty"`
	// Bootstrap is the number of bootstrap resamples behind each
	// confidence interval; zero means 1000.
	Bootstrap int `json:"bootstrap,omitempty"`
	// Configurations are the bots to compare, besides the anchors.
	Configurations []ConfigEntry `json:"configurations"`
	// Mistakes, when set, runs the mistake analysis (head-to-head games
	// only).
	Mistakes *MistakeConfig `json:"mistakes,omitempty"`
	// Panel, when set, names the configurations (anchors included) every
	// other one plays: only pairs with at least one panel member meet,
	// instead of every pair. A sweep of many configurations then costs
	// games in proportion to its size, not its square, and each one is
	// rated against the same fixed opponents. Head-to-head games only.
	Panel []string `json:"panel,omitempty"`
}

// ConfigEntry is one configuration as written in the file: a base profile
// plus parameters. A parameter given as a list or a range is a sweep and
// expands into one configuration per value (the cartesian product when
// several parameters sweep).
type ConfigEntry struct {
	Name    string                     `json:"name"`
	Profile string                     `json:"profile"`
	Params  map[string]json.RawMessage `json:"params,omitempty"`
}

// Range is a sweep written as {"from": 100, "to": 1000, "step": 300}, both
// ends included. With "factor" instead of "step" the values grow
// geometrically, which suits search budgets.
type Range struct {
	From   float64 `json:"from"`
	To     float64 `json:"to"`
	Step   float64 `json:"step,omitempty"`
	Factor float64 `json:"factor,omitempty"`
}

// Configuration is one resolved bot of a run.
type Configuration struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Group is the entry a sweep expanded from; configurations of one
	// group form one curve in the search budget chart.
	Group   string `json:"group,omitempty"`
	Profile string `json:"profile,omitempty"`
	// Params are the values the configuration sets on top of its profile.
	Params Values `json:"params,omitempty"`
	// Effective is the search configuration the bot plays with.
	Effective *Effective `json:"effective,omitempty"`
}

// Effective is what a bot configuration resolves to.
type Effective struct {
	Iterations       int     `json:"iterations"`
	Determinizations int     `json:"determinizations"`
	ExplorationC     float64 `json:"exploration_c"`
	Aggressiveness   float64 `json:"aggressiveness"`
	RiskAversion     float64 `json:"risk_aversion"`
	// Left out at 0, so results from before the final-choice axes read as
	// what they played: the most visited move, no root-level style.
	Temperature float64 `json:"temperature,omitempty"`
	StyleMargin float64 `json:"style_margin,omitempty"`
	// Forgetting is 1 - memory. It is left out at zero, so runs recorded
	// before the memory axis read as full memory, which is what they
	// played with.
	Forgetting float64 `json:"forgetting,omitempty"`
	// TiltSensitivity is left out at zero, so runs recorded before the
	// tilt axis read as never tilting, which is what they played with.
	TiltSensitivity float64 `json:"tilt_sensitivity,omitempty"`
}

// ParseConfig decodes a configuration file, rejecting unknown fields.
func ParseConfig(raw []byte) (Config, error) {
	var c Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("bench: parse config: %w", err)
	}
	return c, nil
}

// maxSweep caps the configurations one entry may expand into, so a typo in
// a range does not schedule millions of games.
const maxSweep = 64

// Resolve validates c against g and returns the run's configurations: the
// two anchors first, then every entry expanded, in file order.
func Resolve(g Game, c Config) ([]Configuration, error) {
	if c.Deals <= 0 {
		return nil, errors.New("bench: deals must be positive")
	}
	if c.Bootstrap < 0 {
		return nil, errors.New("bench: bootstrap must not be negative")
	}
	if c.TableSize != 0 && !g.Cooperative {
		return nil, fmt.Errorf("bench: table_size applies only to cooperative games, not %s", g.Game.ID())
	}
	if c.Mistakes != nil {
		if _, _, err := c.Mistakes.validate(g); err != nil {
			return nil, err
		}
	}
	// A setting the game does not read would be recorded as if it had
	// been played.
	for k := range c.Settings {
		if _, ok := g.Settings[k]; !ok {
			return nil, fmt.Errorf("bench: game %s reads no setting %q", g.Game.ID(), k)
		}
	}
	out := []Configuration{
		{Name: AnchorRandom, Kind: KindRandom},
		{Name: AnchorGreedy, Kind: KindGreedy},
	}
	seen := map[string]bool{AnchorRandom: true, AnchorGreedy: true}
	for _, e := range c.Configurations {
		expanded, err := expand(g, e)
		if err != nil {
			return nil, err
		}
		for _, cfg := range expanded {
			if seen[cfg.Name] {
				return nil, fmt.Errorf("bench: duplicate configuration name %q", cfg.Name)
			}
			seen[cfg.Name] = true
			out = append(out, cfg)
		}
	}
	if len(out) < 3 {
		return nil, errors.New("bench: the config lists no configurations")
	}
	if len(c.Panel) > 0 {
		if g.Cooperative {
			return nil, fmt.Errorf("bench: panel applies only to head-to-head games, not %s", g.Game.ID())
		}
		inPanel := map[string]bool{}
		for _, name := range c.Panel {
			if !seen[name] {
				return nil, fmt.Errorf("bench: panel names %q, which is not a configuration", name)
			}
			if inPanel[name] {
				return nil, fmt.Errorf("bench: panel names %q twice", name)
			}
			inPanel[name] = true
		}
	}
	return out, nil
}

// PanelIndices returns the positions in cfgs of the configurations panel
// names, skipping names it does not hold (Resolve rejects those).
func PanelIndices(cfgs []Configuration, panel []string) []int {
	out := make([]int, 0, len(panel))
	for _, name := range panel {
		for i, c := range cfgs {
			if c.Name == name {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

func expand(g Game, e ConfigEntry) ([]Configuration, error) {
	if e.Name == "" || strings.ContainsAny(e.Name, "@,=") {
		return nil, fmt.Errorf("bench: configuration name %q must be non-empty and contain no '@', ',' or '='", e.Name)
	}
	if _, ok := bot.Profiles[e.Profile]; !ok {
		return nil, fmt.Errorf("bench: configuration %q: unknown profile %q", e.Name, e.Profile)
	}
	names := make([]string, 0, len(e.Params))
	for name := range e.Params {
		names = append(names, name)
	}
	sort.Strings(names)

	axes := make([][]float64, len(names))
	sweeping := false
	for i, name := range names {
		p, ok := g.Param(name)
		if !ok {
			return nil, fmt.Errorf("bench: configuration %q: game %s declares no parameter %q (declared: %s)",
				e.Name, g.Game.ID(), name, declared(g))
		}
		vals, err := paramValues(e.Params[name])
		if err != nil {
			return nil, fmt.Errorf("bench: configuration %q: parameter %s: %w", e.Name, name, err)
		}
		for _, v := range vals {
			if err := checkValue(p, v); err != nil {
				return nil, fmt.Errorf("bench: configuration %q: %w", e.Name, err)
			}
		}
		if len(vals) > 1 {
			sweeping = true
		}
		axes[i] = vals
	}

	combos := [][]float64{{}}
	for _, axis := range axes {
		next := make([][]float64, 0, len(combos)*len(axis))
		for _, c := range combos {
			for _, v := range axis {
				next = append(next, append(append([]float64{}, c...), v))
			}
		}
		combos = next
		if len(combos) > maxSweep {
			return nil, fmt.Errorf("bench: configuration %q expands into more than %d configurations", e.Name, maxSweep)
		}
	}

	out := make([]Configuration, 0, len(combos))
	for _, combo := range combos {
		values := Values{}
		var label []string
		for i, name := range names {
			values[name] = combo[i]
			if len(axes[i]) > 1 {
				label = append(label, name+"="+formatValue(combo[i]))
			}
		}
		name := e.Name
		if sweeping {
			name += "@" + strings.Join(label, ",")
		}
		cfg, err := BotConfig(g, e.Profile, values)
		if err != nil {
			return nil, err
		}
		out = append(out, Configuration{
			Name:    name,
			Kind:    KindBot,
			Group:   e.Name,
			Profile: e.Profile,
			Params:  values,
			Effective: &Effective{
				Iterations:       cfg.Iterations,
				Determinizations: cfg.Determinizations,
				ExplorationC:     cfg.ExplorationC,
				Aggressiveness:   cfg.Personality.Aggressiveness,
				RiskAversion:     cfg.Personality.RiskAversion,
				Temperature:      cfg.Personality.Temperature,
				StyleMargin:      cfg.Personality.StyleMargin,
				Forgetting:       cfg.Personality.Forgetting,
				TiltSensitivity:  cfg.Personality.TiltSensitivity,
			},
		})
	}
	return out, nil
}

// BotConfig returns the bot configuration of profile with values applied.
// The think time cap is lifted: the benchmark measures strength, not the
// speed of the machine it runs on.
func BotConfig(g Game, profile string, values Values) (bot.BotConfig, error) {
	p, ok := bot.Profiles[profile]
	if !ok {
		return bot.BotConfig{}, fmt.Errorf("bench: unknown profile %q", profile)
	}
	cfg := bot.BotConfig{
		Iterations:       p.Iterations,
		Determinizations: p.Determinizations,
		ExplorationC:     p.ExplorationC,
		MaxThinkTime:     unboundedThink,
		Personality:      p,
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		param, ok := g.Param(name)
		if !ok {
			return bot.BotConfig{}, fmt.Errorf("bench: game %s declares no parameter %q", g.Game.ID(), name)
		}
		if param.Apply != nil {
			param.Apply(&cfg, values[name])
		}
	}
	return cfg, nil
}

func declared(g Game) string {
	if len(g.Params) == 0 {
		return "none"
	}
	names := make([]string, len(g.Params))
	for i, p := range g.Params {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

func checkValue(p Param, v float64) error {
	if math.IsNaN(v) || v < p.Min || v > p.Max {
		return fmt.Errorf("parameter %s = %v is outside [%v, %v]", p.Name, v, p.Min, p.Max)
	}
	if p.Integer && v != math.Trunc(v) {
		return fmt.Errorf("parameter %s = %v must be an integer", p.Name, v)
	}
	return nil
}

// paramValues decodes a parameter: a number, a list of numbers or a Range.
func paramValues(raw json.RawMessage) ([]float64, error) {
	var single float64
	if err := json.Unmarshal(raw, &single); err == nil {
		return []float64{single}, nil
	}
	var list []float64
	if err := json.Unmarshal(raw, &list); err == nil {
		if len(list) == 0 {
			return nil, errors.New("empty list")
		}
		return list, nil
	}
	var r Range
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, errors.New("want a number, a list of numbers or {from, to, step | factor}")
	}
	return r.values()
}

func (r Range) values() ([]float64, error) {
	switch {
	case r.To < r.From:
		return nil, errors.New("range: to is below from")
	case (r.Step > 0) == (r.Factor > 0):
		return nil, errors.New("range: set exactly one of step (> 0) or factor (> 1)")
	case r.Factor > 0 && (r.Factor <= 1 || r.From <= 0):
		return nil, errors.New("range: factor must be > 1 and from > 0")
	}
	var out []float64
	// The tolerance keeps a float step from dropping the last value.
	limit := r.To + 1e-9*math.Max(1, math.Abs(r.To))
	for i := 0; ; i++ {
		v := r.From + float64(i)*r.Step
		if r.Factor > 0 {
			v = r.From * math.Pow(r.Factor, float64(i))
		}
		if v > limit {
			break
		}
		if len(out) == maxSweep {
			return nil, fmt.Errorf("range: more than %d values", maxSweep)
		}
		out = append(out, roundValue(v))
	}
	return out, nil
}

// roundValue drops float noise (0.30000000000000004) so names and JSON stay
// readable.
func roundValue(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	return r
}

func formatValue(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
