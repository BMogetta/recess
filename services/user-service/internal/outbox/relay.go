// Package outbox relays Asynq tasks recorded in users.task_outbox.
//
// A task row commits with the state change it announces. Right after commit
// the writer calls Relay for a fast path; Run retries whatever that missed
// (enqueue failure, crash between commit and enqueue). Each task is enqueued
// with its event_id as the Asynq task ID, so a task enqueued but not marked
// published (crash in between) is not enqueued twice while Asynq retains it.
package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/asynqx"
)

const (
	relayTimeout = 5 * time.Second
	batchSize    = 100
	maxRetry     = 5
	retention    = 24 * time.Hour
)

// Store is the outbox part of the user-service store.
type Store interface {
	RelayOutboxTasks(ctx context.Context, ids []uuid.UUID, limit int, enqueue func(store.OutboxTask) error) (int, error)
	PruneOutboxTasks(ctx context.Context, olderThan time.Duration) (int, error)
}

// Enqueuer is the part of *asynq.Client the relay uses.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// Relay moves committed outbox tasks to Asynq.
type Relay struct {
	store  Store
	client Enqueuer
	log    *slog.Logger
}

func NewRelay(st Store, client Enqueuer, log *slog.Logger) *Relay {
	return &Relay{store: st, client: client, log: log}
}

// Relay enqueues the given committed tasks right away. Errors are logged, not
// returned: the task is already durable and Run will retry it.
func (r *Relay) Relay(ctx context.Context, ids []uuid.UUID) {
	if r == nil || len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), relayTimeout)
	defer cancel()
	if _, err := r.store.RelayOutboxTasks(ctx, ids, len(ids), r.enqueuer(ctx)); err != nil {
		r.log.ErrorContext(ctx, "outbox: relay tasks", "error", err)
	}
}

// RelayPending enqueues one batch of pending tasks and returns how many were
// published.
func (r *Relay) RelayPending(ctx context.Context) (int, error) {
	return r.store.RelayOutboxTasks(ctx, nil, batchSize, r.enqueuer(ctx))
}

// Run relays pending tasks every interval and prunes published tasks older
// than keep once an hour, until ctx is cancelled.
func (r *Relay) Run(ctx context.Context, interval, keep time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastPrune := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		tickCtx, cancel := context.WithTimeout(ctx, relayTimeout)
		n, err := r.RelayPending(tickCtx)
		cancel()
		if err != nil {
			r.log.ErrorContext(tickCtx, "outbox: relay pending", "error", err)
		} else if n > 0 {
			r.log.WarnContext(tickCtx, "outbox: relayed tasks missed by the fast path", "count", n)
		}
		if time.Since(lastPrune) >= time.Hour {
			lastPrune = time.Now()
			if _, err := r.store.PruneOutboxTasks(ctx, keep); err != nil {
				r.log.ErrorContext(tickCtx, "outbox: prune", "error", err)
			}
		}
	}
}

func (r *Relay) enqueuer(ctx context.Context) func(store.OutboxTask) error {
	return func(t store.OutboxTask) error {
		// The fast path runs in the writer's context, so the task continues
		// its trace; the periodic relay has none and the consumer starts a
		// new one, like game-server's outbox.
		_, err := r.client.EnqueueContext(ctx, asynqx.NewTask(ctx, t.TaskType, t.Payload),
			asynq.Queue(t.Queue),
			asynq.TaskID(t.EventID.String()),
			asynq.MaxRetry(maxRetry),
			asynq.Retention(retention),
		)
		if errors.Is(err, asynq.ErrTaskIDConflict) {
			// Already enqueued by an earlier attempt whose mark did not commit.
			return nil
		}
		if err != nil {
			return fmt.Errorf("enqueue %s: %w", t.TaskType, err)
		}
		return nil
	}
}
