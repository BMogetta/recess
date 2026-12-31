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

// Actions user-service records for its own admin routes.
const (
	ActionBanIssued      = "ban_issued"
	ActionBanLifted      = "ban_lifted"
	ActionReportReviewed = "report_reviewed"
	ActionEmailAdded     = "email_added"
	ActionEmailRemoved   = "email_removed"
	ActionRoleChanged    = "role_changed"
	ActionBroadcastSent  = "broadcast_sent"
	// ActionFeedbackStatusChanged moves a feedback entry between new, seen
	// and closed.
	ActionFeedbackStatusChanged = "feedback_status_changed"
	// ActionDeadLetterReplayed and ActionDeadLetterDiscarded act on a
	// dead-lettered Streams entry or archived Asynq task of any service.
	ActionDeadLetterReplayed  = "dead_letter_replayed"
	ActionDeadLetterDiscarded = "dead_letter_discarded"
)

// DMReadWindow is how long one owner access to a DM conversation lasts:
// pages read within it from the first page share one audit row.
const DMReadWindow = 10 * time.Minute

// Entry is one admin action to record.
type Entry struct {
	Service    string
	ActorID    uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	// Reason is the admin's stated reason; empty when the action takes none.
	Reason  string
	Details map[string]any
	// RecordID, when set, is the audit row's event_id instead of a fresh
	// one. Tasks that share it describe one logical action (the pages of one
	// owner DM access) and user-service folds them into one row.
	RecordID uuid.UUID
	// OccurredAt is when the action happened; zero means now. Set it from a
	// clock every replica shares when rows are compared across replicas.
	OccurredAt time.Time
}

// NewTask builds the audit:record outbox task for e. The payload's event_id
// is the idempotency key user-service dedupes on: e.RecordID when set,
// otherwise the task's own ID. The outbox row and Asynq task ID are always
// fresh, so tasks sharing a RecordID are each delivered.
func NewTask(e Entry) (taskoutbox.Task, error) {
	id := uuid.New()
	recordID := e.RecordID
	if recordID == uuid.Nil {
		recordID = id
	}
	occurred := e.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now()
	}
	rec := events.AuditRecord{
		Meta: events.Meta{
			EventID:    recordID.String(),
			OccurredAt: occurred.UTC(),
			Version:    1,
		},
		Service:    e.Service,
		ActorID:    e.ActorID.String(),
		Action:     e.Action,
		TargetType: e.TargetType,
		TargetID:   e.TargetID,
		Reason:     e.Reason,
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
