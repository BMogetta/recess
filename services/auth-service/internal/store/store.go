package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/auth-service/internal/handler"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/pgpool"
)

// Store implements handler.Store using pgx.
// Only accesses: players, oauth_identities, allowed_emails.
type Store struct {
	pool *pgxpool.Pool
}

// New connects to Postgres and returns a Store; opts tune the pool
// (pgpool.WithDSNFile).
func New(ctx context.Context, connStr string, opts ...pgpool.Option) (*Store, error) {
	pool, err := pgpool.New(ctx, connStr, opts...)
	if err != nil {
		return nil, fmt.Errorf("pgpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close releases the connection pool.
func (s *Store) Close() {
	s.pool.Close()
}

// Ping checks that the database answers, for the readiness probe.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// IsEmailAllowed checks whether the given email is in the allowed_emails
// table. Entries are stored trimmed and lowercased (user-service and
// migration 036), so the lookup normalizes the same way.
func (s *Store) IsEmailAllowed(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM allowed_emails
			WHERE email = lower(btrim($1))
			AND (expires_at IS NULL OR expires_at > NOW())
		)`, email,
	).Scan(&exists)
	return exists, err
}

// UpsertOAuthIdentity creates or updates an OAuth identity and its linked player.
// On first login: creates the player, then the identity.
// On subsequent logins: updates avatar_url if changed.
func (s *Store) UpsertOAuthIdentity(ctx context.Context, params handler.UpsertOAuthParams) (handler.OAuthIdentity, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return handler.OAuthIdentity{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	// Try to find existing identity.
	var playerID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT player_id FROM oauth_identities
		 WHERE provider = $1 AND provider_id = $2`,
		params.Provider, params.ProviderID,
	).Scan(&playerID)

	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return handler.OAuthIdentity{}, fmt.Errorf("find identity: %w", err)
		}
		// First login — create player then identity.
		var initialRole string
		err = tx.QueryRow(ctx,
			`SELECT role FROM allowed_emails WHERE email = lower(btrim($1))`,
			params.Email,
		).Scan(&initialRole)
		if err != nil {
			return handler.OAuthIdentity{}, fmt.Errorf("get initial role: %w", err)
		}

		playerID, err = insertNewPlayer(ctx, tx, params.Username, initialRole, params.AvatarURL)
		if err != nil {
			return handler.OAuthIdentity{}, err
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO oauth_identities (player_id, provider, provider_id, email, avatar_url)
			 VALUES ($1, $2, $3, $4, $5)`,
			playerID, params.Provider, params.ProviderID, params.Email, params.AvatarURL,
		)
		if err != nil {
			return handler.OAuthIdentity{}, fmt.Errorf("insert identity: %w", err)
		}
	} else {
		// Existing identity — update avatar if changed.
		_, err = tx.Exec(ctx,
			`UPDATE oauth_identities SET avatar_url = $1
			 WHERE provider = $2 AND provider_id = $3`,
			params.AvatarURL, params.Provider, params.ProviderID,
		)
		if err != nil {
			return handler.OAuthIdentity{}, fmt.Errorf("update identity: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return handler.OAuthIdentity{}, fmt.Errorf("commit: %w", err)
	}

	return handler.OAuthIdentity{PlayerID: playerID}, nil
}

// maxUsernameLen matches players.username VARCHAR(32). GitHub logins go up
// to 39 characters.
const maxUsernameLen = 32

// insertNewPlayer creates the player row for a first login. A taken username
// gets a random suffix instead of linking to the player that holds it: that
// player can be another person (a GitHub login freed by a rename and claimed
// by someone else) or a bot, and linking would hand over their account.
func insertNewPlayer(ctx context.Context, tx pgx.Tx, username, role string, avatarURL *string) (uuid.UUID, error) {
	base := truncate(username, maxUsernameLen)
	if base == "" {
		base = "player"
	}
	const attempts = 5
	for i := range attempts {
		name := base
		if i > 0 {
			suffix := "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:6]
			name = truncate(base, maxUsernameLen-len(suffix)) + suffix
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx,
			`INSERT INTO players (username, role, avatar_url)
			 VALUES ($1, $2::player_role, $3)
			 ON CONFLICT (username) DO NOTHING
			 RETURNING id`,
			name, role, avatarURL,
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // username taken
		}
		if err != nil {
			return uuid.Nil, fmt.Errorf("insert player: %w", err)
		}
		return id, nil
	}
	return uuid.Nil, fmt.Errorf("insert player: no free username for %q after %d attempts", base, attempts)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// CreateFamily inserts a refresh token family (a player_sessions row with
// the device info captured from the HTTP request) and its first refresh
// token, and returns the family ID.
func (s *Store) CreateFamily(ctx context.Context, params handler.CreateSessionParams) (uuid.UUID, error) {
	deviceInfo := map[string]string{
		"user_agent":      params.UserAgent,
		"accept_language": params.AcceptLanguage,
		"ip_address":      params.IPAddress,
	}
	info, err := json.Marshal(deviceInfo)
	if err != nil {
		return uuid.Nil, fmt.Errorf("marshal device_info: %w", err)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var sessionID uuid.UUID
	err = tx.QueryRow(ctx,
		`INSERT INTO player_sessions (player_id, device_info, expires_at)
		 VALUES ($1, $2, $3)
		 RETURNING id`,
		params.PlayerID, info, params.ExpiresAt,
	).Scan(&sessionID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert session: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, session_id) VALUES ($1, $2)`,
		params.TokenHash, sessionID,
	); err != nil {
		return uuid.Nil, fmt.Errorf("insert refresh token: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("commit: %w", err)
	}
	return sessionID, nil
}

// FindRefreshFamily returns the family of a refresh token without locking
// or changing it. refresh_tokens rows never move to another family, so the
// answer still holds when RotateRefreshToken runs.
func (s *Store) FindRefreshFamily(ctx context.Context, tokenHash []byte) (handler.RefreshFamily, error) {
	var (
		fam    handler.RefreshFamily
		active bool
	)
	err := s.pool.QueryRow(ctx,
		`SELECT s.id, s.player_id, s.revoked_at IS NULL AND s.expires_at > NOW()
		 FROM refresh_tokens t JOIN player_sessions s ON s.id = t.session_id
		 WHERE t.token_hash = $1`,
		tokenHash,
	).Scan(&fam.SessionID, &fam.PlayerID, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return handler.RefreshFamily{}, handler.ErrRefreshTokenUnknown
	}
	if err != nil {
		return handler.RefreshFamily{}, fmt.Errorf("find refresh family: %w", err)
	}
	if !active {
		return handler.RefreshFamily{}, handler.ErrFamilyInactive
	}
	return fam, nil
}

// RotateRefreshToken exchanges a refresh token. The family row is locked for
// the whole exchange, so concurrent refreshes of one family run one after
// the other and each sees the previous one's result.
func (s *Store) RotateRefreshToken(ctx context.Context, p handler.RotateParams) (handler.RotateResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return handler.RotateResult{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var (
		res        handler.RotateResult
		rotated    bool
		inGrace    bool
		replacedBy []byte
		active     bool
	)
	err = tx.QueryRow(ctx,
		`SELECT session_id FROM refresh_tokens WHERE token_hash = $1`, p.OldHash,
	).Scan(&res.SessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return handler.RotateResult{}, handler.ErrRefreshTokenUnknown
	}
	if err != nil {
		return handler.RotateResult{}, fmt.Errorf("find refresh token: %w", err)
	}
	if err := tx.QueryRow(ctx,
		`SELECT player_id, revoked_at IS NULL AND expires_at > NOW()
		 FROM player_sessions WHERE id = $1
		 FOR UPDATE`,
		res.SessionID,
	).Scan(&res.PlayerID, &active); err != nil {
		return handler.RotateResult{}, fmt.Errorf("lock family: %w", err)
	}
	if !active {
		return handler.RotateResult{}, handler.ErrFamilyInactive
	}
	// Read the token again now that the family is locked: a refresh that
	// held the lock before may have rotated it in the meantime, and a
	// statement started after that commit sees it.
	if err := tx.QueryRow(ctx,
		`SELECT rotated_at IS NOT NULL,
		        COALESCE(rotated_at > NOW() - make_interval(secs => $2), FALSE),
		        replaced_by
		 FROM refresh_tokens WHERE token_hash = $1`,
		p.OldHash, p.Grace.Seconds(),
	).Scan(&rotated, &inGrace, &replacedBy); err != nil {
		return handler.RotateResult{}, fmt.Errorf("read refresh token: %w", err)
	}

	if !rotated {
		if _, err := tx.Exec(ctx,
			`INSERT INTO refresh_tokens (token_hash, session_id) VALUES ($1, $2)`,
			p.NewHash, res.SessionID,
		); err != nil {
			return handler.RotateResult{}, fmt.Errorf("insert refresh token: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET rotated_at = NOW(), replaced_by = $2 WHERE token_hash = $1`,
			p.OldHash, p.NewHash,
		); err != nil {
			return handler.RotateResult{}, fmt.Errorf("mark refresh token rotated: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE player_sessions SET last_seen_at = NOW(), expires_at = $2 WHERE id = $1`,
			res.SessionID, p.ExpiresAt,
		); err != nil {
			return handler.RotateResult{}, fmt.Errorf("extend session: %w", err)
		}
		res.Outcome = handler.RotateRotated
		return res, commit(ctx, tx)
	}

	// Already rotated: the grace window covers only the immediately
	// previous token, i.e. one whose successor has not been rotated yet.
	if inGrace && bytes.Equal(replacedBy, p.NewHash) {
		var successorCurrent bool
		err := tx.QueryRow(ctx,
			`SELECT rotated_at IS NULL FROM refresh_tokens WHERE token_hash = $1`,
			replacedBy,
		).Scan(&successorCurrent)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return handler.RotateResult{}, fmt.Errorf("find successor: %w", err)
		}
		if successorCurrent {
			res.Outcome = handler.RotateGrace
			return res, commit(ctx, tx)
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE player_sessions SET revoked_at = NOW(), revoked_reason = $2
		 WHERE id = $1 AND revoked_at IS NULL`,
		res.SessionID, handler.RevokeReasonRefreshReuse,
	); err != nil {
		return handler.RotateResult{}, fmt.Errorf("revoke family: %w", err)
	}
	res.Outcome = handler.RotateReused
	return res, commit(ctx, tx)
}

func commit(ctx context.Context, tx pgx.Tx) error {
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// RevokeFamily revokes one family, scoped to the player that owns it so a
// token for one player can never revoke another player's family. It reports
// whether an active family was revoked.
func (s *Store) RevokeFamily(ctx context.Context, sessionID, playerID uuid.UUID, reason string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE player_sessions SET revoked_at = NOW(), revoked_reason = $3
		 WHERE id = $1 AND player_id = $2 AND revoked_at IS NULL`,
		sessionID, playerID, reason,
	)
	if err != nil {
		return false, fmt.Errorf("revoke family: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// RevokeAllFamilies revokes every active family of a player and returns
// their IDs, plus those of families revoked within the last
// middleware.RevokedSessionTTL: a redelivered ban whose first attempt
// revoked the families but failed to denylist them gets the same IDs again.
//
// The player row is locked first, as user-service's role change does, so the
// two mass revocations of one player run one after the other instead of
// deadlocking on player_sessions rows.
func (s *Store) RevokeAllFamilies(ctx context.Context, playerID uuid.UUID, reason string) ([]uuid.UUID, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("revoke all families: begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT 1 FROM players WHERE id = $1 FOR UPDATE`, playerID); err != nil {
		return nil, fmt.Errorf("revoke all families: lock player: %w", err)
	}
	rows, err := tx.Query(ctx,
		`WITH revoked AS (
		     UPDATE player_sessions SET revoked_at = NOW(), revoked_reason = $2
		     WHERE player_id = $1 AND revoked_at IS NULL
		     RETURNING id
		 )
		 SELECT id FROM revoked
		 UNION
		 SELECT id FROM player_sessions
		 WHERE player_id = $1 AND revoked_at > NOW() - make_interval(secs => $3)`,
		playerID, reason, middleware.RevokedSessionTTL.Seconds(),
	)
	if err != nil {
		return nil, fmt.Errorf("revoke all families: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("revoke all families: %w", err)
	}
	return ids, commit(ctx, tx)
}

// PruneSessions deletes what refresh can no longer use, once it is older
// than retention (the refresh lifetime):
//
//   - families revoked or expired more than retention ago, with their
//     refresh tokens (ON DELETE CASCADE);
//   - rotated refresh tokens of live families rotated more than retention
//     ago. Their cookie expired with them (it lives as long as the refresh
//     lifetime from the rotation that set it), so only a stolen copy could
//     still present one; the current token and recent predecessors stay, so
//     reuse detection keeps working for every cookie a browser can hold.
func (s *Store) PruneSessions(ctx context.Context, retention time.Duration) (families, tokens int64, err error) {
	secs := retention.Seconds()
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM player_sessions
		 WHERE revoked_at < NOW() - make_interval(secs => $1)
		    OR expires_at < NOW() - make_interval(secs => $1)`,
		secs,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("prune families: %w", err)
	}
	families = tag.RowsAffected()
	tag, err = s.pool.Exec(ctx,
		`DELETE FROM refresh_tokens
		 WHERE rotated_at < NOW() - make_interval(secs => $1)`,
		secs,
	)
	if err != nil {
		return families, 0, fmt.Errorf("prune refresh tokens: %w", err)
	}
	return families, tag.RowsAffected(), nil
}

// CheckActiveBan checks if a player has an active (non-expired) ban.
func (s *Store) CheckActiveBan(ctx context.Context, playerID uuid.UUID) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM users.bans
			WHERE player_id = $1
			AND lifted_at IS NULL
			AND (expires_at IS NULL OR expires_at > NOW())
		)`, playerID,
	).Scan(&exists)
	return exists, err
}

// GetPlayer fetches a player by ID.
func (s *Store) GetPlayer(ctx context.Context, id uuid.UUID) (handler.Player, error) {
	var p handler.Player
	var role string
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, role, is_bot FROM players WHERE id = $1 AND deleted_at IS NULL`,
		id,
	).Scan(&p.ID, &p.Username, &role, &p.IsBot)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, handler.ErrPlayerNotFound
	}
	if err != nil {
		return p, fmt.Errorf("get player: %w", err)
	}
	p.Role = role
	return p, nil
}
