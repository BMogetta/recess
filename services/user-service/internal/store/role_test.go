package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/recess/shared/testutil"
)

// TestRoleCanPruneOutbox covers the one store query no other test runs.
func TestRoleCanPruneOutbox(t *testing.T) {
	env := newTestEnv(t)
	pruner, ok := env.store.(interface {
		PruneOutboxTasks(context.Context, time.Duration) (int, error)
	})
	if !ok {
		t.Fatal("store does not expose PruneOutboxTasks")
	}
	if _, err := pruner.PruneOutboxTasks(context.Background(), time.Hour); err != nil {
		t.Fatalf("PruneOutboxTasks: %v", err)
	}
}

// TestRoleCannotTouchOtherTables checks user-service's role is refused
// outside its grants: other services' tables, and writes to tables it only
// reads or updates.
func TestRoleCannotTouchOtherTables(t *testing.T) {
	env := newTestEnv(t)
	testutil.AssertPermissionDenied(t, env.roleDSN,
		`SELECT 1 FROM rooms`,
		`SELECT 1 FROM game_sessions`,
		`SELECT 1 FROM direct_messages`,
		`SELECT 1 FROM notifications`,
		`SELECT 1 FROM refresh_tokens`,
		`UPDATE oauth_identities SET email = email`,
		`SELECT 1 FROM ratings.ratings`,
		`INSERT INTO players (username) VALUES ('x')`,
		`DELETE FROM players`,
		`DELETE FROM player_sessions`,
		`DELETE FROM users.bans`,
		`DELETE FROM admin.audit_logs`,
		`CREATE TABLE users.stray (id INT)`,
	)
}
