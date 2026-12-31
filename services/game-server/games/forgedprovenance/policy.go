package forgedprovenance

import (
	"math/rand"
	"slices"
)

// The bot's policy. It reads only the view of its own seat: its own hand
// and stack, the public counts (tiles owned, stack sizes, seals), the bids
// of the round and the tiles already revealed.
//
// # Reading the table
//
// A rival q has u unseen tiles (in hand or face down in the stack). The
// policy assumes q still owns its Cursed Forgery with probability
// tiles_owned / 4 (each tile lost so far could have been it), and that each
// stacked tile is the forgery with share s = max(1/u, stackPrior) of that:
// a stacked tile was chosen, and a forgery on the table is how a rival
// defends it, so it is likelier there than in a uniform deal. The top k
// tiles of q's stack are then all relics with probability
// 1 - p_has * min(1, k*s). A rival who bid this round has to reveal their
// own stack first if they win the auction, so their stack is read as
// cleaner (p_has is scaled by bidderTrust). The success chance of an appraisal of n tiles is the
// chance that the bot's own stack (known exactly) holds no forgery in its
// top n, times the best split of the rest over rival stacks, built greedily
// tile by tile.
//
// # Deciding
//
// The bot bids or raises up to the largest n whose success chance clears a
// threshold (lower for aggressive, higher for risk-averse profiles), opens
// the bidding once its own stack is worth something, keeps a forgery under
// its own stack as a trap at a rate set by Aggressiveness, and with its own
// forgery on the stack sometimes bids low or raises once as a bluff to push
// rivals into a bid it would never make. In an appraisal it opens the stack
// whose next tile is least likely to be a forgery.

// style holds the personality-dependent rates of the policy.
type style struct {
	// threshold is the success chance a bid or raise needs.
	threshold float64
	// trap is the chance of placing the forgery when a relic would do.
	trap float64
	// bluff is the chance of a bluff bid or raise with a forgery on the
	// own stack.
	bluff float64
	// keepForgery is the chance of losing a relic rather than the forgery
	// when the bot's own forgery stopped its appraisal.
	keepForgery float64
}

// styleFor maps the personality weights to the policy's rates.
func styleFor(aggressiveness, riskAversion float64) style {
	return style{
		threshold:   0.4 + 0.15*riskAversion,
		trap:        0.35 + 0.1*aggressiveness,
		bluff:       0.04 + 0.06*aggressiveness,
		keepForgery: 0.4 + 0.5*aggressiveness,
	}
}

// stackPrior is the least share of a rival's forgery risk each stacked tile
// carries (see Reading the table).
const stackPrior = 0.4

// bidderTrust scales the forgery risk of a rival who bid this round.
const bidderTrust = 0.4

// decide returns the policy's action for me in view w (w must be me's
// filtered view, and me must be able to act).
func decide(w *wireState, me string, st style, rng *rand.Rand) action {
	hand := w.Hands[me]
	switch w.Phase {
	case phaseOpening:
		return action{kind: ActionPlace, tile: chooseTile(hand, st.trap, rng)}
	case phasePlacement:
		return decidePlacement(w, me, st, rng)
	case phaseBidding:
		return decideRaise(w, me, st, rng)
	case phaseAppraisal:
		return action{kind: ActionReveal, player: safestStack(w, me)}
	case phaseDiscard:
		tile := tileForgery
		if count(hand, tileRelic) > 0 && (count(hand, tileForgery) == 0 || rng.Float64() < st.keepForgery) {
			tile = tileRelic
		}
		return action{kind: ActionDiscard, tile: tile}
	case phaseChooseStarter:
		return action{kind: ActionChooseStarter, player: nextLive(w, w.Players, me)}
	}
	return action{kind: ActionPass}
}

// chooseTile picks the tile to place: the forgery as a trap at rate trap,
// a relic otherwise, whatever is left when only one kind remains.
func chooseTile(hand []string, trap float64, rng *rand.Rand) string {
	relics, forgery := count(hand, tileRelic) > 0, count(hand, tileForgery) > 0
	switch {
	case !relics:
		return tileForgery
	case forgery && rng.Float64() < trap:
		return tileForgery
	}
	return tileRelic
}

func decidePlacement(w *wireState, me string, st style, rng *rand.Rand) action {
	hand, own := w.Hands[me], w.Stacks[me]
	total := w.tableTotal()
	safe := maxSafe(w, me, st.threshold)
	trapped := slices.Contains(own, tileForgery)
	if len(hand) == 0 {
		return action{kind: ActionBid, amount: clamp(safe, 1, total)}
	}
	if !trapped && safe >= max(2, len(own)) && rng.Float64() < 0.45+0.3*(1-st.threshold) {
		// Open a little under what the bot would go to, to leave room.
		bid := safe
		if rng.Float64() > st.bluff*2 {
			bid = max(1, safe-1)
		}
		return action{kind: ActionBid, amount: clamp(bid, 1, total)}
	}
	if trapped && len(own) >= 2 && rng.Float64() < st.bluff {
		return action{kind: ActionBid, amount: clamp(1+rng.Intn(2), 1, total)}
	}
	trap := st.trap
	if trapped {
		trap = 0
	}
	return action{kind: ActionAdd, tile: chooseTile(hand, trap*0.5, rng)}
}

