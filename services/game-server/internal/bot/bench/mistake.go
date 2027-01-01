package bench

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/bench/stats"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// MistakeConfig sets up the mistake analysis: a reference evaluator (an
// IS-MCTS search of the same game with a high budget) values the decisions
// bots make, and the mistake of a decision is the value the reference
// gives its own best move minus the value it gives the chosen one.
type MistakeConfig struct {
	// Profile is the reference's base profile. Its personality weights
	// steer the adapter's rollouts, so a neutral profile (medium) keeps the
	// reference from favouring one style.
	Profile string `json:"profile"`
	// Iterations is the budget of each reference search. It should be well
	// above the strongest configuration's.
	Iterations       int     `json:"iterations"`
	Determinizations int     `json:"determinizations,omitempty"`
	ExplorationC     float64 `json:"exploration_c,omitempty"`
	// Every evaluates one decision in Every of each seat (the first at a
	// per-seat offset drawn from the seed); zero or one means every
	// decision.
	Every int `json:"every,omitempty"`
	// GameFraction evaluates that share of the games, picked by deal and
	// pairing so both games of a mirrored pair are in or out together;
	// zero means every game.
	GameFraction float64 `json:"game_fraction,omitempty"`
}

// MistakeThresholds are the mistake sizes whose exceedance share every
// configuration reports. Changing them changes the results file.
var MistakeThresholds = []float64{0.05, 0.15, 0.30}

// MistakeSample is one evaluated decision. Values are the reference's
// estimate of the mover's expected result in [0, 1]: its win probability
// where rollouts reach the end of the game, the adapter's evaluation where
// the adapter cuts rollouts short.
type MistakeSample struct {
	Seat int `json:"seat"`
	Ply  int `json:"ply"`
	// Moves is the number of the reference's candidate moves; a decision
	// with one, which the bot played, is not evaluated. Outside is set
	// when the bot played a legal move the reference's adapter pruned from
	// its candidates.
	Moves   int  `json:"moves"`
	Outside bool `json:"outside,omitempty"`
	// Agree is set when the bot played the reference's best move. Best and
	// Chosen are then both the first search's value of that move (biased
	// upwards by its selection); otherwise each comes from a search
	// restricted to that move. Only differences of restricted values carry
	// information about mistakes.
	Agree  bool    `json:"agree,omitempty"`
	Best   float64 `json:"best"`
	Chosen float64 `json:"chosen"`
}

// Loss is the mistake size: zero when the bot agreed with the reference or
// the reference valued the chosen move at least as high as its own pick.
func (m MistakeSample) Loss() float64 {
	if m.Agree {
		return 0
	}
	return math.Max(0, m.Best-m.Chosen)
}

// MistakeStats is one configuration's mistake distribution.
type MistakeStats struct {
	Name string `json:"name"`
	// Samples is the number of evaluated decisions, Games the number of
	// games they come from.
	Samples int `json:"samples"`
	Games   int `json:"games"`
	// AgreeRate is the share of decisions where the bot played the
	// reference's best move.
	AgreeRate float64 `json:"agree_rate"`
	Mean      float64 `json:"mean"`
	// MeanLow and MeanHigh bound the mean by a bootstrap over games.
	MeanLow  float64 `json:"mean_low"`
	MeanHigh float64 `json:"mean_high"`
	// SignedMean is the mean of Best - Chosen without the clip at 0
	// (agreements count 0), with its bootstrap interval. Clipping turns the
	// noise of near ties into positive mistakes, so Mean is biased upwards
	// by roughly the noise floor times the disagreement rate; SignedMean
	// is not, and the gap between the two shows how much of Mean is noise.
	SignedMean float64 `json:"signed_mean"`
	SignedLow  float64 `json:"signed_low"`
	SignedHigh float64 `json:"signed_high"`
	Median     float64 `json:"median"`
	P90        float64 `json:"p90"`
	Max        float64 `json:"max"`
	// Over[k] is the share of decisions whose mistake is at least
	// MistakeThresholds[k].
	Over []float64 `json:"over"`
}

