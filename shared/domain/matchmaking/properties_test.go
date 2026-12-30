package matchmaking_test

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/recess/shared/domain/matchmaking"
	"github.com/recess/shared/domain/rating"
)

// queued is one generated queue entry.
type queued struct {
	id     string
	mmr    float64
	joined time.Time
}

// allowedDiff is the widest team-average gap a match may have: the quality
// gate accepts a window when 1 - diff/spread >= MinQuality, and the spread is
// driven by the shortest waiter in the window (the player who joined last).
func allowedDiff(cfg matchmaking.QueueConfig, shortestWait time.Duration) float64 {
	spread := cfg.BaseSpread + cfg.SpreadPerSecond*math.Max(0, shortestWait.Seconds())
	return (1 - cfg.MinQuality) * spread
}

func teamAvg(team []*rating.Player) float64 {
	sum := 0.0
	for _, p := range team {
		sum += p.MMR
	}
	return sum / float64(len(team))
}

func teamGap(teams [][]*rating.Player) float64 {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, t := range teams {
		a := teamAvg(t)
		lo = math.Min(lo, a)
		hi = math.Max(hi, a)
	}
	return hi - lo
}

// snakeGap is the team-average gap a window of MMR-sorted players gets from
// the snake draft the matchmaker uses.
func snakeGap(cfg matchmaking.QueueConfig, window []queued) float64 {
	teams := make([][]*rating.Player, cfg.TeamsPerMatch)
	idx, forward := 0, true
	for _, q := range window {
		teams[idx] = append(teams[idx], newPlayer(q.id, q.mmr))
		if forward {
			if idx == cfg.TeamsPerMatch-1 {
				forward = false
			} else {
				idx++
			}
		} else {
			if idx == 0 {
				forward = true
			} else {
				idx--
			}
		}
	}
	return teamGap(teams)
}

func randomQueue(rng *rand.Rand, n int) []queued {
	out := make([]queued, n)
	for i := range out {
		out[i] = queued{
			id: fmt.Sprintf("p%03d", i),
			// Coarse MMR steps make ties common, which exercises tie-breaks.
			mmr:    float64(800 + 25*rng.Intn(60)),
			joined: now.Add(-time.Duration(rng.Intn(600)) * time.Second),
		}
	}
	return out
}

var propertyConfigs = []matchmaking.QueueConfig{
	matchmaking.DefaultQueueConfig(),
	{PlayersPerTeam: 1, TeamsPerMatch: 2, BaseSpread: 100, SpreadPerSecond: 20, MinQuality: 0.4},
	{PlayersPerTeam: 2, TeamsPerMatch: 2, BaseSpread: 200, SpreadPerSecond: 2, MinQuality: 0.4},
	{PlayersPerTeam: 1, TeamsPerMatch: 4, BaseSpread: 200, SpreadPerSecond: 2, MinQuality: 0.3},
}

