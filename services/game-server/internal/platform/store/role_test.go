package store_test

import (
	"context"
	"testing"

	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

// TestRoleRunsUncoveredQueries covers the store queries no other test runs
// as game-server's role: the task outbox prune.
func TestRoleRunsUncoveredQueries(t *testing.T) {
	_, roleDSN := newRoleDB(t)
	ctx := context.Background()
	s, err := store.New(ctx, roleDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	if _, err := s.TaskOutbox().PruneTasks(ctx, 0); err != nil {
		t.Fatalf("PruneTasks: %v", err)
	}
}

// TestRoleCannotTouchOtherTables checks game-server's role is refused
// outside its grants: other services' tables and schemas, and writes to
// tables it only reads or appends to.
func TestRoleCannotTouchOtherTables(t *testing.T) {
	_, roleDSN := newRoleDB(t)
	testutil.AssertPermissionDenied(t, roleDSN,
		`SELECT 1 FROM player_sessions`,
		`SELECT 1 FROM refresh_tokens`,
		`SELECT 1 FROM allowed_emails`,
		`SELECT 1 FROM oauth_identities`,
		`SELECT 1 FROM player_settings`,
		`SELECT 1 FROM direct_messages`,
		`SELECT 1 FROM room_messages`,
		`SELECT 1 FROM notifications`,
		`SELECT 1 FROM users.bans`,
		`SELECT 1 FROM ratings.ratings`,
		`SELECT 1 FROM admin.audit_logs`,
		`UPDATE game_configs SET default_timeout_secs = 1`,
		`UPDATE players SET deleted_at = NOW()`,
		`DELETE FROM players`,
		`DELETE FROM game_results`,
		`UPDATE moves SET payload = '{}'`,
		`CREATE TABLE stray (id INT)`,
	)
}
