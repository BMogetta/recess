package store_test

import (
	"testing"

	"github.com/recess/shared/testutil"
)

// TestRoleCannotTouchOtherTables checks rating-service's role is refused
// outside its grants: other services' tables, writes to players, and
// rewriting rating history.
func TestRoleCannotTouchOtherTables(t *testing.T) {
	env := newTestEnv(t)
	testutil.AssertPermissionDenied(t, env.roleDSN,
		`SELECT 1 FROM game_sessions`,
		`SELECT 1 FROM player_sessions`,
		`SELECT 1 FROM direct_messages`,
		`SELECT 1 FROM users.bans`,
		`SELECT 1 FROM admin.audit_logs`,
		`UPDATE players SET username = 'x'`,
		`INSERT INTO players (username) VALUES ('x')`,
		`UPDATE ratings.rating_history SET delta = 0`,
		`DELETE FROM ratings.rating_history`,
		`DELETE FROM ratings.ratings`,
		`CREATE TABLE ratings.stray (id INT)`,
	)
}
