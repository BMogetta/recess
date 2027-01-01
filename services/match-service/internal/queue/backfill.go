// Ranked bot backfill — injects idle bots into the queue when a human has been
// waiting long enough with no human opponent in reach that the match is
// unlikely to arrive organically.
//
// # Why this lives inside the matchmaker tick
//
// Tick runs BackfillScan right after the main pairing pass, while still
// holding queue:lock. Both read the same Redis state (queue:ranked,
// queue:meta:*) and both need mutual exclusion with other match-service
// instances, so sharing the tick and the lock keeps the detector simple.
//
// # Alternative: Asynq periodic task
//
// The backfill detector could also run as a standalone Asynq periodic task
// with its own cron and worker pool. That approach has benefits we did not
// need for Phase 3, but if any of these pressures show up we should migrate:
//
//   - Independent cadence: if the backfill scan should run more (or less)
//     frequently than the matchmaker tick.
//   - Automatic retries: Asynq persists tasks and retries on failure. The
//     current ticker has no retry — a panic or transient Redis error drops
//     a single tick silently.
//   - Separate observability: Asynqmon surfaces the task as its own queue
//     with duration / failure metrics, rather than lumping everything under
//     the matchmaker tick.
//   - Worker pool isolation: a slow matchmaker run would delay the next
//     backfill scan today; on Asynq they run in independent pools.
//
// The scan logic below does not care about its trigger — extracting it to
// an Asynq handler is purely a wiring change.
//
// # Bot identification
//
// The detector distinguishes humans from bots via `bot:known` (SET populated
// by bot-runner at startup). A queued ID that is *not* in bot:known is
// treated as human. `bot:available` is the subset of known bots that are
// idle and eligible for activation; a bot removes itself from the set while
// it is playing and re-adds on completion.
//
// Activation is published as an Asynq task targeted at one specific bot
// (task type "bot:activate:<botID>", queue "bot-activate:<botID>"). Each bot
// in bot-runner runs an Asynq server that listens only on its own queue.
// Routing by queue matters: an Asynq server dequeues every task in the
// queues it serves whatever the type, so a shared queue let one bot pick up
// another bot's task, fail with "handler not found" and archive it (MaxRetry
// is 0), leaving the target bot out of bot:available for good.
// Migrated from Pub/Sub in P3.6 Phase 3a.
//
// # Race model
//
// The SREM on bot:available doubles as an atomic claim — if two scans
// somehow both selected the same bot, only one SREM returns 1 and the other
// aborts. queue:lock (held by Tick) already prevents concurrent scans; the
// SREM is defense-in-depth. Calling BackfillScan directly skips the lock.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	sharedevents "github.com/recess/shared/events"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
)

// ---------------------------------------------------------------------------
// Redis keys
// ---------------------------------------------------------------------------

const (
	// keyBotKnown is the SET of every bot player UUID that has registered
	// with the service. Populated by bot-runner at startup.
	keyBotKnown = "bot:known"

	// keyBotAvailable is the SET of bot UUIDs that are currently idle and
	// eligible to be injected into the queue.
	keyBotAvailable = "bot:available"

	// QueueBotActivatePrefix prefixes the per-bot Asynq queue carrying that
	// bot's activation tasks. The full name is BotActivateQueue(botID).
	QueueBotActivatePrefix = sharedevents.QueueBotActivatePrefix

	// taskTypeBotActivatePrefix is the literal prefix all bot-activate task
	// types share. The full type is taskTypeBotActivatePrefix + botID.
	taskTypeBotActivatePrefix = sharedevents.TaskBotActivatePrefix

	// keyBackfillPair prefixes the STRING bot ID -> human ID written when a
	// bot is reserved for a human. The matchmaking tick pairs the two
	// without the spread check once both are queued and unmatched.
	keyBackfillPair = "queue:backfill:"

	// BotActivateTimeout is the Asynq timeout of a bot activation task. The
	// task covers only the activation (login, join the queue, accept, join
	// the room) and completes once the bot is in its game; the game runs in
	// bot-runner's own lifecycle. bot-runner waits at most 45 s for its
	// match, so this leaves room for login and the room join.
	BotActivateTimeout = 2 * time.Minute

	// backfillPairTTL bounds keyBackfillPair. An activation that has not put
	// the bot in the queue by then has timed out.
	backfillPairTTL = BotActivateTimeout
)

// BotActivateTaskType returns the Asynq task type used to activate a
// specific bot. bot-runner registers a handler under this exact string.
func BotActivateTaskType(botID uuid.UUID) string {
	return taskTypeBotActivatePrefix + botID.String()
}

