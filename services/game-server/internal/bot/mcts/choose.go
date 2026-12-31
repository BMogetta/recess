package mcts

import (
	"math"
	"math/rand"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// minVisitShare is the smallest share of the robust child's visits a root
// move needs to be a candidate for temperature or style. A move UCB1 barely
// tried has a value that is mostly the noise of a few rollouts; letting it
// in would turn a lucky rollout into a likely pick.
const minVisitShare = 0.1

// candidate is one root move as the final choice sees it.
type candidate struct {
	move   bot.BotMove
	visits int
	value  float64 // mean result for the searching player, in [0, 1]
	style  float64 // style preference in [-1, 1]; 0 without style
}

// chooseFinal applies temperature and root-level style to the root's
// statistics. robust is the index of the most visited child (the first one
// in cands order on a tie), which is the choice at temperature 0 without
// style.
//
// Each candidate gets a utility: its value, capped at the robust child's
// (a less visited move whose mean is higher is not trusted above the move
// the search settled on), plus margin times its style preference. With
// temperature 0 the move of highest utility wins, ties going to more visits
// and then to the earlier move, so without style the robust child always
// wins. Otherwise the move is drawn with probability proportional to
// exp((utility - best utility) / temperature): a softmax over values rather
// than over visit counts, so the temperature is in expected-result points
// and means the same at every search budget. Only candidates with at least
// minVisitShare of the robust child's visits take part.
//
// uniform is called once, and only when the choice samples.
func chooseFinal(cands []candidate, robust int, temperature, margin float64, uniform func() float64) bot.BotMove {
	ref := cands[robust]
	floor := minVisitShare * float64(ref.visits)
	util := make([]float64, len(cands))
	for i, c := range cands {
		util[i] = math.Inf(-1)
		if float64(c.visits) >= floor {
			util[i] = math.Min(c.value, ref.value) + margin*c.style
		}
	}
	best := robust
	for i, c := range cands {
		b := cands[best]
		if util[i] > util[best] || (util[i] == util[best] && (c.visits > b.visits || (c.visits == b.visits && i < best))) {
			best = i
		}
	}
	if temperature <= 0 {
		return cands[best].move
	}
	weights := make([]float64, len(cands))
	total := 0.0
	for i := range cands {
		if math.IsInf(util[i], -1) {
			continue
		}
		weights[i] = math.Exp((util[i] - util[best]) / temperature)
		total += weights[i]
	}
	r := uniform() * total
	for i, w := range weights {
		if w == 0 {
			continue
		}
		if r < w {
			return cands[i].move
		}
		r -= w
	}
	// Rounding left r at the top end: the last candidate drawn is the one.
	for i := len(weights) - 1; i >= 0; i-- {
		if weights[i] > 0 {
			return cands[i].move
		}
	}
	return cands[best].move
}

// stylePreference combines a move's style signals with the personality, in
// [-1, 1]: Aggressiveness above 0.5 favours attacking moves and below 0.5
// building ones, RiskAversion below 0.5 favours risky moves and above 0.5
// safe ones. The two coefficients have fixed signs and each signal is in
// [0, 1], so preferences of two moves differ by at most 1 and the final
// choice gives up at most StyleMargin for style.
func stylePreference(s bot.MoveStyle, p bot.PersonalityProfile) float64 {
	clamp := func(v float64) float64 { return math.Max(0, math.Min(1, v)) }
	return ((2*p.Aggressiveness-1)*clamp(s.Attack) + (1-2*p.RiskAversion)*clamp(s.Risk)) / 2
}

// finalMove picks the move to play from the grown tree: the robust child
// at temperature 0 without style, otherwise chooseFinal over the root's
// visited moves. It returns "" when no root move was visited. Before the
// choice it feeds the robust child's value, the bot's win estimate, to its
// tilt (when that child has bot.TiltMinVisits), so a drop since the last
// decision already warms this one.
func finalMove(rootNode *node, root bot.BotGameState, actor engine.PlayerID, rootMoves []bot.BotMove,
	adapter bot.BotAdapter, cfg bot.BotConfig,
) bot.BotMove {
	best := rootNode.mostVisited(actor, rootMoves)
	if best == nil {
		return ""
	}
	if best.visits >= bot.TiltMinVisits {
		cfg.ObserveWinEstimate(best.wins / float64(best.visits))
	}
	temperature := cfg.MoveTemperature()
	margin := cfg.Personality.StyleMargin
	styler, hasStyle := adapter.(bot.Styler)
	if margin <= 0 || !hasStyle {
		margin = 0
	}
	if (temperature <= 0 && margin == 0) || best.visits == 0 {
		return best.move
	}

	var cands []candidate
	robust := -1
	for _, m := range rootMoves {
		c := rootNode.child(actor, m)
		if c == nil || c.visits == 0 {
			continue
		}
		if c == best {
			robust = len(cands)
		}
		cands = append(cands, candidate{move: m, visits: c.visits, value: c.wins / float64(c.visits)})
	}
	if margin > 0 {
		moves := make([]bot.BotMove, len(cands))
		for i, c := range cands {
			moves[i] = c.move
		}
		if styles := styler.MoveStyles(root, moves); len(styles) == len(cands) {
			for i := range cands {
				cands[i].style = stylePreference(styles[i], cfg.Personality)
			}
		}
	}
	uniform := rand.Float64
	if src, ok := adapter.(bot.RandomSource); ok {
		uniform = src.Float64
	}
	return chooseFinal(cands, robust, temperature, margin, uniform)
}
