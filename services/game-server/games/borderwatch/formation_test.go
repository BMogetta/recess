package borderwatch

import (
	"math/bits"
	"math/rand"
	"sort"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"
)

// identity is a (faction, value) pair: what a Troop card is, or what a Wild
// Troop pretends to be.
type identity struct{ f, v int }

// classify ranks a complete formation by brute force, straight from the
// definitions of section 7.
func classify(ids []identity, blizzard bool) int {
	sum := 0
	vals := make([]int, len(ids))
	sameFaction, sameValue := true, true
	for i, id := range ids {
		sum += id.v
		vals[i] = id.v
		if id.f != ids[0].f {
			sameFaction = false
		}
		if id.v != ids[0].v {
			sameValue = false
		}
	}
	if blizzard {
		return makeStrength(tierSum, sum)
	}
	sort.Ints(vals)
	consecutive := true
	for i := 1; i < len(vals); i++ {
		if vals[i] != vals[i-1]+1 {
			consecutive = false
		}
	}
	switch {
	case sameFaction && consecutive:
		return makeStrength(tierColorRun, sum)
	case sameValue:
		return makeStrength(tierSameValue, sum)
	case sameFaction:
		return makeStrength(tierColor, sum)
	case consecutive:
		return makeStrength(tierRun, sum)
	}
	return makeStrength(tierSum, sum)
}

// wildIdentities lists every identity a wild may take.
func wildIdentities(c Card) []identity {
	var out []identity
	m := wildValues(c)
	for f := 0; f < numFactions; f++ {
		for v := 1; v <= numValues; v++ {
			if m.has(v) {
				out = append(out, identity{f, v})
			}
		}
	}
	return out
}

// bruteBest enumerates every completion from pool and every wild
// assignment (no two cards with the same identity) and returns the best.
func bruteBest(troops, wilds []Card, k int, pool troopMask, blizzard bool) int {
	var poolCards []Card
	for c := Card(0); c < numTroops; c++ {
		if pool.has(c) {
			poolCards = append(poolCards, c)
		}
	}
	best := strengthNone
	base := make([]identity, 0, 4)
	for _, c := range troops {
		base = append(base, identity{c.faction(), c.value()})
	}
	var pick func(start int, chosen []identity)
	var assign func(ids []identity, wi int)
	assign = func(ids []identity, wi int) {
		if wi == len(wilds) {
			if s := classify(ids, blizzard); s > best {
				best = s
			}
			return
		}
		for _, id := range wildIdentities(wilds[wi]) {
			dup := false
			for _, x := range ids {
				if x == id {
					dup = true
					break
				}
			}
			if !dup {
				assign(append(ids, id), wi+1)
			}
		}
	}
	pick = func(start int, chosen []identity) {
		if len(chosen) == len(base)+k {
			assign(append([]identity(nil), chosen...), 0)
			return
		}
		for i := start; i < len(poolCards); i++ {
			c := poolCards[i]
			pick(i+1, append(chosen, identity{c.faction(), c.value()}))
		}
	}
	pick(0, append([]identity(nil), base...))
	return best
}

func tc(f string, v int) Card {
	for i, n := range factionNames {
		if n == f {
			return troopCard(i, v)
		}
	}
	panic("unknown faction " + f)
}

func evalFull(blizzard bool, cards ...Card) int {
	spec := specOf(cards)
	return bestFormation(&spec, 0, 0, len(cards), blizzard)
}

func TestFormation_TierExamplesFromTheRules(t *testing.T) {
	cases := []struct {
		name  string
		cards []Card
		tier  int
		sum   int
	}{
		{"royal phalanx", []Card{tc("CRIMSON", 4), tc("CRIMSON", 5), tc("CRIMSON", 6)}, tierColorRun, 15},
		{"veteran trio", []Card{tc("CRIMSON", 7), tc("SAPPHIRE", 7), tc("EMERALD", 7)}, tierSameValue, 21},
		{"single banner", []Card{tc("SAPPHIRE", 2), tc("SAPPHIRE", 5), tc("SAPPHIRE", 8)}, tierColor, 15},
		{"mixed squad", []Card{tc("CRIMSON", 3), tc("EMERALD", 4), tc("SAPPHIRE", 5)}, tierRun, 12},
		{"brute force", []Card{tc("CRIMSON", 1), tc("SAPPHIRE", 4), tc("EMERALD", 9)}, tierSum, 14},
		{"run order does not matter", []Card{tc("AMBER", 9), tc("AMBER", 7), tc("AMBER", 8)}, tierColorRun, 24},
		{"four card phalanx", []Card{tc("SLATE", 1), tc("SLATE", 2), tc("SLATE", 3), tc("SLATE", 4)}, tierColorRun, 10},
		{"four of a kind", []Card{tc("SLATE", 2), tc("AMBER", 2), tc("PURPLE", 2), tc("CRIMSON", 2)}, tierSameValue, 8},
		{"pair is not a formation", []Card{tc("SLATE", 2), tc("AMBER", 2), tc("PURPLE", 3)}, tierSum, 7},
		{"wrap-around is not a run", []Card{tc("SLATE", 9), tc("AMBER", 1), tc("PURPLE", 2)}, tierSum, 12},
	}
	for _, c := range cases {
		got := evalFull(false, c.cards...)
		if strengthTier(got) != c.tier || strengthSum(got) != c.sum {
			t.Errorf("%s: got tier %d sum %d, want tier %d sum %d", c.name, strengthTier(got), strengthSum(got), c.tier, c.sum)
		}
	}
}

