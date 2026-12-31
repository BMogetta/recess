package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// ServiceUserService is the service column of rows user-service writes for
// its own admin actions.
const ServiceUserService = "user-service"

// AuditLog represents a single admin audit log entry.
type AuditLog struct {
	ID         uuid.UUID `json:"id"`
	ActorID    uuid.UUID `json:"actor_id"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	// Reason is the admin's stated reason, when the action takes one.
	Reason  *string         `json:"reason,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
	// Service is where the action happened: user-service, or the service
	// that sent the audit:record task.
	Service   string    `json:"service"`
	CreatedAt time.Time `json:"created_at"`
	// LastPageReadAt is set on a dm_read row when the owner read more than
	// one page of the conversation in the same access: the latest page.
	LastPageReadAt *time.Time `json:"last_page_read_at,omitempty"`
}

// AuditEntry is one of user-service's own admin actions. The store methods
// that take one write it in the transaction of the action itself, so the
// action and its audit row commit together.
type AuditEntry struct {
	ActorID    uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	// Reason is the admin's stated reason; empty stores NULL.
	Reason  string
	Details map[string]any
}

// RemoteAuditEntry is an audit:record task from another service. EventID is
// the task's idempotency key.
type RemoteAuditEntry struct {
	EventID    uuid.UUID
	Service    string
	ActorID    uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	Reason     string
	Details    map[string]any
	OccurredAt time.Time
}

// AuditFilter holds optional filters for listing audit logs.
type AuditFilter struct {
	ActorID    *uuid.UUID
	TargetID   *string
	Service    *string
	Action     *string
	TargetType *string
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

// LogAction writes an admin action that changes no row of its own (a
// broadcast). Actions that do write go through the store method of the
// action, which records the entry in the same transaction.
func (s *pgStore) LogAction(ctx context.Context, e AuditEntry) error {
	return insertAudit(ctx, s.db, e)
}

// withDetail returns details with key set, allocating the map if needed.
func withDetail(details map[string]any, key string, value any) map[string]any {
	if details == nil {
		details = map[string]any{}
	}
	details[key] = value
	return details
}

// execer is the part of a pool or transaction insertAudit needs.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func insertAudit(ctx context.Context, db execer, e AuditEntry) error {
	var detailsJSON []byte
	if e.Details != nil {
		var err error
		detailsJSON, err = json.Marshal(e.Details)
		if err != nil {
			return fmt.Errorf("audit %s: marshal details: %w", e.Action, err)
		}
	}
	_, err := db.Exec(ctx,
		`INSERT INTO admin.audit_logs (actor_id, action, target_type, target_id, reason, details, service)
		 VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7)`,
		e.ActorID, e.Action, e.TargetType, e.TargetID, e.Reason, detailsJSON, ServiceUserService,
	)
	if err != nil {
		return fmt.Errorf("audit %s: %w", e.Action, err)
	}
	return nil
}

// actionDMRead is chat-service's owner DM read (shared/audit.ActionDMRead).
const actionDMRead = "dm_read"

// RecordRemoteAudit writes an audit:record task once: a redelivered task
// (same event_id) is ignored. created_at is when the action happened, not
// when the task arrived.
//
// dm_read is the exception: chat-service sends one task per page read and
// every page of one access shares an event_id, so a repeat folds into the
// existing row. created_at keeps the earliest page and last_page_read_at the
// latest one (NULL while a single page is known), whatever order the tasks
// arrive in. A repeat that would not move either bound changes nothing.
//
// Reports whether the trail changed (a new row, or a dm_read row widened).
func (s *pgStore) RecordRemoteAudit(ctx context.Context, e RemoteAuditEntry) (bool, error) {
	var detailsJSON []byte
	if e.Details != nil {
		var err error
		detailsJSON, err = json.Marshal(e.Details)
		if err != nil {
			return false, fmt.Errorf("RecordRemoteAudit marshal details: %w", err)
		}
	}
	occurred := e.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now()
	}
	tag, err := s.db.Exec(ctx,
		`INSERT INTO admin.audit_logs AS a (actor_id, action, target_type, target_id, details, service, event_id, created_at, reason)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($10, ''))
		 ON CONFLICT (event_id) DO UPDATE SET
		   created_at = LEAST(a.created_at, EXCLUDED.created_at),
		   last_page_read_at = NULLIF(
		     GREATEST(COALESCE(a.last_page_read_at, a.created_at), EXCLUDED.created_at),
		     LEAST(a.created_at, EXCLUDED.created_at))
		 WHERE a.action = $9 AND EXCLUDED.action = $9
		   AND a.actor_id = EXCLUDED.actor_id AND a.service = EXCLUDED.service
		   AND a.target_type = EXCLUDED.target_type AND a.target_id = EXCLUDED.target_id
		   AND (EXCLUDED.created_at < a.created_at
		        OR EXCLUDED.created_at > COALESCE(a.last_page_read_at, a.created_at))`,
		e.ActorID, e.Action, e.TargetType, e.TargetID, detailsJSON, e.Service, e.EventID, occurred, actionDMRead, e.Reason,
	)
	if err != nil {
		return false, fmt.Errorf("RecordRemoteAudit: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *pgStore) ListAuditLogs(ctx context.Context, filter AuditFilter) ([]AuditLog, error) {
	var (
		clauses []string
		args    []any
		idx     = 1
	)

	if filter.ActorID != nil {
		clauses = append(clauses, fmt.Sprintf("actor_id = $%d", idx))
		args = append(args, *filter.ActorID)
		idx++
	}
	if filter.TargetID != nil {
		clauses = append(clauses, fmt.Sprintf("target_id = $%d", idx))
		args = append(args, *filter.TargetID)
		idx++
	}
	if filter.Service != nil {
		clauses = append(clauses, fmt.Sprintf("service = $%d", idx))
		args = append(args, *filter.Service)
		idx++
	}
	if filter.Action != nil {
		clauses = append(clauses, fmt.Sprintf("action = $%d", idx))
		args = append(args, *filter.Action)
		idx++
	}
	if filter.TargetType != nil {
		clauses = append(clauses, fmt.Sprintf("target_type = $%d", idx))
		args = append(args, *filter.TargetType)
		idx++
	}
	if filter.From != nil {
		clauses = append(clauses, fmt.Sprintf("created_at >= $%d", idx))
		args = append(args, *filter.From)
		idx++
	}
	if filter.To != nil {
		clauses = append(clauses, fmt.Sprintf("created_at <= $%d", idx))
		args = append(args, *filter.To)
		idx++
	}

	query := "SELECT id, actor_id, action, target_type, target_id, reason, details, service, created_at, last_page_read_at FROM admin.audit_logs"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at DESC"

	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", idx, idx+1)
	args = append(args, limit, filter.Offset)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("ListAuditLogs: %w", err)
	}
	defer rows.Close()

	logs := []AuditLog{}
	for rows.Next() {
		var l AuditLog
		if err := rows.Scan(&l.ID, &l.ActorID, &l.Action, &l.TargetType, &l.TargetID, &l.Reason, &l.Details, &l.Service, &l.CreatedAt, &l.LastPageReadAt); err != nil {
			return nil, fmt.Errorf("ListAuditLogs scan: %w", err)
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}
