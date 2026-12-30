package borderwatch

import "math/bits"

// Formation tiers (section 7), weakest to strongest. A strength value packs
// a tier and a card sum as tier*strengthTierScale + sum, so comparing two
// strengths compares tier first and sum second (tie-breakers 1 and 2).
const (
	tierNone = iota
	tierSum
	tierRun
	tierColor
	tierSameValue
	tierColorRun
)

const strengthTierScale = 100

// strengthNone means no completion exists (the pool cannot fill the side).
const strengthNone = 0

// Wire names of the tiers. Display names (Royal Phalanx, Veteran Trio, ...)
// live in the frontend locales.
var tierNames = [...]string{
	tierNone:      "",
	tierSum:       "sum",
	tierRun:       "run",
	tierColor:     "color",
	tierSameValue: "same_value",
	tierColorRun:  "color_run",
}

func strengthTier(s int) int { return s / strengthTierScale }
func strengthSum(s int) int  { return s % strengthTierScale }

func makeStrength(tier, sum int) int { return tier*strengthTierScale + sum }

// troopMask is a bit set of Troop cards (bit c for Card c).
type troopMask uint64

const allTroops troopMask = 1<<numTroops - 1

func (m troopMask) has(c Card) bool { return m&(1<<uint(c)) != 0 }

// poolStats summarises a pool of available Troop cards.
type poolStats struct {
	size        int
	byValue     [numValues + 1]int8    // cards per value
	factionVals [numFactions]valueMask // values present per faction
	anyVals     valueMask              // values present in any faction
}

func statsOf(pool troopMask) poolStats {
	var ps poolStats
	ps.size = bits.OnesCount64(uint64(pool))
	for m := uint64(pool); m != 0; m &= m - 1 {
		c := Card(bits.TrailingZeros64(m))
		v := c.value()
		ps.byValue[v]++
		ps.factionVals[c.faction()] |= 1 << uint(v)
		ps.anyVals |= 1 << uint(v)
	}
	return ps
}

// sideSpec is what bestFormation needs to know about one side: the Troop
// cards and Wild Troops already on it. Fixed arrays keep it off the heap.
type sideSpec struct {
	troopArr [maxSide]Card
	wildArr  [maxSide]valueMask
	nt, nw   int8
}

func (s *sideSpec) troops() []Card     { return s.troopArr[:s.nt] }
func (s *sideSpec) wilds() []valueMask { return s.wildArr[:s.nw] }

func (s *sideSpec) add(c Card) {
	switch {
	case c.isTroop():
		s.troopArr[s.nt] = c
		s.nt++
	case c.isWild():
		s.wildArr[s.nw] = wildValues(c)
		s.nw++
	}
}

func specOf(cards []Card) sideSpec {
	var s sideSpec
	for _, c := range cards {
		s.add(c)
	}
	return s
}

// bestFormation returns the strongest formation a side of capacity n can
// reach when its k empty slots are filled with distinct cards from pool and
// every Wild Troop takes its best (faction, value). With k == 0 it evaluates
// a full side. It returns strengthNone when the pool has fewer than k cards.
//
// Instead of enumerating completions it asks, tier by tier from the top,
// whether some completion fits the tier and what its best sum is. The first
// tier that fits gives the answer, because tier outranks sum. Each check is a
// tiny matching problem (at most 4 slots and 3 wilds), so a call costs
// microseconds even with 4 empty slots and the whole deck in the pool.
func bestFormation(side *sideSpec, k int, pool troopMask, n int, blizzard bool) int {
	if k < 0 || int(side.nt)+int(side.nw)+k != n {
		return strengthNone
	}
	ps := statsOf(pool)
	if ps.size < k {
		return strengthNone
	}
	if !blizzard {
		if s, ok := bestRun(side, pool, &ps, n, true); ok {
			return makeStrength(tierColorRun, s)
		}
		if s, ok := bestSameValue(side, k, &ps, n); ok {
			return makeStrength(tierSameValue, s)
		}
		if s, ok := bestColor(side, k, &ps); ok {
			return makeStrength(tierColor, s)
		}
		if s, ok := bestRun(side, pool, &ps, n, false); ok {
			return makeStrength(tierRun, s)
		}
	}
	return makeStrength(tierSum, bestSum(side, k, &ps))
}

