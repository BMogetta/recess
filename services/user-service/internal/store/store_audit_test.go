package store_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/testutil"
)

func newAuditEnv(t *testing.T) testEnv {
	t.Helper()
	dsn := testutil.NewTestDB(t, testutil.MigrationInitial, testutil.MigrationUserService, testutil.MigrationAdmin, testutil.MigrationAuditTrail, testutil.MigrationDMReadWindows, testutil.MigrationAuditLogReason)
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

	if err := env.store.LogAction(ctx, store.AuditEntry{ActorID: admin, Action: "ban_issued", TargetType: "player", TargetID: uuid.NewString()}); err != nil {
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

// Every page of one owner DM access carries the same event_id: the pages
// fold into one row spanning first to last page, in any arrival order.
func TestRecordRemoteAudit_DMReadPagesFoldIntoOneRow(t *testing.T) {
	env := newAuditEnv(t)
	ctx := context.Background()
	owner := env.seedPlayer(t, "audit-owner")
	other := env.seedPlayer(t, "audit-other")
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	conv := uuid.NewString() + ":" + uuid.NewString()
	eventID := uuid.New()
	page := func(actor uuid.UUID, at time.Time) store.RemoteAuditEntry {
		return store.RemoteAuditEntry{
			EventID: eventID, Service: "chat-service", ActorID: actor,
			Action: "dm_read", TargetType: "dm_conversation", TargetID: conv,
			OccurredAt: at,
		}
	}
	record := func(e store.RemoteAuditEntry, wantChanged bool) {
		t.Helper()
		changed, err := env.store.RecordRemoteAudit(ctx, e)
		if err != nil || changed != wantChanged {
			t.Fatalf("RecordRemoteAudit(%v): changed=%v err=%v, want changed=%v", e.OccurredAt, changed, err, wantChanged)
		}
	}
	row := func() store.AuditLog {
		t.Helper()
		action := "dm_read"
		logs, err := env.store.ListAuditLogs(ctx, store.AuditFilter{Action: &action})
		if err != nil {
			t.Fatal(err)
		}
		if len(logs) != 1 {
			t.Fatalf("want exactly one dm_read row, got %d", len(logs))
		}
		return logs[0]
	}

	record(page(owner, base), true)
	if r := row(); !r.CreatedAt.Equal(base) || r.LastPageReadAt != nil {
		t.Fatalf("first page: %+v, want created_at=%v and no last page", r, base)
	}
	record(page(owner, base), false) // redelivery

	record(page(owner, base.Add(4*time.Minute)), true)
	if r := row(); !r.CreatedAt.Equal(base) || r.LastPageReadAt == nil || !r.LastPageReadAt.Equal(base.Add(4*time.Minute)) {
		t.Fatalf("later page: %+v, want last page at +4m", r)
	}
	record(page(owner, base.Add(2*time.Minute)), false) // inside the range

	// An earlier page relayed late moves created_at back.
	record(page(owner, base.Add(-time.Minute)), true)
	if r := row(); !r.CreatedAt.Equal(base.Add(-time.Minute)) || !r.LastPageReadAt.Equal(base.Add(4*time.Minute)) {
		t.Fatalf("late earlier page: %+v", r)
	}

	// The same event_id from another actor cannot rewrite the row.
	record(page(other, base.Add(9*time.Minute)), false)
	if r := row(); r.ActorID != owner || !r.LastPageReadAt.Equal(base.Add(4*time.Minute)) {
		t.Fatalf("foreign actor changed the row: %+v", r)
	}
	// Nor can another service.
	foreign := page(owner, base.Add(9*time.Minute))
	foreign.Service = "game-server"
	record(foreign, false)
	if r := row(); r.Service != "chat-service" || !r.LastPageReadAt.Equal(base.Add(4*time.Minute)) {
		t.Fatalf("foreign service changed the row: %+v", r)
	}
}

// An admin write and its audit row commit together: a refused write leaves no
// row, an accepted one leaves exactly one with the reason, findable by actor,
// target and action.
func TestAdminWrites_AuditInSameTransaction(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	owner := env.seedPlayerWithRole(t, "audit-owner", store.RoleOwner)
	manager := env.seedPlayerWithRole(t, "audit-manager", store.RoleManager)
	target := env.seedPlayer(t, "audit-target")

	entry := func(actor uuid.UUID, action, targetType, targetID, reason string) store.AuditEntry {
		return store.AuditEntry{ActorID: actor, Action: action, TargetType: targetType, TargetID: targetID, Reason: reason}
	}

	// Refused: a manager cannot ban the owner.
	if _, err := env.store.IssueBan(ctx, store.IssueBanParams{PlayerID: owner, BannedBy: manager},
		entry(manager, "ban_issued", "player", owner.String(), "nope")); err == nil {
		t.Fatal("expected the ban on an owner to be refused")
	}
	reason := "cheating"
	ban, err := env.store.IssueBan(ctx, store.IssueBanParams{PlayerID: target, BannedBy: manager, Reason: &reason},
		entry(manager, "ban_issued", "player", target.String(), reason))
	if err != nil {
		t.Fatalf("IssueBan: %v", err)
	}
	if err := env.store.LiftBan(ctx, ban.ID, owner, entry(owner, "ban_lifted", "ban", ban.ID.String(), "appeal")); err != nil {
		t.Fatalf("LiftBan: %v", err)
	}
	// Already lifted: no second row.
	if err := env.store.LiftBan(ctx, ban.ID, owner, entry(owner, "ban_lifted", "ban", ban.ID.String(), "again")); err == nil {
		t.Fatal("expected a second lift to fail")
	}
	if _, err := env.store.SetPlayerRole(ctx, target, store.RoleManager, entry(owner, "role_changed", "player", target.String(), "helper")); err != nil {
		t.Fatalf("SetPlayerRole: %v", err)
	}

	list := func(f store.AuditFilter) []store.AuditLog {
		t.Helper()
		logs, err := env.store.ListAuditLogs(ctx, f)
		if err != nil {
			t.Fatalf("ListAuditLogs: %v", err)
		}
		return logs
	}
	if all := list(store.AuditFilter{}); len(all) != 3 {
		t.Fatalf("expected 3 rows (ban, lift, role), got %d: %+v", len(all), all)
	}
	tid := target.String()
	if byTarget := list(store.AuditFilter{TargetID: &tid}); len(byTarget) != 2 {
		t.Fatalf("target filter: expected 2 rows, got %d", len(byTarget))
	}

	details := func(l store.AuditLog) map[string]any {
		var d map[string]any
		_ = json.Unmarshal(l.Details, &d)
		return d
	}
	banAction := "ban_issued"
	got := list(store.AuditFilter{ActorID: &manager, Action: &banAction})
	if len(got) != 1 || got[0].Reason == nil || *got[0].Reason != "cheating" || details(got[0])["ban_id"] != ban.ID.String() {
		t.Fatalf("actor+action filter: %+v", got)
	}
	roleAction := "role_changed"
	got = list(store.AuditFilter{ActorID: &owner, Action: &roleAction})
	if len(got) != 1 || *got[0].Reason != "helper" || details(got[0])["old_role"] != "player" {
		t.Fatalf("role row: %+v", got)
	}
}