// TestFindMatches_Properties checks invariants over many random queues:
// every match respects the allowed spread of its window, no player is matched
// twice or against themselves, matched and remaining players partition the
// queue, and no acceptable window is left among the remaining players.
func TestFindMatches_Properties(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for iter := 0; iter < 2000; iter++ {
		cfg := propertyConfigs[iter%len(propertyConfigs)]
		size := cfg.PlayersPerTeam * cfg.TeamsPerMatch
		q := randomQueue(rng, rng.Intn(40))

		mm := matchmaking.NewMatchmaker(cfg)
		byID := make(map[string]queued, len(q))
		for _, e := range q {
			mm.EnqueueAt(newPlayer(e.id, e.mmr), e.joined)
			byID[e.id] = e
		}
		// Duplicate enqueues of queued players must not create entries.
		for i := 0; i < len(q)/4; i++ {
			e := q[rng.Intn(len(q))]
			mm.EnqueueAt(newPlayer(e.id, e.mmr), now)
		}

		matches := mm.FindMatches(now)

		seen := make(map[string]bool)
		for _, m := range matches {
			if len(m.Teams) != cfg.TeamsPerMatch {
				t.Fatalf("iter %d: %d teams, want %d", iter, len(m.Teams), cfg.TeamsPerMatch)
			}
			shortest := time.Duration(math.MaxInt64)
			count := 0
			for _, team := range m.Teams {
				if len(team) != cfg.PlayersPerTeam {
					t.Fatalf("iter %d: team of %d, want %d", iter, len(team), cfg.PlayersPerTeam)
				}
				for _, p := range team {
					count++
					if seen[p.ID] {
						t.Fatalf("iter %d: player %s matched twice", iter, p.ID)
					}
					seen[p.ID] = true
					e, ok := byID[p.ID]
					if !ok {
						t.Fatalf("iter %d: unknown player %s", iter, p.ID)
					}
					if w := now.Sub(e.joined); w < shortest {
						shortest = w
					}
				}
			}
			if count != size {
				t.Fatalf("iter %d: match of %d players, want %d", iter, count, size)
			}
			if gap, max := teamGap(m.Teams), allowedDiff(cfg, shortest); gap > max+1e-9 {
				t.Fatalf("iter %d: match gap %.1f exceeds allowed %.1f (%s)", iter, gap, max, m.String())
			}
		}

		if got, want := len(seen)+mm.QueueSize(), len(q); got != want {
			t.Fatalf("iter %d: matched %d + remaining %d != queued %d", iter, len(seen), mm.QueueSize(), want)
		}

		// Maximality: among the players left, sorted by MMR, no contiguous
		// window would pass the quality gate.
		var left []queued
		for _, e := range q {
			if !seen[e.id] {
				left = append(left, e)
			}
		}
		sort.Slice(left, func(i, j int) bool {
			if left[i].mmr != left[j].mmr {
				return left[i].mmr < left[j].mmr
			}
			if !left[i].joined.Equal(left[j].joined) {
				return left[i].joined.Before(left[j].joined)
			}
			return left[i].id < left[j].id
		})
		for s := 0; s+size <= len(left); s++ {
			w := left[s : s+size]
			shortest := time.Duration(math.MaxInt64)
			for _, e := range w {
				if d := now.Sub(e.joined); d < shortest {
					shortest = d
				}
			}
			if gap := snakeGap(cfg, w); gap <= allowedDiff(cfg, shortest)-1e-9 {
				t.Fatalf("iter %d: acceptable window left unmatched: %+v (gap %.1f, allowed %.1f)",
					iter, w, gap, allowedDiff(cfg, shortest))
			}
		}
	}
}

// TestFindMatches_DeterministicAcrossEnqueueOrder checks that the result does
// not depend on the order players were enqueued in, even with equal MMRs and
// join times.
func TestFindMatches_DeterministicAcrossEnqueueOrder(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for iter := 0; iter < 500; iter++ {
		cfg := propertyConfigs[iter%len(propertyConfigs)]
		q := randomQueue(rng, 2+rng.Intn(30))
		// Collapse join times so ties on MMR and join time both happen.
		for i := range q {
			q[i].joined = now.Add(-time.Duration(rng.Intn(3)) * time.Minute)
		}

		run := func(order []queued) string {
			mm := matchmaking.NewMatchmaker(cfg)
			for _, e := range order {
				mm.EnqueueAt(newPlayer(e.id, e.mmr), e.joined)
			}
			var s string
			for _, m := range mm.FindMatches(now) {
				s += m.String() + "\n"
			}
			return s
		}

		want := run(q)
		shuffled := append([]queued(nil), q...)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := run(shuffled); got != want {
			t.Fatalf("iter %d: result depends on enqueue order\nfirst:\n%s\nshuffled:\n%s", iter, want, got)
		}
	}
}

