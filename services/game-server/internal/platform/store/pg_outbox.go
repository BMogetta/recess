package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/recess/shared/taskoutbox"
)

// TaskProducer is game-server's producer name in task_outbox and the service
// name its audit:record tasks carry.
const TaskProducer = "game-server"

// InsertOutboxTask records an Asynq task in task_outbox. Call it inside
// WithTx so the task commits with the change it describes.
func (s *PGStore) InsertOutboxTask(ctx context.Context, t taskoutbox.Task) error {
	return taskoutbox.Insert(ctx, s.db(), TaskProducer, t)
}

// TaskOutbox returns the relay store for game-server's task_outbox rows.
func (s *PGStore) TaskOutbox() *taskoutbox.PG {
	return taskoutbox.NewPG(s.pool, TaskProducer)
}

// InsertOutboxEvent records an event to relay. Call it inside WithTx so the
// event commits atomically with the state change it describes.
func (s *PGStore) InsertOutboxEvent(ctx context.Context, e OutboxEvent) error {
	_, err := s.db().Exec(ctx,
		`INSERT INTO event_outbox (event_id, stream, payload) VALUES ($1, $2, $3)`,
		e.EventID, e.Stream, e.Payload,
	)
	if err != nil {
		return fmt.Errorf("InsertOutboxEvent: %w", err)
	}
	return nil
}

// RelayOutbox claims pending events with FOR UPDATE SKIP LOCKED, so
// concurrent relays (other replicas, or the post-commit fast path) never
// pick the same row, and hands each to publish while the row lock is held.
// Successful events are marked published; failures bump attempts and stay
// pending; the batch stops at the first failure.
func (s *PGStore) RelayOutbox(ctx context.Context, f OutboxFilter, publish func(OutboxEvent) error) (int, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("RelayOutbox begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var rows pgx.Rows
	if f.EventID != nil {
		rows, err = tx.Query(ctx,
			`SELECT event_id, stream, payload FROM event_outbox
			 WHERE event_id = $1 AND published_at IS NULL
			 FOR UPDATE SKIP LOCKED`,
			*f.EventID,
		)
	} else {
		rows, err = tx.Query(ctx,
			`SELECT event_id, stream, payload FROM event_outbox
			 WHERE published_at IS NULL
			 ORDER BY created_at
			 LIMIT $1
			 FOR UPDATE SKIP LOCKED`,
			limit,
		)
	}
	if err != nil {
		return 0, fmt.Errorf("RelayOutbox select: %w", err)
	}
	var claimed []OutboxEvent
	for rows.Next() {
		var e OutboxEvent
		if err := rows.Scan(&e.EventID, &e.Stream, &e.Payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("RelayOutbox scan: %w", err)
		}
		claimed = append(claimed, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("RelayOutbox rows: %w", err)
	}

	published := 0
	for _, e := range claimed {
		if pubErr := publish(e); pubErr != nil {
			if _, err := tx.Exec(ctx,
				`UPDATE event_outbox SET attempts = attempts + 1, last_error = $2 WHERE event_id = $1`,
				e.EventID, pubErr.Error(),
			); err != nil {
				return published, fmt.Errorf("RelayOutbox record failure: %w", err)
			}
			// The broker is likely down; leave the rest for the next run
			// instead of holding row locks through more timeouts.
			break
		}
		if _, err := tx.Exec(ctx,
			`UPDATE event_outbox SET published_at = NOW(), attempts = attempts + 1, last_error = NULL
			 WHERE event_id = $1`,
			e.EventID,
		); err != nil {
			return published, fmt.Errorf("RelayOutbox mark published: %w", err)
		}
		published++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("RelayOutbox commit: %w", err)
	}
	return published, nil
}

// PruneOutbox deletes events published before now minus olderThan.
func (s *PGStore) PruneOutbox(ctx context.Context, olderThan time.Duration) (int, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM event_outbox WHERE published_at < NOW() - make_interval(secs => $1)`,
		olderThan.Seconds(),
	)
	if err != nil {
		return 0, fmt.Errorf("PruneOutbox: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