// BotActivateQueue returns the Asynq queue that only botID's server serves.
// bot-runner listens on this exact string.
func BotActivateQueue(botID uuid.UUID) string {
	return QueueBotActivatePrefix + botID.String()
}

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

// BackfillConfig controls the backfill detector.
type BackfillConfig struct {
	// Enabled toggles the feature. When false, BackfillScan is a no-op.
	Enabled bool

	// Threshold is how long a human with no human opponent in reach waits
	// before a bot is reserved for them.
	Threshold time.Duration

	// MaxActive caps the number of bots that can be simultaneously queued
	// or in a match. Computed as SCARD(bot:known) - SCARD(bot:available), so
	// a bot left in bot:known by a crashed runner that never restarts keeps
	// counting as active.
	MaxActive int
}

// DefaultBackfillConfig returns the recommended defaults: disabled, 15 s
// threshold, 3 concurrent bots.
func DefaultBackfillConfig() BackfillConfig {
	return BackfillConfig{
		Enabled:   false,
		Threshold: 15 * time.Second,
		MaxActive: 3,
	}
}

// SetBackfillConfig replaces the service's backfill configuration.
// Safe to call during initialization; not goroutine-safe thereafter.
func (s *Service) SetBackfillConfig(cfg BackfillConfig) {
	s.backfillCfg = cfg
}

// ---------------------------------------------------------------------------
// Scan
// ---------------------------------------------------------------------------

// activatePayload is the body of a bot activation task, shared with
// bot-runner. HumanID and IssuedAt let bot-runner drop an activation that
// outlived its reason (for example one left pending while the runner was
// down).
type activatePayload = sharedevents.BotActivate

// BackfillScan reserves a bot for every queued human who has waited past the
// threshold and has no acceptable human opponent in the queue right now, so
// no human waits out the queue limit while bots are available. Before that it
// releases reservations that no longer serve anyone.
//
// Each target gets the closest-MMR bot still in bot:available, one bot per
// human, longest waiter first, until BACKFILL_MAX_ACTIVE bots are busy or no
// bot is left. The reservation lives in keyBackfillPair (bot -> human); the
// matchmaking tick keeps a reserved bot out of the matchmaker and pairs it
// only with its human, without the spread check.
//
// Safe to call every matchmaker tick: it short-circuits if disabled, if the
// queue is empty, or if nobody qualifies. Tick runs it under queue:lock.
func (s *Service) BackfillScan(ctx context.Context) {
	cfg := s.backfillCfg
	if !cfg.Enabled {
		return
	}

	queued, err := s.rdb.ZRangeWithScores(ctx, keyQueueSortedSet, 0, -1).Result()
	if err != nil {
		slog.ErrorContext(ctx, "backfill: zrange queue", "error", err)
		return
	}
	knownBots, err := s.rdb.SMembers(ctx, keyBotKnown).Result()
	if err != nil {
		slog.ErrorContext(ctx, "backfill: smembers known", "error", err)
		return
	}
	botSet := make(map[string]struct{}, len(knownBots))
	for _, id := range knownBots {
		botSet[id] = struct{}{}
	}

	inQueue := make(map[string]float64, len(queued))
	for _, z := range queued {
		id, _ := z.Member.(string)
		inQueue[id] = z.Score
	}

	reservations, err := s.backfillReservations(ctx, knownBots)
	if err != nil {
		slog.ErrorContext(ctx, "backfill: read reservations", "error", err)
		return
	}
	reserved := s.releaseStaleReservations(ctx, reservations, inQueue)

	targets, err := s.backfillTargets(ctx, queued, botSet, reserved, cfg.Threshold)
	if err != nil {
		slog.ErrorContext(ctx, "backfill: find targets", "error", err)
		return
	}
	if len(targets) == 0 {
		return
	}

	available, err := s.rdb.SMembers(ctx, keyBotAvailable).Result()
	if err != nil {
		slog.ErrorContext(ctx, "backfill: smembers available", "error", err)
		return
	}
	pool := s.botPool(ctx, available)
	active := len(knownBots) - len(available)

	for _, target := range targets {
		if active >= cfg.MaxActive {
			slog.DebugContext(ctx, "backfill: max active reached", "active", active, "max", cfg.MaxActive)
			return
		}
		botID, ok := pool.closest(target.mmr)
		if !ok {
			return
		}
		pool.remove(botID)
		if s.activateBot(ctx, botID, target) {
			active++
		}
	}
}

// backfillTarget is a human the scan reserves a bot for.
type backfillTarget struct {
	id       uuid.UUID
	mmr      float64
	joinedAt time.Time
}

