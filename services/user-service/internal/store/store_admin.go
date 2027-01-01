package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/recess/shared/avatar"
)

// Player is a minimal player record for admin listing purposes.
type Player struct {
	ID         uuid.UUID  `json:"id"`
	Username   string     `json:"username"`
	Role       PlayerRole `json:"role"`
	AvatarURL  *string    `json:"avatar_url,omitempty"`
	IsBot      bool       `json:"is_bot"`
	BotProfile *string    `json:"bot_profile,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
	// Avatar is filled by ListPlayers (the stored spec or the default);
	// other reads leave it nil.
	Avatar *avatar.Spec `json:"avatar,omitempty"`
}

// PlayerRole identifies the access level of a player.
type PlayerRole string

const (
	RolePlayer  PlayerRole = "player"
	RoleManager PlayerRole = "manager"
	RoleOwner   PlayerRole = "owner"
)

// AllowedEmail is a whitelisted email entry for sign-up.
type AllowedEmail struct {
	Email     string     `json:"email"`
	Role      PlayerRole `json:"role"`
	Note      *string    `json:"note,omitempty"`
	InvitedBy *uuid.UUID `json:"invited_by,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// AddAllowedEmailParams holds the fields for adding an allowed email.
// MaxRole is the highest role the caller may manage: an existing entry above
// it is left alone (ErrForbidden), so a manager cannot rewrite the invite of
// a manager or owner.
type AddAllowedEmailParams struct {
	Email     string
	Role      PlayerRole
	InvitedBy *uuid.UUID
	MaxRole   PlayerRole
}

func (s *pgStore) ListPlayers(ctx context.Context, limit, offset int) ([]Player, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(ctx,
		`SELECT p.id, p.username, p.avatar_url, p.role, p.is_bot, p.bot_profile, p.created_at, p.deleted_at, pp.avatar
		 FROM players p
		 LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
		 WHERE p.deleted_at IS NULL
		 ORDER BY p.created_at DESC
		 LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("ListPlayers: %w", err)
	}
	defer rows.Close()

	players := []Player{}
	for rows.Next() {
		var p Player
		var spec []byte
		if err := rows.Scan(&p.ID, &p.Username, &p.AvatarURL, &p.Role, &p.IsBot, &p.BotProfile, &p.CreatedAt, &p.DeletedAt, &spec); err != nil {
			return nil, fmt.Errorf("ListPlayers scan: %w", err)
		}
		a := storedOrDefaultAvatar(ctx, p.ID, spec)
		p.Avatar = &a
		players = append(players, p)
	}
	return players, rows.Err()
}

// SetPlayerRole updates the role of a player. It returns ErrNotFound for a
// missing or deleted player and ErrForbidden when the change is not allowed:
// demoting an owner (owners can only be changed directly in the DB) or
// raising a bot above player (bot-runner would get an elevated token).
//
// When the role actually changes, every refresh token family of the player
// is revoked in the same transaction and their IDs are returned, so the
// caller can denylist the access tokens that still carry the old role.
// player_sessions belongs to auth-service; this is the one write user-service
// makes to it, kept in the role change's transaction so neither can happen
// without the other.
//
// audit commits in the same transaction.
func (s *pgStore) SetPlayerRole(ctx context.Context, playerID uuid.UUID, role PlayerRole, audit AuditEntry) ([]uuid.UUID, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("SetPlayerRole: begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var oldRole PlayerRole
	err = tx.QueryRow(ctx,
		`SELECT role FROM players WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, playerID,
	).Scan(&oldRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("SetPlayerRole: %w", err)
	}

	tag, err := tx.Exec(ctx,
		`UPDATE players SET role = $1::player_role
		 WHERE id = $2 AND deleted_at IS NULL
		   AND (role <> 'owner' OR $1::player_role = 'owner')
		   AND (NOT is_bot OR $1::player_role = 'player')`,
		role, playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("SetPlayerRole: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrForbidden
	}

	var revoked []uuid.UUID
	if oldRole != role {
		rows, err := tx.Query(ctx,
			`UPDATE player_sessions SET revoked_at = NOW(), revoked_reason = 'role_changed'
			 WHERE player_id = $1 AND revoked_at IS NULL
			 RETURNING id`,
			playerID,
		)
		if err != nil {
			return nil, fmt.Errorf("SetPlayerRole: revoke sessions: %w", err)
		}
		revoked, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return nil, fmt.Errorf("SetPlayerRole: revoke sessions: %w", err)
		}
	}
	audit.Details = withDetail(audit.Details, "old_role", string(oldRole))
	if err := insertAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("SetPlayerRole: commit: %w", err)
	}
	return revoked, nil
}

// GetPlayerRole returns the current role of a player, or ErrNotFound for a
// missing or soft-deleted player: a deleted manager must not keep admin
// access through requireRole.
func (s *pgStore) GetPlayerRole(ctx context.Context, playerID uuid.UUID) (PlayerRole, error) {
	var role PlayerRole
	err := s.db.QueryRow(ctx, `SELECT role FROM players WHERE id = $1 AND deleted_at IS NULL`, playerID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("GetPlayerRole: %w", err)
	}
	return role, nil
}