func TestFormation_TieBreakers(t *testing.T) {
	// Tier outranks sum.
	weakRun := evalFull(false, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3))
	bigTrio := evalFull(false, tc("CRIMSON", 9), tc("SAPPHIRE", 9), tc("EMERALD", 9))
	if weakRun <= bigTrio {
		t.Error("a 1-2-3 Royal Phalanx must beat three 9s")
	}
	trio := evalFull(false, tc("CRIMSON", 2), tc("SAPPHIRE", 2), tc("EMERALD", 2))
	banner := evalFull(false, tc("AMBER", 9), tc("AMBER", 8), tc("AMBER", 6))
	if trio <= banner {
		t.Error("three 2s must beat a 23-point Single Banner")
	}
	banner2 := evalFull(false, tc("AMBER", 1), tc("AMBER", 2), tc("AMBER", 4))
	squad := evalFull(false, tc("AMBER", 9), tc("SLATE", 8), tc("CRIMSON", 7))
	if banner2 <= squad {
		t.Error("any Single Banner must beat any Mixed Squad")
	}
	squad2 := evalFull(false, tc("AMBER", 1), tc("SLATE", 2), tc("CRIMSON", 3))
	brute := evalFull(false, tc("AMBER", 9), tc("SLATE", 9), tc("CRIMSON", 8))
	if squad2 <= brute {
		t.Error("any Mixed Squad must beat Brute Force")
	}
	// Same tier: higher sum (the rules' example).
	a := evalFull(false, tc("CRIMSON", 5), tc("CRIMSON", 6), tc("CRIMSON", 7))
	b := evalFull(false, tc("SAPPHIRE", 2), tc("SAPPHIRE", 3), tc("SAPPHIRE", 4))
	if a <= b {
		t.Error("CRIMSON 5-6-7 must beat SAPPHIRE 2-3-4")
	}
	// Same tier and sum compare equal; the first-to-fill rule is applied by
	// claimable (see TestClaim_BothFullTieGoesToFirstFilled).
	c := evalFull(false, tc("EMERALD", 5), tc("EMERALD", 6), tc("EMERALD", 7))
	if a != c {
		t.Error("equal formations must have equal strength")
	}
}

func TestFormation_Blizzard(t *testing.T) {
	run := evalFull(true, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3))
	sum := evalFull(true, tc("CRIMSON", 9), tc("SAPPHIRE", 1), tc("AMBER", 4))
	if strengthTier(run) != tierSum || strengthSum(run) != 6 {
		t.Fatalf("blizzard run = %d", run)
	}
	if sum <= run {
		t.Error("under Blizzard only the sum counts")
	}
}

func TestFormation_WildsTakeBestAssignment(t *testing.T) {
	cases := []struct {
		name  string
		cards []Card
		tier  int
		sum   int
	}{
		{"champion completes a phalanx at the top", []Card{tc("CRIMSON", 8), tc("CRIMSON", 9), OrdChampion}, tierColorRun, 24},
		{"champion extends upward", []Card{tc("CRIMSON", 5), tc("CRIMSON", 6), OrdChampion}, tierColorRun, 18},
		{"champion fills a gap", []Card{tc("CRIMSON", 5), tc("CRIMSON", 7), OrdChampion}, tierColorRun, 18},
		{"vanguard is a 7", []Card{tc("AMBER", 8), tc("AMBER", 9), OrdVanguard}, tierColorRun, 24},
		{"vanguard cannot be a 4", []Card{tc("AMBER", 2), tc("AMBER", 3), OrdVanguard}, tierColor, 12},
		{"squire is at most 3", []Card{tc("AMBER", 1), tc("AMBER", 2), OrdSquire}, tierColorRun, 6},
		{"squire makes a trio of 3s", []Card{tc("AMBER", 3), tc("SLATE", 3), OrdSquire}, tierSameValue, 9},
		{"champion avoids duplicating a banner card", []Card{tc("EMERALD", 9), tc("EMERALD", 6), OrdChampion}, tierColor, 23},
		{"three wilds form a banner", []Card{OrdChampion, OrdVanguard, OrdSquire}, tierColor, 19},
		{"champion and vanguard", []Card{tc("PURPLE", 9), OrdChampion, OrdVanguard}, tierColorRun, 24},
	}
	for _, c := range cases {
		got := evalFull(false, c.cards...)
		if strengthTier(got) != c.tier || strengthSum(got) != c.sum {
			t.Errorf("%s: got tier %d sum %d, want tier %d sum %d", c.name, strengthTier(got), strengthSum(got), c.tier, c.sum)
		}
	}
}