// backfillReservations returns the live reservations as bot ID -> human ID.
func (s *Service) backfillReservations(ctx context.Context, knownBots []string) (map[string]string, error) {
	out := make(map[string]string)
	if len(knownBots) == 0 {
		return out, nil
	}
	keys := make([]string, len(knownBots))
	for i, id := range knownBots {
		keys[i] = keyBackfillPair + id
	}
	vals, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	for i, v := range vals {
		if human, ok := v.(string); ok && human != "" {
			out[knownBots[i]] = human
		}
	}
	return out, nil
}

// releaseStaleReservations drops reservations that no longer serve anyone
// and returns the set of humans that still hold one. A reservation is stale
// when its human is no longer queued (matched with someone else, left,
// banned or evicted) or when its bot is back in bot:available (its
// activation was dropped or failed). A released bot that already joined the
// queue is taken out of it and told so with queue_left, so it does not sit
// there until bot-runner's match wait runs out.
func (s *Service) releaseStaleReservations(ctx context.Context, reservations map[string]string, inQueue map[string]float64) map[string]struct{} {
	reserved := make(map[string]struct{}, len(reservations))
	for botIDStr, humanID := range reservations {
		_, humanQueued := inQueue[humanID]
		botAvailable, err := s.rdb.SIsMember(ctx, keyBotAvailable, botIDStr).Result()
		if err != nil {
			slog.ErrorContext(ctx, "backfill: reservation availability check", "bot", botIDStr, "error", err)
			reserved[humanID] = struct{}{}
			continue
		}
		if humanQueued && !botAvailable {
			reserved[humanID] = struct{}{}
			continue
		}
		if err := s.rdb.Del(ctx, keyBackfillPair+botIDStr).Err(); err != nil {
			slog.ErrorContext(ctx, "backfill: release reservation", "bot", botIDStr, "error", err)
			continue
		}
		slog.InfoContext(ctx, "backfill: reservation released", "bot", botIDStr, "human", humanID,
			"human_queued", humanQueued, "bot_available", botAvailable)
		if _, botQueued := inQueue[botIDStr]; !botQueued {
			continue
		}
		botID, err := uuid.Parse(botIDStr)
		if err != nil {
			continue
		}
		removed, err := s.Dequeue(ctx, botID)
		if err != nil {
			slog.ErrorContext(ctx, "backfill: dequeue released bot", "bot", botIDStr, "error", err)
			continue
		}
		if removed {
			s.publishToPlayer(ctx, botID, sharedws.Event{
				Type:    sharedws.EventQueueLeft,
				Payload: map[string]any{"reason": "backfill_released"},
			})
		}
	}
	return reserved
}

// backfillTargets returns, longest waiter first, the queued humans without a
// reservation who waited at least threshold and have no acceptable human
// opponent in the queue: no other queued human within the allowed gap of the
// pair (the matchmaker's spread, from the newer join). A missing or
// malformed join time is treated as "not yet", so a human whose metadata is
// not written yet is never targeted.
func (s *Service) backfillTargets(ctx context.Context, queued []redis.Z, bots, reserved map[string]struct{}, threshold time.Duration) ([]backfillTarget, error) {
	var humans []redis.Z
	for _, z := range queued {
		id, _ := z.Member.(string)
		if _, isBot := bots[id]; !isBot {
			humans = append(humans, z)
		}
	}
	if len(humans) == 0 {
		return nil, nil
	}

	pipe := s.rdb.Pipeline()
	cmds := make([]*redis.StringCmd, len(humans))
	for i, z := range humans {
		id, _ := z.Member.(string)
		cmds[i] = pipe.HGet(ctx, keyQueueMeta+id, "joined_at")
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("hget joined_at: %w", err)
	}
	type human struct {
		id       string
		mmr      float64
		joinedAt time.Time
		known    bool
	}
	all := make([]human, len(humans))
	for i, z := range humans {
		id, _ := z.Member.(string)
		all[i] = human{id: id, mmr: z.Score}
		if t, err := time.Parse(time.RFC3339, cmds[i].Val()); err == nil && cmds[i].Err() == nil {
			all[i].joinedAt, all[i].known = t, true
		}
	}

	now := s.now()
	var out []backfillTarget
	for i, h := range all {
		if _, ok := reserved[h.id]; ok || !h.known || now.Sub(h.joinedAt) < threshold {
			continue
		}
		hasOpponent := false
		for j, o := range all {
			if i == j {
				continue
			}
			newest := h.joinedAt
			if o.known && o.joinedAt.After(newest) {
				newest = o.joinedAt
			} else if !o.known {
				newest = now
			}
			if math.Abs(h.mmr-o.mmr) <= s.queueCfg.AllowedGap(now.Sub(newest)) {
				hasOpponent = true
				break
			}
		}
		if hasOpponent {
			continue
		}
		id, err := uuid.Parse(h.id)
		if err != nil {
			continue
		}
		out = append(out, backfillTarget{id: id, mmr: h.mmr, joinedAt: h.joinedAt})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].joinedAt.Equal(out[j].joinedAt) {
			return out[i].joinedAt.Before(out[j].joinedAt)
		}
		return out[i].id.String() < out[j].id.String()
	})
	return out, nil
}