func (s *pgStore) ListAllowedEmails(ctx context.Context) ([]AllowedEmail, error) {
	rows, err := s.db.Query(ctx,
		`SELECT email, role, note, invited_by, expires_at, created_at
		 FROM allowed_emails
		 ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("ListAllowedEmails: %w", err)
	}
	defer rows.Close()

	entries := []AllowedEmail{}
	for rows.Next() {
		var e AllowedEmail
		if err := rows.Scan(&e.Email, &e.Role, &e.Note, &e.InvitedBy, &e.ExpiresAt, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("ListAllowedEmails scan: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// AddAllowedEmail inserts or rewrites an entry and records audit in the same
// transaction. The email is stored trimmed and lowercased, the form
// auth-service looks up, so invites match regardless of case.
func (s *pgStore) AddAllowedEmail(ctx context.Context, params AddAllowedEmailParams, audit AuditEntry) (AllowedEmail, error) {
	if params.MaxRole == "" {
		params.MaxRole = RolePlayer
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return AllowedEmail{}, fmt.Errorf("AddAllowedEmail: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx,
		`INSERT INTO allowed_emails (email, role, invited_by)
		 VALUES (lower(btrim($1)), $2, $3)
		 ON CONFLICT (email) DO UPDATE
		   SET role       = EXCLUDED.role,
		       invited_by = EXCLUDED.invited_by
		   WHERE allowed_emails.role <= $4::player_role
		 RETURNING email, role, note, invited_by, expires_at, created_at`,
		params.Email, params.Role, params.InvitedBy, params.MaxRole,
	)
	var e AllowedEmail
	err = row.Scan(&e.Email, &e.Role, &e.Note, &e.InvitedBy, &e.ExpiresAt, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// The conflicting entry outranks the caller.
		return AllowedEmail{}, ErrForbidden
	}
	if err != nil {
		return AllowedEmail{}, fmt.Errorf("AddAllowedEmail: %w", err)
	}
	if err := insertAudit(ctx, tx, audit); err != nil {
		return AllowedEmail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AllowedEmail{}, fmt.Errorf("AddAllowedEmail: commit: %w", err)
	}
	return e, nil
}

// RevokedSessions lists the refresh token families revoked for one player.
type RevokedSessions struct {
	PlayerID   uuid.UUID
	SessionIDs []uuid.UUID
}

// RemoveAllowedEmail deletes an entry whose role is at most maxRole, matching
// the email trimmed and lowercased like AddAllowedEmail stores it. It
// returns ErrNotFound when there is no such email and ErrForbidden when the
// entry outranks maxRole: removing an owner's entry would lock them out of
// GitHub login. audit commits with the removal.
//
// Removing the invite is meant to lock its holder out, not only to refuse
// the next sign-in: every active refresh token family of the players whose
// GitHub identity has that email is revoked in the same transaction
// (reason invite_removed) and returned, so the caller can denylist their
// access tokens and close their sockets, as a role change does.
func (s *pgStore) RemoveAllowedEmail(ctx context.Context, email string, maxRole PlayerRole, audit AuditEntry) ([]RevokedSessions, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("RemoveAllowedEmail: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx,
		`DELETE FROM allowed_emails WHERE email = lower(btrim($1)) AND role <= $2::player_role`,
		email, maxRole,
	)
	if err != nil {
		return nil, fmt.Errorf("RemoveAllowedEmail: %w", err)
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM allowed_emails WHERE email = lower(btrim($1)))`, email,
		).Scan(&exists); err != nil {
			return nil, fmt.Errorf("RemoveAllowedEmail: %w", err)
		}
		if exists {
			return nil, ErrForbidden
		}
		return nil, ErrNotFound
	}
	revoked, err := revokeSessionsByEmail(ctx, tx, email)
	if err != nil {
		return nil, err
	}
	if err := insertAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("RemoveAllowedEmail: commit: %w", err)
	}
	return revoked, nil
}

// revokeSessionsByEmail revokes the active families of every player whose
// OAuth identity has email (compared trimmed and lowercased; identities keep
// the address as GitHub reported it). The player rows are locked first, in
// id order, like SetPlayerRole and auth-service's ban revocation do, so
// concurrent mass revocations of one player queue instead of deadlocking
// on player_sessions rows.
func revokeSessionsByEmail(ctx context.Context, tx pgx.Tx, email string) ([]RevokedSessions, error) {
	players, err := queryRows(ctx, tx, pgx.RowTo[uuid.UUID],
		`SELECT p.id FROM players p
		 WHERE p.id IN (
		     SELECT player_id FROM oauth_identities
		     WHERE lower(btrim(email)) = lower(btrim($1))
		 )
		 ORDER BY p.id
		 FOR UPDATE OF p`,
		email,
	)
	if err != nil {
		return nil, fmt.Errorf("RemoveAllowedEmail: lock players: %w", err)
	}
	type family struct {
		PlayerID  uuid.UUID
		SessionID uuid.UUID
	}
	families, err := queryRows(ctx, tx, pgx.RowToStructByPos[family],
		`UPDATE player_sessions SET revoked_at = NOW(), revoked_reason = 'invite_removed'
		 WHERE player_id = ANY($1) AND revoked_at IS NULL
		 RETURNING player_id, id`,
		players,
	)
	if err != nil {
		return nil, fmt.Errorf("RemoveAllowedEmail: revoke sessions: %w", err)
	}
	var revoked []RevokedSessions
	for _, playerID := range players {
		rs := RevokedSessions{PlayerID: playerID}
		for _, f := range families {
			if f.PlayerID == playerID {
				rs.SessionIDs = append(rs.SessionIDs, f.SessionID)
			}
		}
		if len(rs.SessionIDs) > 0 {
			revoked = append(revoked, rs)
		}
	}
	return revoked, nil
}

// queryRows runs a query and collects every row. pgx returns usable Rows
// even when Query fails, carrying the error, so CollectRows reports a query
// error and a row error alike.
func queryRows[T any](ctx context.Context, tx pgx.Tx, fn pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, _ := tx.Query(ctx, sql, args...)
	return pgx.CollectRows(rows, fn)
}
