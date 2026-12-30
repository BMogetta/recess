package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/recess/shared/avatar"
)

func (s *pgStore) FindPlayerByUsername(ctx context.Context, username string) (Player, error) {
	row := s.db.QueryRow(ctx,
		`SELECT id, username, avatar_url, role, is_bot, created_at, deleted_at
		 FROM players
		 WHERE LOWER(username) = LOWER($1) AND deleted_at IS NULL AND is_bot = FALSE`,
		username,
	)
	var p Player
	if err := row.Scan(&p.ID, &p.Username, &p.AvatarURL, &p.Role, &p.IsBot, &p.CreatedAt, &p.DeletedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Player{}, fmt.Errorf("player not found")
		}
		return Player{}, fmt.Errorf("FindPlayerByUsername: %w", err)
	}
	return p, nil
}

func (s *pgStore) GetProfile(ctx context.Context, playerID uuid.UUID) (PlayerProfile, error) {
	// LEFT JOIN on user_profiles so rows that never upserted a profile still
	// return identity fields (username, is_bot, bot_profile) and a default
	// avatar. This lets the profile page render bots even though they will
	// never fill in their profile.
	row := s.db.QueryRow(ctx, `
		SELECT p.id, p.username, p.avatar_url, p.is_bot, p.bot_profile,
		       pp.avatar, pp.display_name, pp.pronouns, pp.bio, pp.country,
		       pp.favorite_game, pp.title, pp.banner_color,
		       COALESCE(pp.updated_at, p.created_at)
		FROM players p
		LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
		WHERE p.id = $1 AND p.deleted_at IS NULL
	`, playerID)

	var p PlayerProfile
	var spec []byte
	err := row.Scan(&p.PlayerID, &p.Username, &p.AvatarURL, &p.IsBot, &p.BotProfile,
		&spec, &p.DisplayName, &p.Pronouns, &p.Bio, &p.Country,
		&p.FavoriteGame, &p.Title, &p.BannerColor, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// Caller navigated to a player that does not exist (or is soft-deleted).
		return PlayerProfile{}, fmt.Errorf("player not found")
	}
	if err != nil {
		return PlayerProfile{}, err
	}
	p.Avatar = storedOrDefaultAvatar(ctx, playerID, spec)
	return p, nil
}

// storedOrDefaultAvatar decodes a stored spec. A missing spec, or one that no
// longer validates (for example after an option was retired from the
// schema), falls back to the player's default so the account still renders.
func storedOrDefaultAvatar(ctx context.Context, playerID uuid.UUID, raw []byte) avatar.Spec {
	if len(raw) == 0 {
		return avatar.Default(playerID.String())
	}
	var spec avatar.Spec
	if err := json.Unmarshal(raw, &spec); err != nil || avatar.Validate(spec) != nil {
		slog.WarnContext(ctx, "profile: stored avatar is invalid, using the default", "player_id", playerID)
		return avatar.Default(playerID.String())
	}
	return spec
}

func (s *pgStore) UpsertProfile(ctx context.Context, params UpsertProfileParams) (PlayerProfile, error) {
	// The WHERE clause enforces the title rule in the same statement as the
	// write: a title must name an achievement the player has unlocked (tier
	// 1 or higher), otherwise no row is written. avatar is never written
	// here: a new row leaves it NULL (the default is generated on read) and
	// later upserts keep whatever UpdateAvatar stored.
	tag, err := s.db.Exec(ctx, `
		INSERT INTO users.player_profiles
		       (player_id, display_name, pronouns, bio, country, favorite_game, title, banner_color)
		SELECT $1, $2, $3, $4, $5, $6, $7::text, $8
		WHERE $7::text IS NULL OR EXISTS (
			SELECT 1 FROM users.player_achievements
			WHERE player_id = $1 AND achievement_key = $7::text AND tier >= 1
		)
		ON CONFLICT (player_id) DO UPDATE
		SET display_name  = EXCLUDED.display_name,
		    pronouns      = EXCLUDED.pronouns,
		    bio           = EXCLUDED.bio,
		    country       = EXCLUDED.country,
		    favorite_game = EXCLUDED.favorite_game,
		    title         = EXCLUDED.title,
		    banner_color  = EXCLUDED.banner_color,
		    updated_at    = NOW()
	`, params.PlayerID, params.DisplayName, params.Pronouns, params.Bio, params.Country,
		params.FavoriteGame, params.Title, params.BannerColor)
	if err != nil {
		return PlayerProfile{}, fmt.Errorf("upsert profile: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return PlayerProfile{}, ErrTitleNotUnlocked
	}
	// Re-read via GetProfile so identity fields (username, avatar, is_bot,
	// bot_profile) come back in the same shape every caller expects.
	return s.GetProfile(ctx, params.PlayerID)
}

func (s *pgStore) UpdateAvatar(ctx context.Context, playerID uuid.UUID, spec avatar.Spec) (PlayerProfile, error) {
	// Saving the generated default stores NULL, so the account keeps
	// following the generation rule like one that never saved an avatar.
	var stored any
	if !avatar.Equal(spec, avatar.Default(playerID.String())) {
		raw, err := json.Marshal(spec)
		if err != nil {
			return PlayerProfile{}, fmt.Errorf("encode avatar: %w", err)
		}
		stored = raw
	}
	if _, err := s.db.Exec(ctx, `
		INSERT INTO users.player_profiles (player_id, avatar)
		VALUES ($1, $2)
		ON CONFLICT (player_id) DO UPDATE
		SET avatar     = EXCLUDED.avatar,
		    updated_at = NOW()
	`, playerID, stored); err != nil {
		return PlayerProfile{}, fmt.Errorf("update avatar: %w", err)
	}
	return s.GetProfile(ctx, playerID)
}

func (s *pgStore) GetAvatars(ctx context.Context, playerIDs []uuid.UUID) (map[uuid.UUID]avatar.Spec, error) {
	out := make(map[uuid.UUID]avatar.Spec, len(playerIDs))
	if len(playerIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT player_id, avatar
		FROM users.player_profiles
		WHERE player_id = ANY($1) AND avatar IS NOT NULL
	`, playerIDs)
	if err != nil {
		return nil, fmt.Errorf("GetAvatars: %w", err)
	}
	defer rows.Close()
	stored := make(map[uuid.UUID][]byte, len(playerIDs))
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("GetAvatars scan: %w", err)
		}
		stored[id] = raw
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetAvatars rows: %w", err)
	}
	for _, id := range playerIDs {
		out[id] = storedOrDefaultAvatar(ctx, id, stored[id])
	}
	return out, nil
}

func (s *pgStore) UpsertAchievement(ctx context.Context, playerID uuid.UUID, key string, tier, progress int) (PlayerAchievement, error) {
	row := s.db.QueryRow(ctx, `
		INSERT INTO users.player_achievements (player_id, achievement_key, tier, progress)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (player_id, achievement_key) DO UPDATE
		SET tier     = GREATEST(users.player_achievements.tier, EXCLUDED.tier),
		    progress = EXCLUDED.progress
		RETURNING id, player_id, achievement_key, tier, progress, unlocked_at
	`, playerID, key, tier, progress)

	var a PlayerAchievement
	err := row.Scan(&a.ID, &a.PlayerID, &a.AchievementKey, &a.Tier, &a.Progress, &a.UnlockedAt)
	return a, err
}

func (s *pgStore) ListAchievements(ctx context.Context, playerID uuid.UUID) ([]PlayerAchievement, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, player_id, achievement_key, tier, progress, unlocked_at
		FROM users.player_achievements
		WHERE player_id = $1
		ORDER BY unlocked_at DESC
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PlayerAchievement
	for rows.Next() {
		var a PlayerAchievement
		if err := rows.Scan(&a.ID, &a.PlayerID, &a.AchievementKey, &a.Tier, &a.Progress, &a.UnlockedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *pgStore) ApplySessionAchievements(ctx context.Context, sessionID, playerID uuid.UUID, compute func(current []PlayerAchievement) (SessionAchievementWrites, error)) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO users.achievement_events (session_id, player_id)
		VALUES ($1, $2)
		ON CONFLICT (session_id, player_id) DO NOTHING
	`, sessionID, playerID)
	if err != nil {
		return false, fmt.Errorf("record achievement event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	// Progress is read-modify-write. Serialize concurrent sessions of the same
	// player (different replicas) so neither overwrites the other's increment.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, playerID); err != nil {
		return false, fmt.Errorf("lock player achievements: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT id, player_id, achievement_key, tier, progress, unlocked_at
		FROM users.player_achievements
		WHERE player_id = $1
	`, playerID)
	if err != nil {
		return false, fmt.Errorf("load achievements: %w", err)
	}
	current, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlayerAchievement, error) {
		var a PlayerAchievement
		err := row.Scan(&a.ID, &a.PlayerID, &a.AchievementKey, &a.Tier, &a.Progress, &a.UnlockedAt)
		return a, err
	})
	if err != nil {
		return false, fmt.Errorf("scan achievements: %w", err)
	}

	writes, err := compute(current)
	if err != nil {
		return false, fmt.Errorf("compute achievements: %w", err)
	}
	for _, u := range writes.Updates {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users.player_achievements (player_id, achievement_key, tier, progress)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (player_id, achievement_key) DO UPDATE
			SET tier     = GREATEST(users.player_achievements.tier, EXCLUDED.tier),
			    progress = EXCLUDED.progress
		`, playerID, u.Key, u.Tier, u.Progress); err != nil {
			return false, fmt.Errorf("upsert achievement %s: %w", u.Key, err)
		}
	}
	for _, t := range writes.Tasks {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users.task_outbox (event_id, task_type, queue, payload)
			VALUES ($1, $2, $3, $4)
		`, t.EventID, t.TaskType, t.Queue, t.Payload); err != nil {
			return false, fmt.Errorf("insert outbox task %s: %w", t.TaskType, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}
