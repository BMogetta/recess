package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RelayOutboxTasks claims pending tasks with FOR UPDATE SKIP LOCKED, so
// concurrent relays (other replicas, or the post-commit fast path) never pick
// the same row, and hands each to enqueue while the row lock is held. With
// ids set only those tasks are claimed; otherwise up to limit, fewest attempts
// first so one task that keeps failing cannot hold back the rest.
// Enqueued tasks are marked published; a failure bumps attempts, stays
// pending, and stops the batch.
func (s *pgStore) RelayOutboxTasks(ctx context.Context, ids []uuid.UUID, limit int, enqueue func(OutboxTask) error) (int, error) {
	if limit <= 0 {
		limit = 100
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("RelayOutboxTasks begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rows pgx.Rows
	if len(ids) > 0 {
		rows, err = tx.Query(ctx, `
			SELECT event_id, task_type, queue, payload FROM users.task_outbox
			WHERE event_id = ANY($1) AND published_at IS NULL
			ORDER BY created_at
			FOR UPDATE SKIP LOCKED
		`, ids)
	} else {
		rows, err = tx.Query(ctx, `
			SELECT event_id, task_type, queue, payload FROM users.task_outbox
			WHERE published_at IS NULL
			ORDER BY attempts, created_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		`, limit)
	}
	if err != nil {
		return 0, fmt.Errorf("RelayOutboxTasks select: %w", err)
	}
	claimed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OutboxTask, error) {
		var t OutboxTask
		err := row.Scan(&t.EventID, &t.TaskType, &t.Queue, &t.Payload)
		return t, err
	})
	if err != nil {
		return 0, fmt.Errorf("RelayOutboxTasks scan: %w", err)
	}

	published := 0
	for _, t := range claimed {
		if enqErr := enqueue(t); enqErr != nil {
			if _, err := tx.Exec(ctx,
				`UPDATE users.task_outbox SET attempts = attempts + 1, last_error = $2 WHERE event_id = $1`,
				t.EventID, enqErr.Error(),
			); err != nil {
				return published, fmt.Errorf("RelayOutboxTasks record failure: %w", err)
			}
			// The broker is likely down; leave the rest for the next run
			// instead of holding row locks through more timeouts.
			break
		}
		if _, err := tx.Exec(ctx,
			`UPDATE users.task_outbox SET published_at = NOW(), attempts = attempts + 1, last_error = NULL
			 WHERE event_id = $1`,
			t.EventID,
		); err != nil {
			return published, fmt.Errorf("RelayOutboxTasks mark published: %w", err)
		}
		published++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("RelayOutboxTasks commit: %w", err)
	}
	return published, nil
}

// PruneOutboxTasks deletes tasks published before now minus olderThan.
func (s *pgStore) PruneOutboxTasks(ctx context.Context, olderThan time.Duration) (int, error) {
	tag, err := s.db.Exec(ctx,
		`DELETE FROM users.task_outbox WHERE published_at < NOW() - make_interval(secs => $1)`,
		olderThan.Seconds(),
	)
	if err != nil {
		return 0, fmt.Errorf("PruneOutboxTasks: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
