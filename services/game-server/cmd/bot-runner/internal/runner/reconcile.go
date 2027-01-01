package runner

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

const (
	// reconcileInterval is how often an idle bot checks it is still
	// advertised in bot:available.
	reconcileInterval = 30 * time.Second

	// reconcileGrace is how long an idle bot with no queued activation must
	// be missing from bot:available before it re-adds itself. The detector
	// removes a bot (its claim) a moment before enqueueing the activation;
	// the grace keeps the reconciler from undoing a claim in that window.
	reconcileGrace = time.Minute
)

// availabilityReconciler returns a stranded bot to bot:available. A bot can
// end up idle but missing from the set when its activation task is lost
// (archived after a crash, dropped by Asynq) or when the re-add after a game
// fails; nothing else would ever put it back.
type availabilityReconciler struct {
	rdb    *redis.Client
	botID  string
	busy   func() bool                            // true while playing an activation
	queued func(ctx context.Context) (int, error) // activations waiting for this bot
	log    *slog.Logger

	absentSince time.Time
}

// check runs one reconciliation pass and reports whether the bot was re-added.
func (a *availabilityReconciler) check(ctx context.Context, now time.Time) bool {
	if a.busy() {
		a.absentSince = time.Time{}
		return false
	}
	n, err := a.queued(ctx)
	if err != nil {
		a.log.WarnContext(ctx, "reconcile: activation queue lookup failed", "error", err)
		return false
	}
	if n > 0 {
		a.absentSince = time.Time{}
		return false
	}
	member, err := a.rdb.SIsMember(ctx, keyBotAvailable, a.botID).Result()
	if err != nil {
		a.log.WarnContext(ctx, "reconcile: bot:available lookup failed", "error", err)
		return false
	}
	if member {
		a.absentSince = time.Time{}
		return false
	}
	if a.absentSince.IsZero() {
		a.absentSince = now
		return false
	}
	if now.Sub(a.absentSince) < reconcileGrace {
		return false
	}
	if err := a.rdb.SAdd(ctx, keyBotAvailable, a.botID).Err(); err != nil {
		a.log.WarnContext(ctx, "reconcile: re-add bot:available failed", "error", err)
		return false
	}
	a.absentSince = time.Time{}
	a.log.WarnContext(ctx, "reconcile: idle bot was missing from bot:available, re-added")
	return true
}

// run checks every interval until ctx is cancelled.
func (a *availabilityReconciler) run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			a.check(ctx, now)
		}
	}
}

// pendingActivations counts tasks waiting or running in a bot's activation
// queue. A queue that does not exist yet has none. GetQueueInfo reports a
// missing queue with an internal error type, so check the queue list first.
func pendingActivations(insp *asynq.Inspector, queue string) (int, error) {
	queues, err := insp.Queues()
	if err != nil {
		return 0, err
	}
	if !slices.Contains(queues, queue) {
		return 0, nil
	}
	info, err := insp.GetQueueInfo(queue)
	if err != nil {
		return 0, err
	}
	return info.Pending + info.Active + info.Scheduled + info.Retry, nil
}
