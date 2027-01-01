// Package taskoutbox is a transactional outbox for Asynq tasks, shared by the
// services that write to the public task_outbox table (game-server,
// chat-service). Each row names its producer and a relay only claims its own
// producer's rows, so every service keeps relaying what it wrote.
//
// A task row commits with the state change it announces (Insert inside the
// writer's transaction). Right after commit the writer calls Relay.Relay for
// a fast path; Relay.Run retries whatever that missed (enqueue failure,
// crash between commit and enqueue). Each task is enqueued with its event_id
// as the Asynq task ID, so a task enqueued but not marked published is not
// enqueued twice while Asynq retains it, and consumers dedupe on event_id.
// The outbox event_id is per task; a payload may carry a different, shared
// idempotency key (audit:record for dm_read, see shared/audit).
//
// user-service keeps its own users.task_outbox with the same semantics.
package taskoutbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/asynqx"
)

const (
	relayTimeout = 5 * time.Second
	batchSize    = 100
	maxRetry     = 5
	retention    = 24 * time.Hour
)

// Task is one pending Asynq task.
type Task struct {
	EventID  uuid.UUID
	TaskType string
	Queue    string
	Payload  []byte
}

// Execer is the part of pgx.Tx (or a pool) Insert needs.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Insert records t for producer. Call it with the writer's transaction so the
// task commits atomically with the change it describes.
func Insert(ctx context.Context, db Execer, producer string, t Task) error {
	_, err := db.Exec(ctx,
		`INSERT INTO task_outbox (event_id, producer, task_type, queue, payload) VALUES ($1, $2, $3, $4, $5)`,
		t.EventID, producer, t.TaskType, t.Queue, t.Payload,
	)
	if err != nil {
		return fmt.Errorf("taskoutbox insert: %w", err)
	}
	return nil
}

// Store claims and prunes one producer's rows.
type Store interface {
	RelayTasks(ctx context.Context, ids []uuid.UUID, limit int, enqueue func(Task) error) (int, error)
	PruneTasks(ctx context.Context, olderThan time.Duration) (int, error)
}

// PG is the Postgres Store for one producer.
type PG struct {
	pool     *pgxpool.Pool
	producer string
}

// NewPG returns the Store for producer's rows.
func NewPG(pool *pgxpool.Pool, producer string) *PG {
	return &PG{pool: pool, producer: producer}
}

// RelayTasks claims pending tasks with FOR UPDATE SKIP LOCKED, so concurrent
// relays (other replicas, or the post-commit fast path) never pick the same
// row, and hands each to enqueue while the row lock is held. With ids set
// only those tasks are claimed; otherwise up to limit, fewest attempts first
// so one task that keeps failing cannot hold back the rest. Enqueued tasks
// are marked published; a failure bumps attempts, stays pending, and stops
// the batch.
func (p *PG) RelayTasks(ctx context.Context, ids []uuid.UUID, limit int, enqueue func(Task) error) (int, error) {
	if limit <= 0 {
		limit = batchSize
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("taskoutbox relay begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rows pgx.Rows
	if len(ids) > 0 {
		rows, err = tx.Query(ctx, `
			SELECT event_id, task_type, queue, payload FROM task_outbox
			WHERE producer = $1 AND event_id = ANY($2) AND published_at IS NULL
			ORDER BY created_at
			FOR UPDATE SKIP LOCKED
		`, p.producer, ids)
	} else {
		rows, err = tx.Query(ctx, `
			SELECT event_id, task_type, queue, payload FROM task_outbox
			WHERE producer = $1 AND published_at IS NULL
			ORDER BY attempts, created_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		`, p.producer, limit)
	}
	if err != nil {
		return 0, fmt.Errorf("taskoutbox relay select: %w", err)
	}
	claimed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Task, error) {
		var t Task
		err := row.Scan(&t.EventID, &t.TaskType, &t.Queue, &t.Payload)
		return t, err
	})
	if err != nil {
		return 0, fmt.Errorf("taskoutbox relay scan: %w", err)
	}

	published := 0
	for _, t := range claimed {
		if enqErr := enqueue(t); enqErr != nil {
			if _, err := tx.Exec(ctx,
				`UPDATE task_outbox SET attempts = attempts + 1, last_error = $2 WHERE event_id = $1`,
				t.EventID, enqErr.Error(),
			); err != nil {
				return published, fmt.Errorf("taskoutbox relay record failure: %w", err)
			}
			// The broker is likely down; leave the rest for the next run
			// instead of holding row locks through more timeouts.
			break
		}
		if _, err := tx.Exec(ctx,
			`UPDATE task_outbox SET published_at = NOW(), attempts = attempts + 1, last_error = NULL WHERE event_id = $1`,
			t.EventID,
		); err != nil {
			return published, fmt.Errorf("taskoutbox relay mark published: %w", err)
		}
		published++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("taskoutbox relay commit: %w", err)
	}
	return published, nil
}

// PruneTasks deletes this producer's tasks published before now minus
// olderThan.
func (p *PG) PruneTasks(ctx context.Context, olderThan time.Duration) (int, error) {
	tag, err := p.pool.Exec(ctx,
		`DELETE FROM task_outbox WHERE producer = $1 AND published_at < NOW() - make_interval(secs => $2)`,
		p.producer, olderThan.Seconds(),
	)
	if err != nil {
		return 0, fmt.Errorf("taskoutbox prune: %w", err)
	}
	return int(tag.RowsAffected()), nil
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

// NewRelay returns a relay for st's tasks.
func NewRelay(st Store, client Enqueuer, log *slog.Logger) *Relay {
	return &Relay{store: st, client: client, log: log}
}

// Relay enqueues the given committed tasks right away. Errors are logged, not
// returned: the task is already durable and Run will retry it. A nil Relay
// does nothing, so callers without a broker (tests) can skip it.
func (r *Relay) Relay(ctx context.Context, ids ...uuid.UUID) {
	if r == nil || len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), relayTimeout)
	defer cancel()
	if _, err := r.store.RelayTasks(ctx, ids, len(ids), r.enqueuer(ctx)); err != nil {
		r.log.ErrorContext(ctx, "taskoutbox: relay tasks", "error", err)
	}
}

// RelayPending enqueues one batch of pending tasks and returns how many were
// published.
func (r *Relay) RelayPending(ctx context.Context) (int, error) {
	return r.store.RelayTasks(ctx, nil, batchSize, r.enqueuer(ctx))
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
			r.log.ErrorContext(tickCtx, "taskoutbox: relay pending", "error", err)
		} else if n > 0 {
			r.log.WarnContext(tickCtx, "taskoutbox: relayed tasks missed by the fast path", "count", n)
		}
		if time.Since(lastPrune) >= time.Hour {
			lastPrune = time.Now()
			if _, err := r.store.PruneTasks(ctx, keep); err != nil {
				r.log.ErrorContext(tickCtx, "taskoutbox: prune", "error", err)
			}
		}
	}
}

func (r *Relay) enqueuer(ctx context.Context) func(Task) error {
	return func(t Task) error {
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
