package audit

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/shared/events"
)

func TestNewTask(t *testing.T) {
	actor := uuid.New()
	task, err := NewTask(Entry{
		Service:    "game-server",
		ActorID:    actor,
		Action:     ActionSessionForceClosed,
		TargetType: "session",
		TargetID:   "s1",
		Details:    map[string]any{"reason": "stuck"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.TaskType != events.TaskAuditRecord || task.Queue != events.QueueUser {
		t.Fatalf("routing: got %s on %s", task.TaskType, task.Queue)
	}
	var rec events.AuditRecord
	if err := json.Unmarshal(task.Payload, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.EventID != task.EventID.String() {
		t.Fatalf("payload event_id %s must match the task's %s", rec.EventID, task.EventID)
	}
	if rec.Service != "game-server" || rec.ActorID != actor.String() || rec.Action != ActionSessionForceClosed ||
		rec.TargetType != "session" || rec.TargetID != "s1" || rec.Details["reason"] != "stuck" || rec.Version != 1 {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

// Tasks sharing a RecordID carry it as the payload event_id but keep their
// own outbox and Asynq IDs, so each one is delivered.
func TestNewTask_RecordID(t *testing.T) {
	recordID := uuid.New()
	entry := Entry{
		Service: "chat-service", ActorID: uuid.New(), Action: ActionDMRead,
		TargetType: "dm_conversation", TargetID: "a:b", RecordID: recordID,
	}
	first, err := NewTask(entry)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewTask(entry)
	if err != nil {
		t.Fatal(err)
	}
	if first.EventID == second.EventID || first.EventID == recordID {
		t.Fatalf("outbox IDs must be fresh: %s, %s (record %s)", first.EventID, second.EventID, recordID)
	}
	for _, payload := range [][]byte{first.Payload, second.Payload} {
		var rec events.AuditRecord
		if err := json.Unmarshal(payload, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.EventID != recordID.String() {
			t.Fatalf("payload event_id %s, want the record ID %s", rec.EventID, recordID)
		}
	}
}

func TestNewTask_OccurredAt(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	task, err := NewTask(Entry{Service: "chat-service", ActorID: uuid.New(), Action: ActionDMRead,
		TargetType: "dm_conversation", TargetID: "a:b", OccurredAt: at})
	if err != nil {
		t.Fatal(err)
	}
	var rec events.AuditRecord
	if err := json.Unmarshal(task.Payload, &rec); err != nil {
		t.Fatal(err)
	}
	if !rec.OccurredAt.Equal(at) || rec.OccurredAt.Location() != time.UTC {
		t.Fatalf("occurred_at %v, want %v in UTC", rec.OccurredAt, at)
	}
}