// TestFindMatches_NoSelfMatchOnDuplicateEnqueue: enqueueing a player who is
// already queued is a no-op, so they can never be paired with themselves.
func TestFindMatches_NoSelfMatchOnDuplicateEnqueue(t *testing.T) {
	mm := matchmaking.NewMatchmaker(cfg1v1())
	p := newPlayer("a", 1500)
	if !mm.EnqueueAt(p, now) {
		t.Fatal("first enqueue should succeed")
	}
	if mm.EnqueueAt(p, now) {
		t.Fatal("second enqueue of the same player should be refused")
	}
	if got := mm.QueueSize(); got != 1 {
		t.Fatalf("queue size = %d, want 1", got)
	}
	if matches := mm.FindMatches(now); len(matches) != 0 {
		t.Fatalf("expected no match, got %v", matches)
	}
}

// TestFindMatches_DuplicateEnqueueKeepsOriginalJoinTime: a repeated enqueue
// does not reset the player's wait.
func TestFindMatches_DuplicateEnqueueKeepsOriginalJoinTime(t *testing.T) {
	// allowed diff = 0.5 * (100 + 10*wait)
	cfg := matchmaking.QueueConfig{PlayersPerTeam: 1, TeamsPerMatch: 2, BaseSpread: 100, SpreadPerSecond: 10, MinQuality: 0.5}
	mm := matchmaking.NewMatchmaker(cfg)
	mm.EnqueueAt(newPlayer("old", 1000), now.Add(-60*time.Second)) // allowed 350
	mm.EnqueueAt(newPlayer("old", 1000), now)                      // must not reset to 50
	mm.EnqueueAt(newPlayer("b", 1300), now.Add(-60*time.Second))
	matches := mm.FindMatches(now)
	if len(matches) != 1 {
		t.Fatalf("expected the long waiter to be matched, got %d matches", len(matches))
	}
	ids := map[string]bool{matches[0].Teams[0][0].ID: true, matches[0].Teams[1][0].ID: true}
	if !ids["old"] || !ids["b"] {
		t.Fatalf("expected old to be paired with b, got %s", matches[0].String())
	}
}

// TestFindMatches_OldestWaiterFirst: when the longest waiter and a newer pair
// compete for the same neighbour, the longest waiter gets the match. Before,
// windows were taken lowest-MMR first, so a player above a steady stream of
// lower-rated pairs was never matched.
func TestFindMatches_OldestWaiterFirst(t *testing.T) {
	mm := matchmaking.NewMatchmaker(matchmaking.DefaultQueueConfig()) // allowed = 0.6*(200+2w)
	mm.EnqueueAt(newPlayer("a", 1000), now.Add(-60*time.Second))
	mm.EnqueueAt(newPlayer("b", 1010), now.Add(-60*time.Second))    // b's wait: allowed 192 >= 190
	mm.EnqueueAt(newPlayer("old", 1200), now.Add(-300*time.Second)) // oldest, so (b, old) goes first

	matches := mm.FindMatches(now)
	if len(matches) != 1 {
		t.Fatalf("expected 1 match, got %d", len(matches))
	}
	ids := map[string]bool{matches[0].Teams[0][0].ID: true, matches[0].Teams[1][0].ID: true}
	if !ids["old"] || !ids["b"] {
		t.Fatalf("expected old to be paired with b, got %s", matches[0].String())
	}
}

// TestFindMatches_SecondPassPairsNewNeighbours: with longest-waiter-first
// ordering, (b,c) is taken first and blocks both (a,b) and (c,d); a and d only
// become MMR neighbours afterwards and must still be paired in the same call
// rather than on the next tick. Guards the repeat-until-no-match loop.
func TestFindMatches_SecondPassPairsNewNeighbours(t *testing.T) {
	mm := matchmaking.NewMatchmaker(matchmaking.DefaultQueueConfig()) // allowed = 0.6*(200+2w)
	mm.EnqueueAt(newPlayer("a", 1000), now.Add(-200*time.Second))     // allowed 360 >= 300 (a-d)
	mm.EnqueueAt(newPlayer("b", 1150), now.Add(-300*time.Second))
	mm.EnqueueAt(newPlayer("c", 1160), now.Add(-300*time.Second))
	mm.EnqueueAt(newPlayer("d", 1300), now.Add(-200*time.Second))

	matches := mm.FindMatches(now)
	if len(matches) != 2 {
		t.Fatalf("expected 2 matches, got %d: %v", len(matches), matches)
	}
	if mm.QueueSize() != 0 {
		t.Fatalf("expected empty queue, %d left", mm.QueueSize())
	}
}

