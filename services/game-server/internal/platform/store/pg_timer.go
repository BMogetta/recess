package store

import (
	"context"
	"fmt"
)

// ListSessionsNeedingTimer returns all active sessions that have a turn timeout
// configured, plus solo sessions (no turn timeout, but a ready timer until
// they start). Used by TurnTimer.ReschedulePending on server startup to re-arm
// timers for sessions that were active when the server last shut down.
func (s *PGStore) ListSessionsNeedingTimer(ctx context.Context) ([]GameSession, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, room_id, game_id, name, state, mode, move_count,
		        suspend_count, suspended_at, suspended_reason,
		        ready_players,
		        turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo
		 FROM game_sessions
		 WHERE finished_at IS NULL
		   AND deleted_at IS NULL
		   AND suspended_at IS NULL
		   AND (solo OR (turn_timeout_secs IS NOT NULL AND turn_timeout_secs > 0))`,
	)
	if err != nil {
		return nil, fmt.Errorf("ListSessionsNeedingTimer: %w", err)
	}
	defer rows.Close()

	var sessions []GameSession
	for rows.Next() {
		gs, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("ListSessionsNeedingTimer scan: %w", err)
		}
		sessions = append(sessions, gs)
	}
	return sessions, rows.Err()
}

// ListSessionsWithBots returns active, non-suspended casual sessions whose
// current player (state.current_player_id) is a bot, or that seat a bot. A
// seated bot may owe a move in a simultaneous phase, which has no current
// player; only the game can tell, so the caller checks the state. Ranked bots
// are played by bot-runner, which wakes them itself.
func (s *PGStore) ListSessionsWithBots(ctx context.Context) ([]GameSession, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT gs.id, gs.room_id, gs.game_id, gs.name, gs.state, gs.mode, gs.move_count,
		        gs.suspend_count, gs.suspended_at, gs.suspended_reason,
		        gs.ready_players,
		        gs.turn_timeout_secs, gs.last_move_at, gs.started_at, gs.finished_at, gs.deleted_at, gs.solo
		 FROM game_sessions gs
		 LEFT JOIN players p ON p.id = CASE
		     WHEN gs.state->>'current_player_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
		     THEN (gs.state->>'current_player_id')::UUID END
		 WHERE gs.finished_at IS NULL
		   AND gs.deleted_at IS NULL
		   AND gs.suspended_at IS NULL
		   AND gs.mode = $1
		   AND (p.is_bot OR EXISTS (
		       SELECT 1 FROM room_players rp
		       JOIN players b ON b.id = rp.player_id
		       WHERE rp.room_id = gs.room_id AND b.is_bot))`,
		string(SessionModeCasual),
	)
	if err != nil {
		return nil, fmt.Errorf("ListSessionsWithBots: %w", err)
	}
	defer rows.Close()

	var sessions []GameSession
	for rows.Next() {
		gs, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("ListSessionsWithBots scan: %w", err)
		}
		sessions = append(sessions, gs)
	}
	return sessions, rows.Err()
}
