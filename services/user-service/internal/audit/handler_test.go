package audit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	"github.com/recess/shared/events"
)

type fakeRecorder struct {
	entries []store.RemoteAuditEntry
	seen    map[uuid.UUID]bool
	err     error
}

func (f *fakeRecorder) RecordRemoteAudit(_ context.Context, e store.RemoteAuditEntry) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	if f.seen == nil {
		f.seen = map[uuid.UUID]bool{}
	}
	if f.seen[e.EventID] {
		return false, nil
	}
	f.seen[e.EventID] = true
	f.entries = append(f.entries, e)
	return true, nil
}

func TestHandleAuditRecord_WritesEntryOnce(t *testing.T) {
	rec := &fakeRecorder{}
	h := NewHandler(rec, slog.Default())
	actor := uuid.New()
	task, err := audit.NewTask(audit.Entry{
		Service: "game-server", ActorID: actor, Action: audit.ActionSessionForceClosed,
		TargetType: "session", TargetID: "s1", Reason: "stuck", Details: map[string]any{"room_id": "r1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	at := asynq.NewTask(events.TaskAuditRecord, task.Payload)
	for range 2 {
		if err := h.HandleAuditRecord(context.Background(), at); err != nil {
			t.Fatalf("HandleAuditRecord: %v", err)
		}
	}
	if len(rec.entries) != 1 {
		t.Fatalf("expected one entry for a redelivered task, got %d", len(rec.entries))
	}
	got := rec.entries[0]
	if got.EventID != task.EventID || got.ActorID != actor || got.Service != "game-server" ||
		got.Action != audit.ActionSessionForceClosed || got.Reason != "stuck" || got.Details["room_id"] != "r1" || got.OccurredAt.IsZero() {
		t.Fatalf("unexpected entry: %+v", got)
	}
}

func TestHandleAuditRecord_MalformedIsNotRetried(t *testing.T) {
	h := NewHandler(&fakeRecorder{}, slog.Default())
	for name, payload := range map[string]string{
		"not json":        `{`,
		"bad event_id":    `{"event_id":"x","service":"game-server","actor_id":"` + uuid.NewString() + `","action":"a","target_type":"t","target_id":"i"}`,
		"bad actor":       `{"event_id":"` + uuid.NewString() + `","service":"game-server","actor_id":"x","action":"a","target_type":"t","target_id":"i"}`,
		"unknown service": `{"event_id":"` + uuid.NewString() + `","service":"user-service","actor_id":"` + uuid.NewString() + `","action":"a","target_type":"t","target_id":"i"}`,
		"no action":       `{"event_id":"` + uuid.NewString() + `","service":"chat-service","actor_id":"` + uuid.NewString() + `","target_type":"t","target_id":"i"}`,
	} {
		err := h.HandleAuditRecord(context.Background(), asynq.NewTask(events.TaskAuditRecord, []byte(payload)))
		if !errors.Is(err, asynq.SkipRetry) {
			t.Errorf("%s: expected SkipRetry, got %v", name, err)
		}
	}
}

func TestHandleAuditRecord_StoreErrorIsRetried(t *testing.T) {
	h := NewHandler(&fakeRecorder{err: errors.New("db down")}, slog.Default())
	task, _ := audit.NewTask(audit.Entry{
		Service: "chat-service", ActorID: uuid.New(), Action: audit.ActionMessageHidden,
		TargetType: "room_message", TargetID: uuid.NewString(),
	})
	err := h.HandleAuditRecord(context.Background(), asynq.NewTask(events.TaskAuditRecord, task.Payload))
	if err == nil || errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("expected a retryable error, got %v", err)
	}
}

// An actor that is not a player is permanent: archive without retrying.
func TestHandleAuditRecord_UnknownActorIsNotRetried(t *testing.T) {
	h := NewHandler(&fakeRecorder{err: fmt.Errorf("RecordRemoteAudit: %w", &pgconn.PgError{Code: "23503"})}, slog.Default())
	task, _ := audit.NewTask(audit.Entry{
		Service: "game-server", ActorID: uuid.New(), Action: audit.ActionSessionForceClosed,
		TargetType: "session", TargetID: uuid.NewString(),
	})
	err := h.HandleAuditRecord(context.Background(), asynq.NewTask(events.TaskAuditRecord, task.Payload))
	if !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("expected SkipRetry, got %v", err)
	}
}