// TestFindMatches_FutureJoinTimeCountsAsZeroWait: a join time ahead of now
// (clock skew between instances) must not shrink the spread below BaseSpread.
func TestFindMatches_FutureJoinTimeCountsAsZeroWait(t *testing.T) {
	mm := matchmaking.NewMatchmaker(matchmaking.DefaultQueueConfig()) // allowed at zero wait = 120
	mm.EnqueueAt(newPlayer("a", 1000), now.Add(30*time.Second))
	mm.EnqueueAt(newPlayer("b", 1100), now.Add(30*time.Second))
	if matches := mm.FindMatches(now); len(matches) != 1 {
		t.Fatalf("expected a match at the base spread, got %d", len(matches))
	}
}

// TestAllowedGap_MatchesTheQualityGate: a 1v1 pair exactly at AllowedGap is
// matched, and one just past it is not.
func TestAllowedGap_MatchesTheQualityGate(t *testing.T) {
	for _, cfg := range propertyConfigs {
		if cfg.PlayersPerTeam != 1 || cfg.TeamsPerMatch != 2 {
			continue
		}
		for _, wait := range []time.Duration{0, 37 * time.Second, 5 * time.Minute} {
			gap := cfg.AllowedGap(wait)
			if got, want := gap, allowedDiff(cfg, wait); math.Abs(got-want) > 1e-9 {
				t.Fatalf("AllowedGap(%s) = %v, want %v", wait, got, want)
			}
			for _, tc := range []struct {
				gap   float64
				match bool
			}{{gap - 0.5, true}, {gap + 0.5, false}} {
				mm := matchmaking.NewMatchmaker(cfg)
				mm.EnqueueAt(newPlayer("a", 1000), now.Add(-wait))
				mm.EnqueueAt(newPlayer("b", 1000+tc.gap), now.Add(-wait))
				if got := len(mm.FindMatches(now)) == 1; got != tc.match {
					t.Errorf("cfg %+v wait %s gap %.1f: matched %v, want %v", cfg, wait, tc.gap, got, tc.match)
				}
			}
		}
	}
}

// TestFindMatches_ShortestWaiterDrivesSpread: the spread comes from the
// player who joined last, so a long waiter is not paired with a fresh player
// outside the fresh player's allowed gap. With the longest waiter driving it,
// this pair (gap 200, allowed 840 after 600 s) was accepted.
func TestFindMatches_ShortestWaiterDrivesSpread(t *testing.T) {
	mm := matchmaking.NewMatchmaker(matchmaking.DefaultQueueConfig()) // allowed = 0.6*(200+2w)
	mm.EnqueueAt(newPlayer("old", 1500), now.Add(-600*time.Second))
	mm.EnqueueAt(newPlayer("fresh", 1300), now) // allowed 120 < 200
	if matches := mm.FindMatches(now); len(matches) != 0 {
		t.Fatalf("expected no match against a fresh player, got %v", matches)
	}

	// Once the newer player has waited long enough for the gap, they match:
	// 0.6*(200+2w) >= 200 when w >= 66.7 s.
	if matches := mm.FindMatches(now.Add(67 * time.Second)); len(matches) != 1 {
		t.Fatalf("expected a match once both waited, got %d", len(matches))
	}
}