// bestRun finds the highest run of n consecutive values the side can make,
// of a single faction when sameFaction is set.
func bestRun(side *sideSpec, pool troopMask, ps *poolStats, n int, sameFaction bool) (int, bool) {
	for start := numValues - n + 1; start >= 1; start-- {
		var span valueMask
		for v := start; v < start+n; v++ {
			span |= 1 << uint(v)
		}
		if sameFaction {
			for f := 0; f < numFactions; f++ {
				if runFits(side, span, pool, ps, f) {
					return n*start + n*(n-1)/2, true
				}
			}
		} else if runFits(side, span, pool, ps, -1) {
			return n*start + n*(n-1)/2, true
		}
	}
	return 0, false
}

// runFits reports whether the side can cover exactly the values in span,
// with every card of faction f (any faction when f < 0).
func runFits(side *sideSpec, span valueMask, pool troopMask, ps *poolStats, f int) bool {
	left := span
	for _, c := range side.troops() {
		if f >= 0 && c.faction() != f {
			return false
		}
		bit := valueMask(1) << uint(c.value())
		if left&bit == 0 {
			return false
		}
		left &^= bit
	}
	return coverValues(side.wilds(), left, func(v int) bool {
		if f >= 0 {
			return pool.has(troopCard(f, v))
		}
		return ps.anyVals.has(v)
	})
}

// coverValues assigns each wild a distinct value of left that it may take;
// every value still left must then be available from the pool.
func coverValues(wilds []valueMask, left valueMask, avail func(v int) bool) bool {
	if len(wilds) == 0 {
		for v := 1; v <= numValues; v++ {
			if left.has(v) && !avail(v) {
				return false
			}
		}
		return true
	}
	for v := 1; v <= numValues; v++ {
		if left.has(v) && wilds[0].has(v) && coverValues(wilds[1:], left&^(1<<uint(v)), avail) {
			return true
		}
	}
	return false
}

// bestSameValue finds the highest value v that every card can share.
// Wilds pick a faction nobody else uses (at most 4 cards, 6 factions).
func bestSameValue(side *sideSpec, k int, ps *poolStats, n int) (int, bool) {
	for v := numValues; v >= 1; v-- {
		if int(ps.byValue[v]) < k {
			continue
		}
		ok := true
		for _, c := range side.troops() {
			if c.value() != v {
				ok = false
				break
			}
		}
		for _, w := range side.wilds() {
			if !w.has(v) {
				ok = false
				break
			}
		}
		if ok {
			return n * v, true
		}
	}
	return 0, false
}

// bestColor finds the best sum of a single-faction formation. Cards of one
// faction always have distinct values, so wilds must avoid the values
// already used by the troops, the pool picks and each other.
func bestColor(side *sideSpec, k int, ps *poolStats) (int, bool) {
	best, found := 0, false
	for f := 0; f < numFactions; f++ {
		var used valueMask
		base := 0
		ok := true
		for _, c := range side.troops() {
			if c.faction() != f {
				ok = false
				break
			}
			used |= 1 << uint(c.value())
			base += c.value()
		}
		if !ok {
			continue
		}
		cand := ps.factionVals[f] &^ used
		if s, ok := colorWilds(side.wilds(), used, cand, k); ok {
			found = true
			best = max(best, base+s)
		}
	}
	return best, found
}

// colorWilds tries every distinct value assignment for the wilds and fills
// the k remaining slots with the highest pool values left.
func colorWilds(wilds []valueMask, used, cand valueMask, k int) (int, bool) {
	if len(wilds) == 0 {
		cand &^= used
		sum, got := 0, 0
		for v := numValues; v >= 1 && got < k; v-- {
			if cand.has(v) {
				sum += v
				got++
			}
		}
		return sum, got == k
	}
	best, found := 0, false
	for v := numValues; v >= 1; v-- {
		if used.has(v) || !wilds[0].has(v) {
			continue
		}
		if s, ok := colorWilds(wilds[1:], used|1<<uint(v), cand, k); ok {
			found = true
			best = max(best, v+s)
		}
	}
	return best, found
}

// bestSum is Brute Force: troops, wilds at their highest value and the k
// highest pool cards.
func bestSum(side *sideSpec, k int, ps *poolStats) int {
	sum := 0
	for _, c := range side.troops() {
		sum += c.value()
	}
	for _, w := range side.wilds() {
		sum += w.highest()
	}
	for v := numValues; v >= 1 && k > 0; v-- {
		take := min(k, int(ps.byValue[v]))
		sum += take * v
		k -= take
	}
	return sum
}
