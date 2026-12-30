// Package audit builds audit:record tasks for the admin audit trail that
// user-service owns (admin.audit_logs). Producers write the task to their
// transactional outbox (shared/taskoutbox) together with the action itself.
package audit

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/recess/shared/events"
	"github.com/recess/shared/taskoutbox"
)

// Actions recorded by services other than user-service.
const (
	ActionSessionForceClosed = "session_force_closed"
	ActionMessageHidden      = "message_hidden"
	ActionDMRead             = "dm_read"
)

// Entry is one admin action to record.
type Entry struct {
	Service    string
	ActorID    uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	Details    map[string]any
}

// NewTask builds the audit:record outbox task for e. The task's event_id is
// the idempotency key user-service dedupes on.
func NewTask(e Entry) (taskoutbox.Task, error) {
	id := uuid.New()
	rec := events.AuditRecord{
		Meta: events.Meta{
			EventID:    id.String(),
			OccurredAt: time.Now().UTC(),
			Version:    1,
		},
		Service:    e.Service,
		ActorID:    e.ActorID.String(),
		Action:     e.Action,
		TargetType: e.TargetType,
		TargetID:   e.TargetID,
		Details:    e.Details,
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return taskoutbox.Task{}, fmt.Errorf("marshal %s: %w", events.TaskAuditRecord, err)
	}
	return taskoutbox.Task{
		EventID:  id,
		TaskType: events.TaskAuditRecord,
		Queue:    events.QueueUser,
		Payload:  b,
	}, nil
}
