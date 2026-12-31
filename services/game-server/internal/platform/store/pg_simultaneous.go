package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// LockSessionTurn locks the session row with SELECT ... FOR UPDATE. Under
// READ COMMITTED a second locker waits for the first transaction to end and
// then reads the committed row, so it sees the move_count the first one
// left and fails with ErrStaleMoveCount when that transaction revealed the
// phase.
func (s *PGStore) LockSessionTurn(ctx context.Context, id uuid.UUID, expectedMoveCount int) error {
	var (
		moveCount int
		finished  bool
	)
	err := s.db().QueryRow(ctx,
		`SELECT move_count, finished_at IS NOT NULL
		 FROM game_sessions WHERE id = $1 AND deleted_at IS NULL
		 FOR UPDATE`,
		id,
	).Scan(&moveCount, &finished)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && finished) {
		return fmt.Errorf("LockSessionTurn: %w", ErrSessionFinished)
	}
	if err != nil {
		return fmt.Errorf("LockSessionTurn: %w", err)
	}
	if moveCount != expectedMoveCount {
		return fmt.Errorf("LockSessionTurn: %w", ErrStaleMoveCount)
	}
	return nil
}

func (s *PGStore) InsertSimultaneousCommit(ctx context.Context, c SimultaneousCommit) (bool, error) {
	// A commit carried over to a new phase keeps its time; a new one gets NOW().
	var committedAt *time.Time
	if !c.CommittedAt.IsZero() {
		committedAt = &c.CommittedAt
	}
	tag, err := s.db().Exec(ctx,
		`INSERT INTO simultaneous_commits (session_id, phase_id, player_id, payload, from_timer, committed_at)
		 VALUES ($1, $2, $3, $4, $5, COALESCE($6, NOW()))
		 ON CONFLICT (session_id, phase_id, player_id) DO NOTHING`,
		c.SessionID, c.PhaseID, c.PlayerID, c.Payload, c.FromTimer, committedAt,
	)
	if err != nil {
		return false, fmt.Errorf("InsertSimultaneousCommit: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *PGStore) ListSimultaneousCommits(ctx context.Context, sessionID uuid.UUID, phaseID int) ([]SimultaneousCommit, error) {
	rows, err := s.db().Query(ctx,
		`SELECT session_id, phase_id, player_id, payload, from_timer, committed_at
		 FROM simultaneous_commits
		 WHERE session_id = $1 AND phase_id = $2
		 ORDER BY committed_at, player_id`,
		sessionID, phaseID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListSimultaneousCommits: %w", err)
	}
	commits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SimultaneousCommit, error) {
		var c SimultaneousCommit
		err := row.Scan(&c.SessionID, &c.PhaseID, &c.PlayerID, &c.Payload, &c.FromTimer, &c.CommittedAt)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("ListSimultaneousCommits: %w", err)
	}
	return commits, nil
}

func (s *PGStore) DeleteSimultaneousCommits(ctx context.Context, sessionID uuid.UUID) error {
	if _, err := s.db().Exec(ctx,
		`DELETE FROM simultaneous_commits WHERE session_id = $1`, sessionID,
	); err != nil {
		return fmt.Errorf("DeleteSimultaneousCommits: %w", err)
	}
	return nil
}
