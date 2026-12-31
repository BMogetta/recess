package bench

import (
	"hash/fnv"
	"strconv"
)

// DeriveSeed returns a seed for one random stream of a run, computed only
// from the run seed and the parts that name the stream (for example "deal",
// the game ID and the deal index). A game's seeds never depend on which
// worker plays it or in what order, so a run's results are the same for any
// worker count.
//
// Parts are hashed with FNV-1a, each followed by a separator byte so that
// ("ab", "c") and ("a", "bc") differ, then mixed with the run seed through
// SplitMix64. The result is non-negative, as math/rand.NewSource expects.
func DeriveSeed(seed int64, parts ...string) int64 {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return int64(splitmix64(h.Sum64()^uint64(seed)) >> 1)
}

// splitmix64 is the SplitMix64 finalizer (Steele, Lea and Flood, 2014): a
// bijection that spreads nearby inputs over the whole range.
func splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func itoa(n int) string { return strconv.Itoa(n) }