func decideRaise(w *wireState, me string, st style, rng *rand.Rand) action {
	total := w.tableTotal()
	next := w.Bid + 1
	if next > total {
		return action{kind: ActionPass}
	}
	// A rival one seal from winning: contest the auction a little harder.
	threshold := st.threshold
	if w.Bidder != "" && w.Seals[w.Bidder] == sealsToWin-1 {
		threshold -= 0.1
	}
	if safe := maxSafe(w, me, threshold); next <= safe {
		return action{kind: ActionBid, amount: next}
	}
	raised := slices.ContainsFunc(w.Bids, func(b wireBid) bool { return b.Player == me && b.Amount > 0 })
	if !raised && slices.Contains(w.Stacks[me], tileForgery) && next < total && len(w.inBidding()) > 2 && rng.Float64() < st.bluff {
		return action{kind: ActionBid, amount: next}
	}
	return action{kind: ActionPass}
}

// rival is a rival stack as the policy reads it.
type rival struct {
	id       string
	tiles    int     // face-down tiles in the stack
	revealed int     // tiles of the stack revealed this round, all relics
	share    float64 // share of the risk each stacked tile carries
	risk     float64 // chance the rival's forgery is among its unseen tiles
}

// clean is the chance that the top k tiles of r's stack, counting those
// already revealed, hold no forgery.
func (r rival) clean(k int) float64 {
	return 1 - r.risk*min(1, float64(r.revealed+k)*r.share)
}

// next is the chance that the next tile of r's stack is clean, given the
// taken tiles above it (beyond those revealed) were.
func (r rival) next(taken int) float64 {
	if c := r.clean(taken); c > 0 {
		return r.clean(taken+1) / c
	}
	return 0
}

func rivals(w *wireState, me string) []rival {
	bid := map[string]bool{}
	for _, b := range w.Bids {
		if b.Amount > 0 {
			bid[b.Player] = true
		}
	}
	var out []rival
	for _, q := range w.livePlayers() {
		if q == me {
			continue
		}
		unseen := w.HandCounts[q] + w.StackCounts[q]
		if w.StackCounts[q] == 0 || unseen == 0 {
			continue
		}
		risk := float64(w.TileCounts[q]) / tilesPerPlayer
		if bid[q] {
			risk *= bidderTrust
		}
		revealed := 0
		for _, r := range w.Reveals {
			if r.Owner == q {
				revealed++
			}
		}
		share := max(1/float64(unseen+revealed), stackPrior)
		out = append(out, rival{id: q, tiles: w.StackCounts[q], revealed: revealed, share: share, risk: min(risk, 1)})
	}
	return out
}

// successChance estimates the chance that an appraisal of n tiles by me
// succeeds, counting tiles already revealed this round.
func successChance(w *wireState, me string, n int) float64 {
	need := n - len(w.Reveals)
	own := w.Stacks[me]
	// The own stack is revealed first, top down.
	for i := len(own) - 1; i >= 0 && need > 0; i-- {
		if own[i] == tileForgery {
			return 0
		}
		need--
	}
	if need <= 0 {
		return 1
	}
	rs := rivals(w, me)
	taken := make([]int, len(rs))
	p := 1.0
	for ; need > 0; need-- {
		best, bestP := -1, -1.0
		for i := range rs {
			if taken[i] >= rs[i].tiles {
				continue
			}
			// Chance the next tile of i is clean, given the ones above it were.
			next := rs[i].next(taken[i])
			if next > bestP {
				best, bestP = i, next
			}
		}
		if best < 0 {
			return 0
		}
		taken[best]++
		p *= bestP
	}
	return p
}

// maxSafe is the largest bid whose success chance reaches threshold, 0 when
// none does.
func maxSafe(w *wireState, me string, threshold float64) int {
	best := 0
	for n := 1; n <= w.tableTotal(); n++ {
		if successChance(w, me, n) < threshold {
			break
		}
		best = n
	}
	return best
}

// safestStack returns the rival stack whose top tile is least likely to be
// a forgery.
func safestStack(w *wireState, me string) string {
	best, bestRisk := "", 2.0
	for _, r := range rivals(w, me) {
		if risk := 1 - r.next(0); risk < bestRisk {
			best, bestRisk = r.id, risk
		}
	}
	if best == "" {
		// Unreachable from a legal appraisal; fall back to the timer's pick.
		return w.timeoutAction(me).player
	}
	return best
}

// legalActions lists every legal action for p, one per distinct move.
func legalActions(w *wireState, p string) []action {
	var out []action
	tiles := func(kind string) {
		for _, t := range []string{tileRelic, tileForgery} {
			if slices.Contains(w.Hands[p], t) {
				out = append(out, action{kind: kind, tile: t})
			}
		}
	}
	switch w.Phase {
	case phaseOpening:
		if slices.Contains(w.opening(), p) {
			tiles(ActionPlace)
		}
	case phasePlacement:
		tiles(ActionAdd)
		for n := 1; n <= w.tableTotal(); n++ {
			out = append(out, action{kind: ActionBid, amount: n})
		}
	case phaseBidding:
		out = append(out, action{kind: ActionPass})
		for n := w.Bid + 1; n <= w.tableTotal(); n++ {
			out = append(out, action{kind: ActionBid, amount: n})
		}
	case phaseAppraisal:
		for _, q := range w.Players {
			if q != p && w.live(q) && w.StackCounts[q] > 0 {
				out = append(out, action{kind: ActionReveal, player: q})
			}
		}
	case phaseDiscard:
		tiles(ActionDiscard)
	case phaseChooseStarter:
		for _, q := range w.livePlayers() {
			out = append(out, action{kind: ActionChooseStarter, player: q})
		}
	}
	return out
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }
