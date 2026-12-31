package bureaucracy

import (
	"math/rand"
	"slices"
)

// The bot policy (docs/games/bureaucracy.md section 12). It reads only one
// player's filtered view: its own hand, every Liability Tray, the
// declarations of the round and the card in flight when it chose it or
// looked at it.

// style holds the personality weights the policy reads.
type style struct {
	// bluff is the chance of declaring a type other than the card's.
	bluff float64
	// pass is the chance of passing an uncertain card on instead of judging.
	pass float64
}

func styleFor(aggressiveness, riskAversion float64) style {
	return style{
		bluff: 0.25 + 0.4*clamp01(aggressiveness),
		pass:  0.2 + 0.5*clamp01(riskAversion),
	}
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

// honesty is the prior the policy gives any declaration of being true.
const honesty = 0.5

// confident is how far from even a verdict estimate must be for the policy
// to judge without considering a pass.
const confident = 0.3

// unseen counts, per type, the cards me cannot place: every card that is
// not in its hand, in a tray or the card in flight it has seen.
func unseen(w *wireState, me string) [numTypes]int {
	var u [numTypes]int
	for t := range u {
		u[t] = copiesPerType
	}
	for _, c := range w.Hands[me] {
		u[typeOf(c.ID)]--
	}
	for _, tray := range w.Trays {
		for _, c := range tray {
			u[typeOf(c.ID)]--
		}
	}
	if w.Round != nil && w.Round.Card != nil {
		u[typeOf(w.Round.Card.ID)]--
	}
	for t := range u {
		u[t] = max(u[t], 0)
	}
	return u
}

// truthChance estimates the chance that a declaration of type d is true,
// from how many cards of d me cannot place: a liar names any other type.
func truthChance(u [numTypes]int, d int) float64 {
	total := 0
	for _, n := range u {
		total += n
	}
	if total == 0 || u[d] == 0 {
		return 0
	}
	q := float64(u[d]) / float64(total)
	yes := honesty * q
	no := (1 - honesty) * (1 - q) / float64(numTypes-1)
	return yes / (yes + no)
}

// decide returns the policy's action for me, the player to act in w.
func decide(w *wireState, me string, st style, rng *rand.Rand) action {
	switch w.Phase {
	case phaseOffer:
		return decideOffer(w, me, st, rng)
	case phasePassOn:
		return decidePassOn(w, me, st, rng)
	default:
		return decideRespond(w, me, st, rng)
	}
}

// decideOffer picks the card and the opponent whose tray already holds the
// most of its type, with a little noise, then a declaration.
func decideOffer(w *wireState, me string, st style, rng *rand.Rand) action {
	var held, count [numTypes]int
	for _, c := range w.Hands[me] {
		count[typeOf(c.ID)]++
	}
	best, bestScore := action{}, -1.0
	for _, c := range w.Hands[me] {
		t := typeOf(c.ID)
		// Copies are interchangeable: offer the first of each type, as
		// legalActions lists them.
		if held[t] == -1 {
			continue
		}
		held[t] = -1
		for _, q := range w.Players {
			if q == me {
				continue
			}
			// Pressure on the target, a slight wish to shed types held many
			// times, and noise so the choice is not predictable.
			score := 2*float64(w.trayCount(q, t)) + 0.2*float64(count[t]) + rng.Float64()
			if score > bestScore {
				best, bestScore = action{kind: ActionOffer, cardID: c.ID, to: q}, score
			}
		}
	}
	best.declared = declaration(typeOf(best.cardID), unseen(w, me), st, rng)
	return best
}

// decidePassOn passes the card it looked at to the uninvolved player whose
// tray holds the most of its type.
func decidePassOn(w *wireState, me string, st style, rng *rand.Rand) action {
	t := typeOf(w.Round.Card.ID)
	best, bestScore := "", -1.0
	for _, q := range w.uninvolved(me) {
		score := 2*float64(w.trayCount(q, t)) + rng.Float64()
		if score > bestScore {
			best, bestScore = q, score
		}
	}
	return action{kind: ActionPassOn, to: best, declared: declaration(t, unseen(w, me), st, rng)}
}

// declaration names the card's type, or bluffs with a plausible other type
// (weighted by how many copies of it are still unseen).
func declaration(t int, u [numTypes]int, st style, rng *rand.Rand) string {
	if rng.Float64() >= st.bluff {
		return typeNames[t]
	}
	total := 0
	for d, n := range u {
		if d != t {
			total += n + 1
		}
	}
	pick := rng.Intn(total)
	for d, n := range u {
		if d == t {
			continue
		}
		if pick < n+1 {
			return typeNames[d]
		}
		pick -= n + 1
	}
	return typeNames[(t+1)%numTypes]
}

// decideRespond judges when the verdict is clear or no pass is left, and
// otherwise passes the card on when a wrong verdict would hurt (the
// declared type is already in its tray) or by its pass rate.
func decideRespond(w *wireState, me string, st style, rng *rand.Rand) action {
	d := typeIndex(w.Round.Declared)
	p := truthChance(unseen(w, me), d)
	canPass := len(w.uninvolved(me)) > 0
	sure := p <= 0.5-confident || p >= 0.5+confident
	if canPass && !sure && (w.trayCount(me, d) >= 2 || rng.Float64() < st.pass) {
		return action{kind: ActionLook}
	}
	verdict := verdictFalse
	if rng.Float64() < p {
		verdict = verdictTrue
	}
	if sure {
		verdict = verdictFalse
		if p >= 0.5 {
			verdict = verdictTrue
		}
	}
	return action{kind: ActionJudge, verdict: verdict}
}

// legalActions lists every legal action for me in w, with one offer per
// dossier type held (copies of a type are interchangeable).
func legalActions(w *wireState, me string) []action {
	var out []action
	switch w.Phase {
	case phaseOffer:
		var seen []int
		for _, c := range w.Hands[me] {
			t := typeOf(c.ID)
			if slices.Contains(seen, t) {
				continue
			}
			seen = append(seen, t)
			for _, q := range w.Players {
				if q == me {
					continue
				}
				for _, d := range typeNames {
					out = append(out, action{kind: ActionOffer, cardID: c.ID, to: q, declared: d})
				}
			}
		}
	case phaseRespond:
		out = append(out, action{kind: ActionJudge, verdict: verdictTrue}, action{kind: ActionJudge, verdict: verdictFalse})
		if len(w.uninvolved(me)) > 0 {
			out = append(out, action{kind: ActionLook})
		}
	case phasePassOn:
		for _, q := range w.uninvolved(me) {
			for _, d := range typeNames {
				out = append(out, action{kind: ActionPassOn, to: q, declared: d})
			}
		}
	}
	return out
}

// payload turns an action into the move payload parseAction reads.
func (a action) payload() map[string]any {
	switch a.kind {
	case ActionOffer:
		return map[string]any{"action": ActionOffer, "card_id": a.cardID, "to": a.to, "declared": a.declared}
	case ActionPassOn:
		return map[string]any{"action": ActionPassOn, "to": a.to, "declared": a.declared}
	case ActionJudge:
		return map[string]any{"action": ActionJudge, "verdict": a.verdict}
	default:
		return map[string]any{"action": a.kind}
	}
}
