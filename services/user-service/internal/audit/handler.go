// Package audit consumes audit:record tasks: admin actions taken in other
// services (game-server force-closes, chat-service message hides and owner
// DM reads), written to admin.audit_logs so the admin panel shows one trail.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/events"
)

// knownServices are the producers allowed to write to the trail. user-service
// writes its own rows directly and never sends itself a task.
var knownServices = map[string]bool{
	"game-server":  true,
	"chat-service": true,
}

// Recorder is the store part the handler needs.
type Recorder interface {
	RecordRemoteAudit(ctx context.Context, e store.RemoteAuditEntry) (bool, error)
}

// Handler handles audit:record tasks.
type Handler struct {
	store Recorder
	log   *slog.Logger
}

func NewHandler(st Recorder, log *slog.Logger) *Handler {
	return &Handler{store: st, log: log}
}

// HandleAuditRecord writes one task to admin.audit_logs. A malformed task is
// dropped without retry (asynq.SkipRetry archives it); a store failure is
// retried. Redelivery is harmless: the row is keyed on event_id (dm_read
// pages sharing one fold into that row, see store.RecordRemoteAudit).
func (h *Handler) HandleAuditRecord(ctx context.Context, t *asynq.Task) error {
	entry, err := parse(t.Payload())
	if err != nil {
		h.log.ErrorContext(ctx, "audit: malformed audit:record task", "error", err)
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	changed, err := h.store.RecordRemoteAudit(ctx, entry)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		// The actor is not a player: retrying cannot fix it.
		h.log.ErrorContext(ctx, "audit: audit:record actor is not a player", "event_id", entry.EventID, "actor_id", entry.ActorID)
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	if err != nil {
		return err
	}
	if !changed {
		h.log.InfoContext(ctx, "audit: audit:record already recorded", "event_id", entry.EventID)
	}
	return nil
}

var errMalformed = errors.New("malformed audit record")

// foreignKeyViolation is Postgres SQLSTATE 23503 (actor_id not in players).
const foreignKeyViolation = "23503"

func parse(payload []byte) (store.RemoteAuditEntry, error) {
	var rec events.AuditRecord
	if err := json.Unmarshal(payload, &rec); err != nil {
		return store.RemoteAuditEntry{}, fmt.Errorf("%w: %w", errMalformed, err)
	}
	eventID, err := uuid.Parse(rec.EventID)
	if err != nil {
		return store.RemoteAuditEntry{}, fmt.Errorf("%w: event_id: %w", errMalformed, err)
	}
	actorID, err := uuid.Parse(rec.ActorID)
	if err != nil {
		return store.RemoteAuditEntry{}, fmt.Errorf("%w: actor_id: %w", errMalformed, err)
	}
	if !knownServices[rec.Service] {
		return store.RemoteAuditEntry{}, fmt.Errorf("%w: unknown service %q", errMalformed, rec.Service)
	}
	if rec.Action == "" || rec.TargetType == "" || rec.TargetID == "" {
		return store.RemoteAuditEntry{}, fmt.Errorf("%w: action, target_type and target_id are required", errMalformed)
	}
	return store.RemoteAuditEntry{
		EventID:    eventID,
		Service:    rec.Service,
		ActorID:    actorID,
		Action:     rec.Action,
		TargetType: rec.TargetType,
		TargetID:   rec.TargetID,
		Reason:     rec.Reason,
		Details:    rec.Details,
		OccurredAt: rec.OccurredAt,
	}, nil
}
