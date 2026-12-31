package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/recess/shared/testutil"
)

// TestRoleCanCountNotifications covers the one store query no other test
// runs.
func TestRoleCanCountNotifications(t *testing.T) {
	s, player := newTestStore(t)
	if _, err := s.CountNotifications(context.Background(), player, true, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("CountNotifications: %v", err)
	}
}

// TestRoleCannotTouchOtherTables checks notification-service's role reaches
// nothing but its own table.
func TestRoleCannotTouchOtherTables(t *testing.T) {
	_, roleDSN := newTestDB(t)
	testutil.AssertPermissionDenied(t, roleDSN,
		`SELECT 1 FROM players`,
		`SELECT 1 FROM direct_messages`,
		`SELECT 1 FROM player_sessions`,
		`SELECT 1 FROM users.friendships`,
		`SELECT 1 FROM ratings.ratings`,
		`SELECT 1 FROM admin.audit_logs`,
		`DELETE FROM notifications`,
		`TRUNCATE notifications`,
		`CREATE TABLE stray (id INT)`,
	)
}
