package queue

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Time-to-match samples feed the estimated wait returned on enqueue. Each
// human player of a match that started adds how long they waited, from
// joined_at (which a re-queue keeps) to the start, to the list for the ranked
// game and their MMR bracket. The estimate is the median of that list.
const (
	// keyTimeToMatch prefixes the LIST of recent time-to-match samples, in
	// whole seconds, newest first: queue:ttm:{gameID}:{bracket}.
	keyTimeToMatch = "queue:ttm:"

	// ttmBracketWidth is the MMR width of a bracket: bracket = floor(MMR / width).
	ttmBracketWidth = 200

	// ttmWindow is how many recent samples a bracket keeps.
	ttmWindow = 50

	// ttmTTL drops a bracket nobody has matched in for a day, so a quiet
	// bracket does not keep estimating from stale waits.
	ttmTTL = 24 * time.Hour

	// ttmMinSamples is the fewest samples that give an estimate. Below it the
	// estimate is unknown (null) rather than a guess from one or two games.
	ttmMinSamples = 5
)

// timeToMatchKey returns the samples key for gameID and the bracket of mmr.
func timeToMatchKey(gameID string, mmr float64) string {
	bracket := int(math.Floor(mmr / ttmBracketWidth))
	return fmt.Sprintf("%s%s:%d", keyTimeToMatch, gameID, bracket)
}

// recordTimeToMatch adds one sample per human player of a started match.
// Bots and players without a valid join time are skipped. Failures are
// logged: the match already started, and a lost sample only weakens the
// estimate.
func (s *Service) recordTimeToMatch(ctx context.Context, startedAt time.Time, players ...requeueEntry) {
	for _, p := range players {
		joinedAt, err := time.Parse(time.RFC3339, p.joinedAt)
		if err != nil {
			continue
		}
		isBot, err := s.rdb.SIsMember(ctx, keyBotKnown, p.playerID.String()).Result()
		if err != nil {
			slog.WarnContext(ctx, "queue: time-to-match bot check failed", "player_id", p.playerID, "error", err)
			continue
		}
		if isBot {
			continue
		}
		wait := max(0, int(startedAt.Sub(joinedAt).Seconds()))
		key := timeToMatchKey(s.rankedGameID, p.mmr)
		pipe := s.rdb.TxPipeline()
		pipe.LPush(ctx, key, wait)
		pipe.LTrim(ctx, key, 0, ttmWindow-1)
		pipe.Expire(ctx, key, ttmTTL)
		if _, err := pipe.Exec(ctx); err != nil {
			slog.WarnContext(ctx, "queue: record time-to-match", "player_id", p.playerID, "error", err)
		}
	}
}

// estimatedWait returns the median recent time-to-match, in seconds, for
// the ranked game and the bracket of mmr, or nil when the bracket has fewer
// than ttmMinSamples samples or cannot be read.
func (s *Service) estimatedWait(ctx context.Context, playerID uuid.UUID, mmr float64) *int {
	raw, err := s.rdb.LRange(ctx, timeToMatchKey(s.rankedGameID, mmr), 0, ttmWindow-1).Result()
	if err != nil {
		slog.WarnContext(ctx, "queue: read time-to-match", "player_id", playerID, "error", err)
		return nil
	}
	samples := make([]int, 0, len(raw))
	for _, v := range raw {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			continue
		}
		samples = append(samples, n)
	}
	if len(samples) < ttmMinSamples {
		return nil
	}
	m := median(samples)
	return &m
}

// median returns the middle value of samples, or the rounded mean of the two
// middle values for an even count. samples must not be empty.
func median(samples []int) int {
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return int(math.Round(float64(sorted[mid-1]+sorted[mid]) / 2))
}
