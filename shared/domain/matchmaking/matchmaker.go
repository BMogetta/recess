// Package matchmaking provides a queue-based matchmaker that groups players
// into balanced matches based on their hidden MMR.
//
// # Design
//
// The matchmaker holds a queue of players, each at most once (a repeated
// enqueue is refused, so nobody can be paired with themselves). When asked
// to form matches it:
//
//  1. Sorts the queue by MMR (ties: earlier join first, then player ID, so
//     the result does not depend on enqueue order).
//  2. Evaluates every contiguous window of PlayersPerTeam * TeamsPerMatch
//     players.
//  3. Within each window, assigns players to teams via snake draft
//     (zigzag ordering) so each team gets a balanced mix of the strongest
//     and weakest candidates in the window.
//  4. Keeps the windows whose quality is at or above MinQuality and accepts
//     non-overlapping ones longest waiter first (then best quality, then
//     lowest MMR).
//  5. Repeats on the players left until a pass forms no match, so players
//     who become MMR neighbours once the players between them are matched
//     are paired in the same call.
//
// # Quality metric
//
//	Quality = 1 - (maxTeamMMR - minTeamMMR) / MaxAcceptableSpread
//
// MaxAcceptableSpread widens linearly with the shortest individual wait time
// in the window, that is the wait of the player who joined last (a join time
// in the future counts as zero wait):
//
//	MaxAcceptableSpread = BaseSpread + WaitSeconds * SpreadPerSecond
//
// so the widest team-average gap a match may have is
//
//	(1 - MinQuality) * MaxAcceptableSpread
//
// With the defaults (BaseSpread 200, SpreadPerSecond 2, MinQuality 0.4) that
// is 120 MMR at zero wait, plus 1.2 MMR per second waited. There is no cap.
//
// Using the shortest wait means every player in a match has waited long
// enough to accept its gap: a long waiter does not drag a player who just
// joined into a wide match. Two players who both wait are matched once the
// spread of the more recent one reaches their gap. A lone long waiter whose
// only neighbours keep arriving fresh is not matched by widening the spread;
// the ranked queue covers that case with a bot backfill.
//
// Windows are still taken longest waiter first, so a fresh pair cannot take
// a neighbour that a longer waiter could already be matched with, and a
// player keeps waiting only while no window around them is acceptable.
//
// # Snake draft example (3v3, sorted MMRs [1200..1700])
//
//	Pass 1 (→): T1=1200, T2=1300
//	Pass 2 (←): T2=1400, T1=1500
//	Pass 3 (→): T1=1600, T2=1700
//	T1 avg = (1200+1500+1600)/3 = 1433
//	T2 avg = (1300+1400+1700)/3 = 1467   → difference = 34 MMR
package matchmaking

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/recess/shared/domain/rating"
)

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

// QueueConfig controls matchmaking behaviour.
type QueueConfig struct {
	// PlayersPerTeam is the team size (e.g. 1 for 1v1, 5 for 5v5).
	PlayersPerTeam int

	// TeamsPerMatch is the number of opposing teams (2 for standard,
	// 4 for a 2v2v2v2, etc.).
	TeamsPerMatch int

	// BaseSpread is MaxAcceptableSpread at zero wait. The widest accepted
	// gap between the strongest and weakest team is
	// (1 - MinQuality) * MaxAcceptableSpread, not BaseSpread itself.
	BaseSpread float64

	// SpreadPerSecond widens the acceptable spread by this amount for each
	// second the most recently joined player in the window has been queued.
	// Default 2.0 means after 60 s the spread relaxes by 120 MMR, which
	// widens the accepted gap by 72 MMR at the default MinQuality of 0.4.
	SpreadPerSecond float64

	// MinQuality is the minimum quality score [0, 1] a match must reach
	// before it is emitted. Set to 0 to accept any match.
	MinQuality float64
}

// DefaultQueueConfig returns sensible defaults for competitive 1v1.
// Callers building 5v5 or multi-team modes should adjust PlayersPerTeam
// and TeamsPerMatch accordingly.
func DefaultQueueConfig() QueueConfig {
	return QueueConfig{
		PlayersPerTeam:  1,
		TeamsPerMatch:   2,
		BaseSpread:      200,
		SpreadPerSecond: 2.0,
		MinQuality:      0.4,
	}
}

