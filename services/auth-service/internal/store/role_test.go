package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/testutil"
)

// TestRoleCanCheckBans covers the one store query no other test runs:
// auth-service reads users.bans, owned by user-service.
func TestRoleCanCheckBans(t *testing.T) {
	env := newTestEnv(t)
	banned, err := env.store.CheckActiveBan(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("CheckActiveBan: %v", err)
	}
	if banned {
		t.Error("unknown player reported as banned")
	}
}

// TestRoleCannotTouchOtherTables checks auth-service's role is refused
// outside its grants: other services' tables, and writes to tables it only
// reads.
func TestRoleCannotTouchOtherTables(t *testing.T) {
	env := newTestEnv(t)
	testutil.AssertPermissionDenied(t, env.roleDSN,
		`SELECT 1 FROM rooms`,
		`SELECT 1 FROM direct_messages`,
		`SELECT 1 FROM notifications`,
		`SELECT 1 FROM ratings.ratings`,
		`SELECT 1 FROM admin.audit_logs`,
		`SELECT 1 FROM users.friendships`,
		`UPDATE players SET role = 'owner'`,
		`DELETE FROM players`,
		`INSERT INTO allowed_emails (email) VALUES ('x@example.com')`,
		`UPDATE users.bans SET lifted_at = NOW()`,
		`TRUNCATE refresh_tokens`,
		`CREATE TABLE stray (id INT)`,
	)
}
