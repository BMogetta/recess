package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// VoteReady appends playerID to the ready_players array for the session.
// Returns allVoted=true only for the vote that completes the set; a repeated
// vote changes nothing and returns false, so a late or duplicate vote cannot
// start the game a second time. ready_players is kept after the game starts:
// the ready timeout reads it under the session row lock to tell a started
// game from a no-show.
func (s *PGStore) VoteReady(ctx context.Context, sessionID uuid.UUID, playerID uuid.UUID) (bool, error) {
	playerStr := playerID.String()

	// finished_at IS NULL: a vote racing the ready timeout blocks on the row
	// lock the timeout's finish holds, then matches nothing once it commits.
	tag, err := s.pool.Exec(ctx,
		`UPDATE game_sessions
		 SET ready_players = array_append(ready_players, $1::TEXT)
		 WHERE id = $2
		   AND finished_at IS NULL
		   AND NOT ($1::TEXT = ANY(ready_players))`,
		playerStr, sessionID,
	)
	if err != nil {
		return false, fmt.Errorf("VoteReady: %w", err)
	}

	// Every human seat must have voted. Bot votes (auto-confirmed) do not
	// count toward it, so they cannot stand in for a human who has not.
	var allReady, finished bool
	err = s.pool.QueryRow(ctx,
		`SELECT
		     NOT EXISTS (
		         SELECT 1
		         FROM room_players rp
		         JOIN players p ON p.id = rp.player_id
		         WHERE rp.room_id = gs.room_id
		           AND p.is_bot = FALSE
		           AND NOT (rp.player_id::TEXT = ANY(gs.ready_players))),
		     gs.finished_at IS NOT NULL
		 FROM game_sessions gs
		 WHERE gs.id = $1`,
		sessionID,
	).Scan(&allReady, &finished)
	if err != nil {
		return false, fmt.Errorf("VoteReady: check all ready: %w", err)
	}
	if finished {
		return false, fmt.Errorf("VoteReady: %w", ErrSessionFinished)
	}
	return allReady && tag.RowsAffected() > 0, nil
}

// ClearReadyVotes resets the ready_players array to empty for the session.
func (s *PGStore) ClearReadyVotes(ctx context.Context, sessionID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE game_sessions SET ready_players = '{}' WHERE id = $1`,
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("ClearReadyVotes: %w", err)
	}
	return nil
}
