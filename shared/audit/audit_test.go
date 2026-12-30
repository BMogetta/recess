package audit

import (
	"encoding/json"
	"testing"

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
