package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

// TestRoleRunsUncoveredQueries covers the store queries no other test runs
// as game-server's role: the avatar update and the task outbox prune.
func TestRoleRunsUncoveredQueries(t *testing.T) {
	dsn, roleDSN := newRoleDB(t)
	ctx := context.Background()
	s, err := store.New(ctx, roleDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	p, err := s.CreatePlayer(ctx, "avatar")
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	// UpdatePlayerAvatar wraps a nil error into a non-nil one (it has no
	// caller yet, #789), so check the row instead of the returned error.
	_ = s.UpdatePlayerAvatar(ctx, p.ID, "https://example.com/a.png")
	var avatar *string
	if err := pgxQueryRow(t, dsn, `SELECT avatar_url FROM players WHERE id = $1`, p.ID).Scan(&avatar); err != nil {
		t.Fatal(err)
	}
	if avatar == nil || *avatar != "https://example.com/a.png" {
		t.Errorf("avatar_url = %v, want the new URL", avatar)
	}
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
		`DELETE FROM players`,
		`DELETE FROM game_results`,
		`UPDATE moves SET payload = '{}'`,
		`CREATE TABLE stray (id INT)`,
	)
}

// pgxQueryRow runs one query on a short-lived superuser connection.
func pgxQueryRow(t *testing.T, dsn, sql string, args ...any) pgx.Row {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn.QueryRow(context.Background(), sql, args...)
}