// activateBot claims botID for target and enqueues its activation. It
// returns whether the bot was activated; on any failure the bot goes back to
// bot:available and the reservation is removed.
func (s *Service) activateBot(ctx context.Context, botID uuid.UUID, target backfillTarget) bool {
	// Atomic claim. SREM returning 0 means another scan beat us to it:
	// abort rather than risk a double activation.
	removed, err := s.rdb.SRem(ctx, keyBotAvailable, botID.String()).Result()
	if err != nil || removed == 0 {
		return false
	}
	if s.asynqClient == nil {
		slog.ErrorContext(ctx, "backfill: asynq client not configured")
		_ = s.rdb.SAdd(ctx, keyBotAvailable, botID.String()).Err()
		return false
	}
	// Record the pairing before the bot can join, so the first tick that
	// sees it queued already knows who it was activated for.
	if err := s.rdb.Set(ctx, keyBackfillPair+botID.String(), target.id.String(), backfillPairTTL).Err(); err != nil {
		slog.ErrorContext(ctx, "backfill: record pair", "bot", botID, "error", err)
		_ = s.rdb.SAdd(ctx, keyBotAvailable, botID.String()).Err()
		return false
	}
	payload, _ := json.Marshal(activatePayload{
		PlayerID: botID.String(),
		HumanID:  target.id.String(),
		IssuedAt: time.Now().UTC(),
	})
	task := asynq.NewTask(BotActivateTaskType(botID), payload)
	// No retries: a retried activation would queue a second copy of the bot
	// or replay one that already reached its game. A lost activation is
	// recovered by bot-runner's reconciler returning the bot to the pool.
	if _, err := s.asynqClient.Enqueue(task,
		asynq.Queue(BotActivateQueue(botID)),
		asynq.MaxRetry(0),
		asynq.Timeout(BotActivateTimeout),
		asynq.Retention(2*time.Minute),
	); err != nil {
		slog.ErrorContext(ctx, "backfill: enqueue activate", "bot", botID, "error", err)
		_ = s.rdb.Del(ctx, keyBackfillPair+botID.String()).Err()
		_ = s.rdb.SAdd(ctx, keyBotAvailable, botID.String()).Err()
		return false
	}
	slog.InfoContext(ctx, "backfill: bot activated",
		"bot", botID,
		"human", target.id,
		"human_mmr", target.mmr,
		"waited_secs", int(s.now().Sub(target.joinedAt).Seconds()),
	)
	return true
}

// botPool is the scan's view of the idle bots and their MMR.
type botPool map[uuid.UUID]float64

// botPool fetches the MMR of every available bot once per scan. A bot whose
// rating lookup fails is left out of this scan but stays in bot:available.
func (s *Service) botPool(ctx context.Context, available []string) botPool {
	pool := make(botPool, len(available))
	for _, idStr := range available {
		id, err := uuid.Parse(idStr)
		if err != nil {
			continue
		}
		mmr, err := s.botMMR(ctx, id)
		if err != nil {
			slog.DebugContext(ctx, "backfill: rating lookup failed", "bot", id, "error", err)
			continue
		}
		pool[id] = mmr
	}
	return pool
}

// closest returns the bot whose MMR is nearest target; ties go to the lower
// bot ID so the pick does not depend on map order.
func (p botPool) closest(target float64) (uuid.UUID, bool) {
	var best uuid.UUID
	bestDelta := math.MaxFloat64
	found := false
	for id, mmr := range p {
		d := math.Abs(mmr - target)
		if !found || d < bestDelta || (d == bestDelta && id.String() < best.String()) {
			best, bestDelta, found = id, d, true
		}
	}
	return best, found
}

func (p botPool) remove(id uuid.UUID) { delete(p, id) }

// botMMR fetches a bot's current MMR via rating-service gRPC.
func (s *Service) botMMR(ctx context.Context, botID uuid.UUID) (float64, error) {
	if s.ratingClient == nil {
		return 0, fmt.Errorf("no rating client")
	}
	// Short timeout — we run on a 5 s tick; one rating call per bot must
	// stay well under that budget.
	callCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	resp, err := s.ratingClient.GetRating(callCtx, &ratingv1.GetRatingRequest{
		PlayerId: botID.String(),
		GameId:   s.rankedGameID,
	})
	if err != nil {
		return 0, err
	}
	return resp.Mmr, nil
}