func popcount(m troopMask) int { return bits.OnesCount64(uint64(m)) }

func binom(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	r := 1
	for i := 0; i < k; i++ {
		r = r * (n - i) / (i + 1)
	}
	return r
}

// TestFormation_MatchesBruteForce compares the constructive search with a
// brute-force enumeration of every completion and wild assignment, over
// random sides of 3 and 4 slots, with and without Blizzard.
func TestFormation_MatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	wildKinds := []Card{OrdChampion, OrdVanguard, OrdSquire}
	cases := 4000
	if arena.Light() {
		cases = 300
	}
	for i := 0; i < cases; i++ {
		n := baseCapacity
		if rng.Intn(3) == 0 {
			n = trenchCapacity
		}
		blizzard := rng.Intn(5) == 0
		perm := rng.Perm(numTroops)
		var wilds []Card
		for _, w := range wildKinds {
			if rng.Intn(4) == 0 && len(wilds) < n {
				wilds = append(wilds, w)
			}
		}
		placed := rng.Intn(n + 1 - len(wilds))
		troops := make([]Card, placed)
		for j := range troops {
			troops[j] = Card(perm[j])
		}
		// Bias some cases toward one faction or nearby values so the rare
		// tiers actually show up.
		if rng.Intn(2) == 0 && placed > 0 {
			f := rng.Intn(numFactions)
			start := 1 + rng.Intn(5)
			for j := range troops {
				troops[j] = troopCard(f, start+j)
			}
		}
		k := n - placed - len(wilds)
		var pool troopMask
		wildCombos := 1
		for _, w := range wilds {
			wildCombos *= len(wildIdentities(w))
		}
		for _, p := range perm[placed:] {
			c := Card(p)
			if binom(popcount(pool)+1, k)*wildCombos > 60000 {
				break
			}
			// Prefer cards near the placed ones so completions matter.
			if rng.Intn(3) == 0 || (placed > 0 && (c.faction() == troops[0].faction() || absInt(c.value()-troops[0].value()) <= 2)) {
				pool |= 1 << uint(c)
			}
		}
		for _, c := range troops {
			pool &^= 1 << uint(c)
		}
		cards := append(append([]Card(nil), troops...), wilds...)
		spec := specOf(cards)
		got := bestFormation(&spec, k, pool, n, blizzard)
		want := bruteBest(troops, wilds, k, pool, blizzard)
		if got != want {
			t.Fatalf("case %d: troops %v wilds %v k=%d n=%d blizzard=%v pool %d cards: got %d want %d",
				i, troops, wilds, k, n, blizzard, popcount(pool), got, want)
		}
	}
}

// TestFormation_FullPoolMatchesBruteForce checks completions drawn from the
// whole deck, including empty 4-slot Trench sides.
func TestFormation_FullPoolMatchesBruteForce(t *testing.T) {
	if arena.Light() {
		t.Skip("slow under -race or -short")
	}
	rng := rand.New(rand.NewSource(11))
	for i := 0; i < 40; i++ {
		n := baseCapacity
		if i%4 == 0 {
			n = trenchCapacity
		}
		perm := rng.Perm(numTroops)
		k := 1 + rng.Intn(3)
		if i < 3 {
			// A whole empty Trench side: every 4-card completion.
			n, k = trenchCapacity, 4
		}
		placed := n - k
		troops := make([]Card, placed)
		for j := range troops {
			troops[j] = Card(perm[j])
		}
		pool := allTroops
		for _, c := range troops {
			pool &^= 1 << uint(c)
		}
		// Remove a few random cards, as if played elsewhere.
		for _, p := range perm[placed : placed+rng.Intn(20)] {
			pool &^= 1 << uint(p)
		}
		blizzard := i%5 == 0
		spec := specOf(troops)
		got := bestFormation(&spec, k, pool, n, blizzard)
		want := bruteBest(troops, nil, k, pool, blizzard)
		if got != want {
			t.Fatalf("case %d: troops %v k=%d: got %d want %d", i, troops, k, got, want)
		}
	}
}

func TestFormation_EmptyPoolHasNoCompletion(t *testing.T) {
	spec := specOf([]Card{tc("AMBER", 2)})
	if got := bestFormation(&spec, 2, 1<<uint(tc("AMBER", 3)), 3, false); got != strengthNone {
		t.Fatalf("one pool card cannot fill two slots, got %d", got)
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
