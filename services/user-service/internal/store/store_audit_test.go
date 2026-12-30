package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/testutil"
)

func newAuditEnv(t *testing.T) testEnv {
	t.Helper()
	dsn := testutil.NewTestDB(t, testutil.MigrationInitial, testutil.MigrationUserService, testutil.MigrationAdmin, testutil.MigrationAuditTrail)
	s, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return testEnv{store: s, pool: pool}
}

// Rows from other services land once per event_id, keep the time of the
// action and can be filtered by service next to user-service's own rows.
func TestRecordRemoteAudit_IdempotentAndFilterable(t *testing.T) {
	env := newAuditEnv(t)
	ctx := context.Background()
	admin := env.seedPlayer(t, "audit-admin")

	if err := env.store.LogAction(ctx, admin, "ban_issued", "player", uuid.NewString(), nil); err != nil {
		t.Fatalf("LogAction: %v", err)
	}
	occurred := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	entry := store.RemoteAuditEntry{
		EventID: uuid.New(), Service: "game-server", ActorID: admin,
		Action: "session_force_closed", TargetType: "session", TargetID: uuid.NewString(),
		Details: map[string]any{"reason": "stuck"}, OccurredAt: occurred,
	}
	inserted, err := env.store.RecordRemoteAudit(ctx, entry)
	if err != nil || !inserted {
		t.Fatalf("first RecordRemoteAudit: inserted=%v err=%v", inserted, err)
	}
	inserted, err = env.store.RecordRemoteAudit(ctx, entry)
	if err != nil || inserted {
		t.Fatalf("redelivered RecordRemoteAudit: inserted=%v err=%v, want a no-op", inserted, err)
	}

	svc := "game-server"
	logs, err := env.store.ListAuditLogs(ctx, store.AuditFilter{Service: &svc})
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	if len(logs) != 1 || logs[0].Service != "game-server" || logs[0].Action != "session_force_closed" || !logs[0].CreatedAt.Equal(occurred) {
		t.Fatalf("unexpected game-server rows: %+v", logs)
	}
	all, _ := env.store.ListAuditLogs(ctx, store.AuditFilter{})
	if len(all) != 2 {
		t.Fatalf("expected 2 rows in total, got %d", len(all))
	}
	for _, l := range all {
		if l.Action == "ban_issued" && l.Service != store.ServiceUserService {
			t.Fatalf("own rows must carry service user-service, got %q", l.Service)
		}
	}
}