// AllowedGap is the widest MMR gap a 1v1 pair passes the quality gate with,
// given the shortest wait of the two (the newer join): a pair is accepted
// when its gap is at most (1 - MinQuality) * MaxAcceptableSpread. A negative
// wait counts as zero, as in FindMatches.
func (c QueueConfig) AllowedGap(shortestWait time.Duration) float64 {
	spread := c.BaseSpread + c.SpreadPerSecond*max(0, shortestWait.Seconds())
	return (1 - c.MinQuality) * spread
}

// ---------------------------------------------------------------------------
// Queue entry
// ---------------------------------------------------------------------------

// QueueEntry represents a single player waiting for a match.
type QueueEntry struct {
	Player   *rating.Player
	JoinedAt time.Time
}

// ---------------------------------------------------------------------------
// ProposedMatch
// ---------------------------------------------------------------------------

// ProposedMatch groups players into teams, ready to start a game.
type ProposedMatch struct {
	Teams   [][]*rating.Player // Teams[i] = players assigned to team i.
	Quality float64            // Quality score in [0, 1].
}

func (pm *ProposedMatch) String() string {
	s := fmt.Sprintf("Match(quality=%.2f) ", pm.Quality)
	for i, t := range pm.Teams {
		s += fmt.Sprintf("Team%d[", i+1)
		for j, p := range t {
			if j > 0 {
				s += ","
			}
			s += fmt.Sprintf("%s(%.0f)", p.ID, p.MMR)
		}
		s += "] "
	}
	return s
}

// ---------------------------------------------------------------------------
// Matchmaker
// ---------------------------------------------------------------------------

// Matchmaker is a thread-safe, queue-based matchmaker.
type Matchmaker struct {
	mu     sync.Mutex
	queue  []QueueEntry
	queued map[string]struct{} // player IDs in queue, to refuse duplicates
	cfg    QueueConfig
}

// NewMatchmaker creates a Matchmaker with the given config.
func NewMatchmaker(cfg QueueConfig) *Matchmaker {
	return &Matchmaker{cfg: cfg, queued: make(map[string]struct{})}
}

// Enqueue adds a player to the matchmaking queue with the current time.
// It returns false, and changes nothing, if the player is already queued.
func (m *Matchmaker) Enqueue(p *rating.Player) bool {
	return m.EnqueueAt(p, time.Now())
}

// EnqueueAt adds a player with an explicit join time. Useful for testing
// wait-time-dependent spread relaxation without sleeping. It returns false,
// and keeps the original join time, if the player is already queued: a
// player can never sit in the queue twice and be paired with themselves.
func (m *Matchmaker) EnqueueAt(p *rating.Player, joinedAt time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.queued[p.ID]; ok {
		return false
	}
	m.queued[p.ID] = struct{}{}
	m.queue = append(m.queue, QueueEntry{Player: p, JoinedAt: joinedAt})
	return true
}

// QueueSize returns the number of players currently waiting.
func (m *Matchmaker) QueueSize() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.queue)
}

// FindMatches attempts to form as many balanced matches as possible from the
// current queue. Players that are matched are removed from the queue.
// now is used to compute per-player wait times; pass time.Now() in production.
//
// Matches are emitted longest waiter first. Passes repeat until one forms no
// match, so players who become MMR neighbours once the players between them
// are matched are still paired in this call.
func (m *Matchmaker) FindMatches(now time.Time) []ProposedMatch {
	m.mu.Lock()
	defer m.mu.Unlock()

	size := m.cfg.PlayersPerTeam * m.cfg.TeamsPerMatch
	if size <= 0 || len(m.queue) < size {
		return nil
	}

	// Sort by MMR so contiguous windows are skill-balanced. Join time, then
	// player ID, break ties so the result does not depend on enqueue order.
	sort.Slice(m.queue, func(i, j int) bool {
		a, b := m.queue[i], m.queue[j]
		if a.Player.MMR != b.Player.MMR {
			return a.Player.MMR < b.Player.MMR
		}
		if !a.JoinedAt.Equal(b.JoinedAt) {
			return a.JoinedAt.Before(b.JoinedAt)
		}
		return a.Player.ID < b.Player.ID
	})

	var matches []ProposedMatch
	for len(m.queue) >= size {
		found := m.matchPass(now, size)
		if len(found) == 0 {
			break
		}
		matches = append(matches, found...)
	}
	return matches
}

// candidate is a contiguous window that passes the quality gate.
type candidate struct {
	start   int
	oldest  time.Time // earliest join: orders candidates
	quality float64
	teams   [][]*rating.Player
}

