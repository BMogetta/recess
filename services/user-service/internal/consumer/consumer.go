// Package consumer reads game events for achievement tracking.
//
// game.session.finished is consumed via Redis Streams (consumer group
// "user-service") so multiple replicas can run without re-evaluating
// the same session N times.
package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/achievements"
	"github.com/recess/shared/events"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/streams"
)

const (
	streamGameSessionFinished = "game.session.finished"
	consumerGroup             = "user-service"
)

// FlagAchievementsEnabled gates achievement evaluation. When OFF, the consumer
// still drains the stream (so backlog doesn't grow) but skips any progress
// updates. Existing rows in the DB stay visible.
const FlagAchievementsEnabled = "achievements-enabled"

// AchievementPublisher publishes achievement unlock events.
type AchievementPublisher interface {
	PublishAchievementUnlocked(ctx context.Context, playerID, achievementKey string, tier int, tierName string)
}

// Consumer reads game.session.finished and evaluates achievements.
type Consumer struct {
	worker *streams.Worker
	store  store.Store
	pub    AchievementPublisher
	log    *slog.Logger
	flags  featureflags.Checker
}

// New constructs a Consumer. flags may be nil — evaluation treats an absent
// client as "flag unknown" and uses the default-on behavior. consumerName
// is the per-instance identity (typically the pod hostname) so XAUTOCLAIM
// can tell replicas apart.
func New(rdb *redis.Client, st store.Store, pub AchievementPublisher, log *slog.Logger, flags featureflags.Checker, consumerName string) *Consumer {
	c := &Consumer{store: st, pub: pub, log: log, flags: flags}
	c.worker = streams.NewWorker(
		rdb,
		streamGameSessionFinished,
		consumerGroup,
		consumerName,
		c.handle,
		streams.WithLogger(log),
	)
	return c
}

// Run blocks until ctx is cancelled.
func (c *Consumer) Run(ctx context.Context) error {
	c.log.InfoContext(ctx, "achievement consumer starting", "stream", streamGameSessionFinished, "group", consumerGroup)
	return c.worker.Run(ctx)
}

func (c *Consumer) handle(ctx context.Context, payload []byte) error {
	var evt events.GameSessionFinished
	if err := json.Unmarshal(payload, &evt); err != nil {
		return fmt.Errorf("unmarshal GameSessionFinished: %w", err)
	}

	if evt.Aborted() {
		c.log.DebugContext(ctx, "aborted session; no achievements", "session_id", evt.SessionID, "ended_by", evt.EndedBy)
		return nil
	}

	// Flag OFF → drop the event on the floor (already decoded, so parse
	// errors still surface). Players will not get credit for this session;
	// previously recorded achievements stay intact.
	if c.flags != nil && !c.flags.IsEnabled(FlagAchievementsEnabled, true) {
		c.log.DebugContext(ctx, "achievements-enabled is OFF; skipping", "session_id", evt.SessionID)
		return nil
	}

	sessionID, err := uuid.Parse(evt.SessionID)
	if err != nil {
		// Permanent: retrying cannot fix it, so drop instead of filling the DLQ.
		c.log.ErrorContext(ctx, "invalid session_id, skipping event", "session_id", evt.SessionID, "error", err)
		return nil
	}

	// Errors are returned so the Streams worker retries or dead-letters the
	// event. Players already applied on a previous attempt are skipped by the
	// store, so a retry only redoes the ones that failed.
	var errs []error
	for _, sp := range evt.Players {
		if err := c.evaluatePlayer(ctx, evt, sessionID, sp); err != nil {
			errs = append(errs, fmt.Errorf("player %s: %w", sp.PlayerID, err))
		}
	}
	return errors.Join(errs...)
}

func (c *Consumer) evaluatePlayer(ctx context.Context, evt events.GameSessionFinished, sessionID uuid.UUID, sp events.SessionPlayer) error {
	playerID, err := uuid.Parse(sp.PlayerID)
	if err != nil {
		// Permanent: skip this player without holding back the others.
		c.log.ErrorContext(ctx, "invalid player_id, skipping player", "player_id", sp.PlayerID, "session_id", evt.SessionID, "error", err)
		return nil
	}

	var unlocks []achievements.Unlock
	applied, err := c.store.ApplySessionAchievements(ctx, sessionID, playerID, func(existing []store.PlayerAchievement) []store.AchievementUpdate {
		currentState := make(map[string]achievements.Progress, len(existing))
		for _, a := range existing {
			currentState[a.AchievementKey] = achievements.Progress{
				Tier:     a.Tier,
				Progress: a.Progress,
			}
		}

		// Each Definition.ComputeProgress closure derives its own new-progress
		// value from the event + outcome + cur, so no per-achievement
		// parameters need to leak into this orchestration.
		unlocks = achievements.Evaluate(evt, sp.Outcome, currentState)

		// Update progress for all applicable definitions (even without tier-up).
		var updates []store.AchievementUpdate
		for _, def := range achievements.ForGame(evt.GameID) {
			cur := currentState[def.Key]
			newProgress, changed := achievements.ComputeNewProgress(def, cur, evt, sp.Outcome)
			if !changed {
				continue
			}
			newTier := cur.Tier
			for _, u := range unlocks {
				if u.Key == def.Key {
					newTier = u.NewTier
					break
				}
			}
			updates = append(updates, store.AchievementUpdate{Key: def.Key, Tier: newTier, Progress: newProgress})
		}
		return updates
	})
	if err != nil {
		return fmt.Errorf("apply session achievements: %w", err)
	}
	if !applied {
		c.log.InfoContext(ctx, "session already applied to achievements, skipping",
			"player_id", sp.PlayerID,
			"session_id", evt.SessionID,
		)
		return nil
	}

	// Publish only after the progress is committed, and only on the attempt
	// that committed it, so a redelivery cannot announce the same unlock twice.
	for _, u := range unlocks {
		c.pub.PublishAchievementUnlocked(ctx, sp.PlayerID, u.Key, u.NewTier, u.TierName)
		c.log.InfoContext(ctx, "achievement unlocked",
			"player_id", sp.PlayerID,
			"key", u.Key,
			"tier", u.NewTier,
			"tier_name", u.TierName,
		)
	}

	return nil
}
