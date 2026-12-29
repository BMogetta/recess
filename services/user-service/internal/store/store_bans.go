package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// banHierarchySQL restricts a ban mutation to a target (t) whose role is
// strictly below the actor's (a). player_role is an ordered enum
// (player < manager < owner), so this also rules out banning an owner.
const banHierarchySQL = `t.id <> a.id AND t.role <> 'owner' AND t.role < a.role`

func (s *pgStore) IssueBan(ctx context.Context, params IssueBanParams) (Ban, error) {
	row := s.db.QueryRow(ctx, `
		INSERT INTO users.bans (player_id, banned_by, reason, expires_at)
		SELECT t.id, a.id, $3, $4
		FROM players t, players a
		WHERE t.id = $1 AND a.id = $2 AND `+banHierarchySQL+`
		RETURNING id, player_id, banned_by, reason, expires_at, lifted_at, lifted_by, created_at
	`, params.PlayerID, params.BannedBy, params.Reason, params.ExpiresAt)

	ban, err := scanBan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ban{}, ErrForbidden
	}
	return ban, err
}

func (s *pgStore) GetBan(ctx context.Context, banID uuid.UUID) (Ban, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, player_id, banned_by, reason, expires_at, lifted_at, lifted_by, created_at
		FROM users.bans WHERE id = $1
	`, banID)
	return scanBan(row)
}

func (s *pgStore) LiftBan(ctx context.Context, banID, liftedBy uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE users.bans b
		SET lifted_at = NOW(), lifted_by = a.id
		FROM players t, players a
		WHERE b.id = $1 AND b.lifted_at IS NULL
		  AND t.id = b.player_id AND a.id = $2 AND `+banHierarchySQL+`
	`, banID, liftedBy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	// Tell "no such active ban" apart from "not allowed".
	var active bool
	err = s.db.QueryRow(ctx, `SELECT lifted_at IS NULL FROM users.bans WHERE id = $1`, banID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return ErrForbidden
}

// CheckActiveBan returns the active ban for a player, or nil if not banned.
// A ban is active when lifted_at IS NULL AND (expires_at IS NULL OR expires_at > NOW()).
func (s *pgStore) CheckActiveBan(ctx context.Context, playerID uuid.UUID) (*Ban, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, player_id, banned_by, reason, expires_at, lifted_at, lifted_by, created_at
		FROM users.bans
		WHERE player_id = $1
		  AND lifted_at IS NULL
		  AND (expires_at IS NULL OR expires_at > NOW())
		ORDER BY created_at DESC
		LIMIT 1
	`, playerID)

	ban, err := scanBan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ban, nil
}

func (s *pgStore) ListBans(ctx context.Context, playerID uuid.UUID) ([]Ban, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, player_id, banned_by, reason, expires_at, lifted_at, lifted_by, created_at
		FROM users.bans
		WHERE player_id = $1
		ORDER BY created_at DESC
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Ban
	for rows.Next() {
		var b Ban
		if err := rows.Scan(&b.ID, &b.PlayerID, &b.BannedBy, &b.Reason,
			&b.ExpiresAt, &b.LiftedAt, &b.LiftedBy, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// --- helpers -----------------------------------------------------------------

func scanBan(row pgx.Row) (Ban, error) {
	var b Ban
	err := row.Scan(&b.ID, &b.PlayerID, &b.BannedBy, &b.Reason,
		&b.ExpiresAt, &b.LiftedAt, &b.LiftedBy, &b.CreatedAt)
	return b, err
}
