package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ListIdleSoloSessions returns up to limit unfinished solo sessions whose
// last move is older than idleBefore, oldest first. Suspended ones are
// included: a solo session cannot be paused, and none may stay open forever.
func (s *PGStore) ListIdleSoloSessions(ctx context.Context, idleBefore time.Time, limit int) ([]GameSession, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, room_id, game_id, name, state, mode, move_count,
		        suspend_count, suspended_at, suspended_reason,
		        ready_players,
		        turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo
		 FROM game_sessions
		 WHERE solo
		   AND finished_at IS NULL
		   AND deleted_at IS NULL
		   AND last_move_at < $1
		 ORDER BY last_move_at
		 LIMIT $2`,
		idleBefore, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("ListIdleSoloSessions: %w", err)
	}
	defer rows.Close()

	var sessions []GameSession
	for rows.Next() {
		gs, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("ListIdleSoloSessions scan: %w", err)
		}
		sessions = append(sessions, gs)
	}
	return sessions, rows.Err()
}

// FinishIdleSoloSession finishes the solo session id if it is still
// unfinished and its last move is older than idleBefore. It is one
// compare-and-set, like FinishSession: a concurrent finisher or move holds
// the row lock, and once it commits the predicate is re-evaluated against
// the new row, so a run that got a move since it was listed, or that another
// replica already ended, is left alone. It returns false when nothing
// matched.
func (s *PGStore) FinishIdleSoloSession(ctx context.Context, id uuid.UUID, idleBefore time.Time) (bool, error) {
	tag, err := s.db().Exec(ctx,
		`UPDATE game_sessions SET finished_at = NOW()
		 WHERE id = $1 AND solo AND finished_at IS NULL AND deleted_at IS NULL
		   AND last_move_at < $2`,
		id, idleBefore,
	)
	if err != nil {
		return false, fmt.Errorf("FinishIdleSoloSession: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