// TestFindMatches_BoundedWaitBetweenWaiters simulates a queue ticking every
// second with a fresh tight pair arriving below two high-rated players each
// tick. The fresh players never widen the spread enough to take a high-rated
// player (a lone long waiter is left to the bot backfill), but the two
// waiters are matched with each other once the later one's allowed spread
// reaches their gap, plus one tick.
func TestFindMatches_BoundedWaitBetweenWaiters(t *testing.T) {
	cfg := matchmaking.DefaultQueueConfig()
	mm := matchmaking.NewMatchmaker(cfg)
	start := now
	mm.EnqueueAt(newPlayer("high", 1500), start)

	// Gap high-higher is 400: allowed reaches 400 when 0.6*(200+2w) >= 400,
	// so w >= 233.4 s of the later join (higher, at +30 s).
	const higherJoin = 30 * time.Second
	const bound = higherJoin + 235*time.Second
	matchedAt := time.Duration(-1)
	for tick := 0; tick < 600 && matchedAt < 0; tick++ {
		at := start.Add(time.Duration(tick) * time.Second)
		if at.Sub(start) == higherJoin {
			mm.EnqueueAt(newPlayer("higher", 1900), at)
		}
		mm.EnqueueAt(newPlayer(fmt.Sprintf("x%d", tick), 1100), at)
		mm.EnqueueAt(newPlayer(fmt.Sprintf("y%d", tick), 1110), at)
		for _, m := range mm.FindMatches(at) {
			ids := map[string]bool{}
			for _, team := range m.Teams {
				for _, p := range team {
					ids[p.ID] = true
				}
			}
			if ids["high"] || ids["higher"] {
				if !ids["high"] || !ids["higher"] {
					t.Fatalf("tick %d: high-rated player paired with a fresh one: %s", tick, m.String())
				}
				matchedAt = at.Sub(start)
			}
		}
	}
	if matchedAt < 0 {
		t.Fatal("the two waiters were never matched")
	}
	if matchedAt > bound {
		t.Fatalf("waiters matched after %s, bound %s", matchedAt, bound)
	}
}

// TestFindMatches_RandomLoadKeepsInvariants runs a queue under random
// arrivals for an hour of simulated one-second ticks and checks after every
// tick that no two remaining MMR neighbours are within their allowed spread:
// a player only keeps waiting while nobody in the queue is within reach.
func TestFindMatches_RandomLoadKeepsInvariants(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	cfg := matchmaking.DefaultQueueConfig()
	mm := matchmaking.NewMatchmaker(cfg)
	type waiting struct {
		mmr    float64
		joined time.Time
	}
	queue := map[string]waiting{}
	next := 0
	for tick := 0; tick < 3600; tick++ {
		at := now.Add(time.Duration(tick) * time.Second)
		// About one arrival every two seconds, MMR spread over 1000..2000.
		if rng.Intn(2) == 0 {
			id := fmt.Sprintf("p%05d", next)
			next++
			mmr := 1000 + rng.Float64()*1000
			mm.EnqueueAt(newPlayer(id, mmr), at)
			queue[id] = waiting{mmr, at}
		}
		for _, m := range mm.FindMatches(at) {
			for _, team := range m.Teams {
				for _, p := range team {
					delete(queue, p.ID)
				}
			}
		}
		if mm.QueueSize() != len(queue) {
			t.Fatalf("tick %d: matchmaker has %d, model has %d", tick, mm.QueueSize(), len(queue))
		}
		ids := make([]string, 0, len(queue))
		for id := range queue {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return queue[ids[i]].mmr < queue[ids[j]].mmr })
		for i := 0; i+1 < len(ids); i++ {
			a, b := queue[ids[i]], queue[ids[i+1]]
			newest := a.joined
			if b.joined.After(newest) {
				newest = b.joined
			}
			if gap := b.mmr - a.mmr; gap <= allowedDiff(cfg, at.Sub(newest))-1e-9 {
				t.Fatalf("tick %d: %s and %s are %.1f apart, allowed %.1f, yet both still wait",
					tick, ids[i], ids[i+1], gap, allowedDiff(cfg, at.Sub(newest)))
			}
		}
	}
}