// validate checks c for g and returns the reference's bot configuration
// and parameter values.
func (c MistakeConfig) validate(g Game) (bot.BotConfig, Values, error) {
	if g.Cooperative {
		// IS-MCTS scores every other seat as an opponent, which is wrong
		// at a cooperative table.
		return bot.BotConfig{}, nil, fmt.Errorf("bench: mistakes: %s is cooperative; the reference search assumes opponents", g.Game.ID())
	}
	switch {
	case c.Iterations < 1:
		return bot.BotConfig{}, nil, errors.New("bench: mistakes: iterations must be at least 1")
	case c.Determinizations < 0 || c.ExplorationC < 0 || c.Every < 0:
		return bot.BotConfig{}, nil, errors.New("bench: mistakes: determinizations, exploration_c and every must not be negative")
	case math.IsNaN(c.GameFraction) || c.GameFraction < 0 || c.GameFraction > 1:
		return bot.BotConfig{}, nil, errors.New("bench: mistakes: game_fraction must be in [0, 1]")
	}
	values := Values{"iterations": float64(c.Iterations)}
	if c.Determinizations > 0 {
		values["determinizations"] = float64(c.Determinizations)
	}
	if c.ExplorationC > 0 {
		values["exploration_c"] = c.ExplorationC
	}
	for name, v := range values {
		p, ok := g.Param(name)
		if !ok {
			return bot.BotConfig{}, nil, fmt.Errorf("bench: mistakes: game %s declares no parameter %q", g.Game.ID(), name)
		}
		if err := checkValue(p, v); err != nil {
			return bot.BotConfig{}, nil, fmt.Errorf("bench: mistakes: %w", err)
		}
	}
	cfg, err := BotConfig(g, c.Profile, values)
	if err != nil {
		return bot.BotConfig{}, nil, fmt.Errorf("bench: mistakes: %w", err)
	}
	return cfg, values, nil
}

// Resolved returns c with the determinizations and exploration constant the
// reference actually searches with (the profile's when c leaves them out),
// so a results file records its reference even if the profile changes.
func (c MistakeConfig) Resolved(g Game) (MistakeConfig, error) {
	cfg, _, err := c.validate(g)
	if err != nil {
		return MistakeConfig{}, err
	}
	c.Determinizations, c.ExplorationC = cfg.Determinizations, cfg.ExplorationC
	return c, nil
}

// unitInterval maps a derived seed to [0, 1).
func unitInterval(seed int64) float64 { return float64(seed) / (1 << 63) }

// gameSampled reports whether the mistake analysis evaluates a game. The
// draw depends on the deal and the pairing, not on the seat order, so both
// games of a mirrored pair share it.
func gameSampled(c *MistakeConfig, seed int64, gameID string, names []string, deal int) bool {
	if c == nil {
		return false
	}
	if c.GameFraction == 0 || c.GameFraction >= 1 {
		return true
	}
	pair := append([]string(nil), names...)
	sort.Strings(pair)
	return unitInterval(DeriveSeed(seed, "mistake-game", gameID, strings.Join(pair, "\x01"), itoa(deal))) < c.GameFraction
}

// moveOffset is the per-seat decision index, modulo Every, whose decisions
// the analysis evaluates. A fixed offset would always skip the same moves
// of the game (a seat's first decision, say).
func moveOffset(c *MistakeConfig, seed int64, parts ...string) int {
	if c == nil || c.Every <= 1 {
		return 0
	}
	return int(DeriveSeed(seed, append([]string{"mistake-move"}, parts...)...) % int64(c.Every))
}

// moveSampled reports whether a seat's decision number k (from 0) is
// evaluated.
func moveSampled(c *MistakeConfig, offset, k int) bool {
	if c.Every <= 1 {
		return true
	}
	return k%c.Every == offset
}

// canonical re-encodes a move payload, so moves built by hand and moves
// that went through a JSON round trip compare equal.
func canonical(m bot.BotMove) (bot.BotMove, error) {
	p, err := m.Payload()
	if err != nil {
		return "", err
	}
	return bot.MoveFromPayload(p)
}

// evaluateDecision values one decision with the reference. newAdapter must
// return a fresh adapter with the same seed on every call, so every search
// is reproducible. (The streams of two searches diverge after their first
// rollout, so they share little noise: each value keeps its own.)
//
// The first search finds the reference's best move. When the bot played
// it, the decision agrees and its mistake is zero. Otherwise both moves are
// valued again, each by a search whose root may play only that move, with
// the full budget: the first search's value of a move it rarely visited
// would be noisy, and its value of the move it picked is biased upwards by
// that very pick. ok is false for a decision with a single candidate move.
//
// The reference's candidates are its adapter's ValidMoves, which an adapter
// may prune to the moves its heuristic ranks best. A move outside them
// (played by a bot whose personality ranks moves differently, or by an
// anchor) is still valued by a restricted search, and marked Outside.
func evaluateDecision(ctx context.Context, newAdapter func() bot.BotAdapter, cfg bot.BotConfig,
	view engine.GameState, player engine.PlayerID, payload map[string]any,
) (sample MistakeSample, ok bool, err error) {
	root := bot.NewBotState(view)
	legal := newAdapter().ValidMoves(root)
	if len(legal) == 0 {
		return MistakeSample{}, false, nil
	}
	want, err := bot.MoveFromPayload(payload)
	if err != nil {
		return MistakeSample{}, false, err
	}
	chosen := want
	outside := true
	for _, m := range legal {
		if c, err := canonical(m); err == nil && c == want {
			chosen, outside = m, false
			break
		}
	}
	if len(legal) == 1 && !outside {
		return MistakeSample{}, false, nil
	}
	sample = MistakeSample{Moves: len(legal), Outside: outside}
	all, err := mcts.Evaluate(ctx, root, player, newAdapter(), cfg, nil)
	if err != nil {
		return MistakeSample{}, false, err
	}
	if len(all) == 0 {
		return MistakeSample{}, false, errors.New("mistakes: the reference search visited no move")
	}
	best := all[0]
	if best.Move == chosen {
		sample.Agree = true
		sample.Best, sample.Chosen = round4(best.Value), round4(best.Value)
		return sample, true, nil
	}
	value := func(m bot.BotMove) (float64, error) {
		st, err := mcts.Evaluate(ctx, root, player, newAdapter(), cfg, []bot.BotMove{m})
		if err != nil {
			return 0, err
		}
		if len(st) == 0 {
			return 0, fmt.Errorf("mistakes: the restricted search never played %s", m)
		}
		return st[0].Value, nil
	}
	if sample.Best, err = value(best.Move); err != nil {
		return MistakeSample{}, false, err
	}
	if sample.Chosen, err = value(chosen); err != nil {
		return MistakeSample{}, false, err
	}
	sample.Best, sample.Chosen = round4(sample.Best), round4(sample.Chosen)
	return sample, true, nil
}

