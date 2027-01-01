package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *pgStore) CreateReport(ctx context.Context, params CreateReportParams) (PlayerReport, error) {
	row := s.db.QueryRow(ctx, `
		INSERT INTO users.player_reports (reporter_id, reported_id, reason, context)
		VALUES ($1, $2, $3, $4)
		RETURNING id, reporter_id, reported_id, reason, context,
		          status, reviewed_by, reviewed_at, resolution, ban_id, created_at
	`, params.ReporterID, params.ReportedID, params.Reason, params.Context)

	report, err := scanReport(row)
	// The only foreign keys are the two players: the reporter is the caller,
	// so a violation means the reported player does not exist.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return PlayerReport{}, ErrNotFound
	}
	return report, err
}

// foreignKeyViolation is Postgres SQLSTATE 23503.
const foreignKeyViolation = "23503"

// ReviewReport closes a pending report. A linked ban must be one of the
// reported player's bans: the check is in the query, so a ban of someone
// else can never be recorded as the outcome of this report. audit commits
// with the review.
func (s *pgStore) ReviewReport(ctx context.Context, params ReviewReportParams, audit AuditEntry) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reportedID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT reported_id FROM users.player_reports
		WHERE id = $1 AND status = 'pending'
		FOR UPDATE
	`, params.ReportID).Scan(&reportedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	if params.BanID != nil {
		var found bool
		err = tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM users.bans WHERE id = $1 AND player_id = $2)
		`, *params.BanID, reportedID).Scan(&found)
		if err != nil {
			return err
		}
		if !found {
			return ErrBanNotOfReportedPlayer
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE users.player_reports
		SET status      = 'reviewed',
		    reviewed_by = $2,
		    reviewed_at = NOW(),
		    resolution  = $3,
		    ban_id      = $4
		WHERE id = $1 AND status = 'pending'
	`, params.ReportID, params.ReviewedBy, params.Resolution, params.BanID); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, audit); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *pgStore) ListPendingReports(ctx context.Context, limit, offset int) ([]PlayerReport, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, reporter_id, reported_id, reason, context,
		       status, reviewed_by, reviewed_at, resolution, ban_id, created_at
		FROM users.player_reports
		WHERE status = 'pending'
		ORDER BY created_at ASC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReports(rows)
}

func (s *pgStore) ListReportsByPlayer(ctx context.Context, reportedID uuid.UUID) ([]PlayerReport, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, reporter_id, reported_id, reason, context,
		       status, reviewed_by, reviewed_at, resolution, ban_id, created_at
		FROM users.player_reports
		WHERE reported_id = $1
		ORDER BY created_at DESC
	`, reportedID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReports(rows)
}

// --- helpers -----------------------------------------------------------------

func scanReport(row pgx.Row) (PlayerReport, error) {
	var r PlayerReport
	err := row.Scan(
		&r.ID, &r.ReporterID, &r.ReportedID, &r.Reason, &r.Context,
		&r.Status, &r.ReviewedBy, &r.ReviewedAt, &r.Resolution, &r.BanID, &r.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlayerReport{}, ErrNotFound
	}
	return r, err
}

func scanReports(rows pgx.Rows) ([]PlayerReport, error) {
	var out []PlayerReport
	for rows.Next() {
		var r PlayerReport
		if err := rows.Scan(
			&r.ID, &r.ReporterID, &r.ReportedID, &r.Reason, &r.Context,
			&r.Status, &r.ReviewedBy, &r.ReviewedAt, &r.Resolution, &r.BanID, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