// matchPass evaluates every contiguous window of the MMR-sorted queue,
// accepts non-overlapping windows that pass the quality gate (longest waiter
// first, then best quality, then lowest MMR) and removes their players.
func (m *Matchmaker) matchPass(now time.Time, size int) []ProposedMatch {
	var cands []candidate
	for start := 0; start+size <= len(m.queue); start++ {
		entries := m.queue[start : start+size]

		// MaxAcceptableSpread is driven by the shortest waiter in the window,
		// while the longest waiter orders the candidates. A join time ahead
		// of now (clock skew between instances) counts as zero wait rather
		// than shrinking the spread below BaseSpread.
		oldest, newest := entries[0].JoinedAt, entries[0].JoinedAt
		for _, e := range entries[1:] {
			if e.JoinedAt.Before(oldest) {
				oldest = e.JoinedAt
			}
			if e.JoinedAt.After(newest) {
				newest = e.JoinedAt
			}
		}
		waitSec := max(0, now.Sub(newest).Seconds())
		maxSpread := m.cfg.BaseSpread + m.cfg.SpreadPerSecond*waitSec

		teams := m.snakeDraft(entries)
		quality := matchQuality(teams, maxSpread)
		if quality < m.cfg.MinQuality {
			continue
		}
		cands = append(cands, candidate{start: start, oldest: oldest, quality: quality, teams: teams})
	}
	if len(cands) == 0 {
		return nil
	}

	// cands is in start order, so a stable sort keeps lowest MMR first on
	// equal wait and quality.
	sort.SliceStable(cands, func(i, j int) bool {
		if !cands[i].oldest.Equal(cands[j].oldest) {
			return cands[i].oldest.Before(cands[j].oldest)
		}
		return cands[i].quality > cands[j].quality
	})

	used := make([]bool, len(m.queue))
	var matches []ProposedMatch
	for _, c := range cands {
		free := true
		for k := c.start; k < c.start+size; k++ {
			if used[k] {
				free = false
				break
			}
		}
		if !free {
			continue
		}
		for k := c.start; k < c.start+size; k++ {
			used[k] = true
		}
		matches = append(matches, ProposedMatch{Teams: c.teams, Quality: c.quality})
	}

	// Remove matched players from the queue, keeping MMR order.
	newQueue := m.queue[:0]
	for i, e := range m.queue {
		if used[i] {
			delete(m.queued, e.Player.ID)
			continue
		}
		newQueue = append(newQueue, e)
	}
	clear(m.queue[len(newQueue):])
	m.queue = newQueue
	return matches
}

// snakeDraft assigns an MMR-sorted window to teams in zigzag order, so each
// team receives a mix of high and low rated players in the window.
func (m *Matchmaker) snakeDraft(entries []QueueEntry) [][]*rating.Player {
	teams := make([][]*rating.Player, m.cfg.TeamsPerMatch)
	for i := range teams {
		teams[i] = make([]*rating.Player, 0, m.cfg.PlayersPerTeam)
	}
	idx := 0
	forward := true
	for _, e := range entries {
		teams[idx] = append(teams[idx], e.Player)
		if forward {
			idx++
			if idx >= m.cfg.TeamsPerMatch {
				idx = m.cfg.TeamsPerMatch - 1
				forward = false
			}
		} else {
			idx--
			if idx < 0 {
				idx = 0
				forward = true
			}
		}
	}
	return teams
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// matchQuality returns a quality score in [0, 1].
//
//	Quality = 1 - (maxTeamMMR - minTeamMMR) / maxSpread
func matchQuality(teams [][]*rating.Player, maxSpread float64) float64 {
	if maxSpread <= 0 {
		return 0
	}
	minMMR := avgMMR(teams[0])
	maxMMR := minMMR
	for _, t := range teams[1:] {
		mmr := avgMMR(t)
		if mmr < minMMR {
			minMMR = mmr
		}
		if mmr > maxMMR {
			maxMMR = mmr
		}
	}
	q := 1.0 - (maxMMR-minMMR)/maxSpread
	if q < 0 {
		return 0
	}
	if q > 1 {
		return 1
	}
	return q
}

// avgMMR returns the mean MMR of a group of players.
func avgMMR(players []*rating.Player) float64 {
	if len(players) == 0 {
		return 0
	}
	sum := 0.0
	for _, p := range players {
		sum += p.MMR
	}
	return sum / float64(len(players))
}