// analyzeMistakes fills res.Mistakes from the samples in res.Games.
func analyzeMistakes(res *Result, index map[string]int) {
	res.Mistakes = nil
	n := len(res.Configurations)
	losses := make([][]float64, n)
	// Bootstrap clusters: both games of a mirrored pair share a deal and
	// are sampled together, so the cluster is the pairing and deal, not the
	// game. Clusters keep the order of their first game.
	clusters := make([][][]float64, n)
	signed := make([][][]float64, n)
	clusterOf := make([]map[string]int, n)
	games := make([]map[int]bool, n)
	agree := make([]int, n)
	found := false
	for gi, g := range res.Games {
		// A table of more than two seats repeats each configuration; the
		// cluster is the pairing, so each name counts once.
		pair := append([]string(nil), g.Seats...)
		sort.Strings(pair)
		pair = slices.Compact(pair)
		key := strings.Join(pair, "\x01") + "\x00" + itoa(g.Deal)
		for _, m := range g.Mistakes {
			if m.Seat < 0 || m.Seat >= len(g.Seats) {
				continue
			}
			i := index[g.Seats[m.Seat]]
			if clusterOf[i] == nil {
				clusterOf[i], games[i] = map[string]int{}, map[int]bool{}
			}
			k, ok := clusterOf[i][key]
			if !ok {
				k = len(clusters[i])
				clusterOf[i][key] = k
				clusters[i] = append(clusters[i], nil)
				signed[i] = append(signed[i], nil)
			}
			d := 0.0
			if !m.Agree {
				d = m.Best - m.Chosen
			}
			losses[i] = append(losses[i], m.Loss())
			clusters[i][k] = append(clusters[i][k], m.Loss())
			signed[i][k] = append(signed[i][k], d)
			games[i][gi] = true
			if m.Agree {
				agree[i]++
			}
			found = true
		}
	}
	if !found {
		return
	}
	res.Mistakes = make([]MistakeStats, n)
	for i, c := range res.Configurations {
		ms := MistakeStats{Name: c.Name, Samples: len(losses[i]), Games: len(games[i]), Over: make([]float64, len(MistakeThresholds))}
		if ms.Samples > 0 {
			mean, lo, hi := stats.ClusterMeanInterval(clusters[i], res.Model.Bootstrap, CILevel,
				DeriveSeed(res.Seed, "mistakes", res.Game, c.Name))
			ms.Mean, ms.MeanLow, ms.MeanHigh = round4(mean), round4(lo), round4(hi)
			mean, lo, hi = stats.ClusterMeanInterval(signed[i], res.Model.Bootstrap, CILevel,
				DeriveSeed(res.Seed, "mistakes-signed", res.Game, c.Name))
			ms.SignedMean, ms.SignedLow, ms.SignedHigh = round4(mean), round4(lo), round4(hi)
			ms.AgreeRate = round3(float64(agree[i]) / float64(ms.Samples))
			ms.Median = round4(stats.Quantile(losses[i], 0.5))
			ms.P90 = round4(stats.Quantile(losses[i], 0.9))
			for _, l := range losses[i] {
				ms.Max = math.Max(ms.Max, l)
				for k, t := range MistakeThresholds {
					// The epsilon keeps a loss that rounds to a threshold
					// on the side it was meant to be.
					if l >= t-1e-9 {
						ms.Over[k]++
					}
				}
			}
			ms.Max = round4(ms.Max)
			for k := range ms.Over {
				ms.Over[k] = round3(ms.Over[k] / float64(ms.Samples))
			}
		}
		res.Mistakes[i] = ms
	}
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }
