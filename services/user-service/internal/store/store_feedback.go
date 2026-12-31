package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const feedbackColumns = `id, player_id, category, description, app_version, route,
		       screenshot IS NOT NULL, status, created_at, updated_at`

func (s *pgStore) CreateFeedback(ctx context.Context, params CreateFeedbackParams) (Feedback, error) {
	var shotType *string
	if params.Screenshot != nil {
		shotType = &params.ScreenshotType
	}
	row := s.db.QueryRow(ctx, `
		INSERT INTO users.feedback
		       (player_id, category, description, app_version, route, screenshot, screenshot_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+feedbackColumns,
		params.PlayerID, params.Category, params.Description, params.AppVersion, params.Route,
		params.Screenshot, shotType)
	return scanFeedback(row)
}

func (s *pgStore) ListFeedback(ctx context.Context, status FeedbackStatus, limit, offset int) ([]Feedback, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset = max(offset, 0)
	// An empty status matches every row: `$1 = ''` keeps one parameterized
	// query instead of building SQL per filter.
	rows, err := s.db.Query(ctx, `
		SELECT `+feedbackColumns+`
		FROM users.feedback
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC, id
		LIMIT $2 OFFSET $3
	`, string(status), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Feedback
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *pgStore) GetFeedbackScreenshot(ctx context.Context, feedbackID uuid.UUID) (FeedbackScreenshot, error) {
	var shot FeedbackScreenshot
	err := s.db.QueryRow(ctx, `
		SELECT screenshot, screenshot_type
		FROM users.feedback
		WHERE id = $1 AND screenshot IS NOT NULL
	`, feedbackID).Scan(&shot.Data, &shot.ContentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return FeedbackScreenshot{}, ErrNotFound
	}
	return shot, err
}

func (s *pgStore) SetFeedbackStatus(ctx context.Context, feedbackID uuid.UUID, status FeedbackStatus) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE users.feedback
		SET status = $2, updated_at = NOW()
		WHERE id = $1
	`, feedbackID, string(status))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanFeedback(row pgx.Row) (Feedback, error) {
	var f Feedback
	err := row.Scan(&f.ID, &f.PlayerID, &f.Category, &f.Description, &f.AppVersion, &f.Route,
		&f.HasScreenshot, &f.Status, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Feedback{}, ErrNotFound
	}
	return f, err
}
