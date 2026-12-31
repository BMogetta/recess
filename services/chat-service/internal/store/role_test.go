package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/taskoutbox"
	"github.com/recess/shared/testutil"
)

// TestRoleRelaysTaskOutbox runs the task relay as chat-service's role: the
// claim, the mark and the prune touch task_outbox outside the store methods
// the other tests call.
func TestRoleRelaysTaskOutbox(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	recordDMRead(t, env, uuid.New(), "a:b")

	relayer, ok := env.store.(interface{ TaskOutbox() *taskoutbox.PG })
	if !ok {
		t.Fatal("store does not expose TaskOutbox")
	}
	outbox := relayer.TaskOutbox()
	n, err := outbox.RelayTasks(ctx, nil, 0, func(taskoutbox.Task) error { return nil })
	if err != nil || n != 1 {
		t.Fatalf("RelayTasks: n=%d err=%v, want 1 task", n, err)
	}
	if _, err := outbox.PruneTasks(ctx, 0); err != nil {
		t.Fatalf("PruneTasks: %v", err)
	}
	// The one store query no other test runs.
	if _, err := env.store.CountRoomMessages(ctx, uuid.New()); err != nil {
		t.Fatalf("CountRoomMessages: %v", err)
	}
}

// TestRoleCannotTouchOtherTables checks chat-service's role is refused
// outside its grants: other services' tables, and writes to tables it only
// reads.
func TestRoleCannotTouchOtherTables(t *testing.T) {
	env := newTestEnv(t)
	testutil.AssertPermissionDenied(t, env.roleDSN,
		`SELECT 1 FROM rooms`,
		`SELECT 1 FROM game_sessions`,
		`SELECT 1 FROM player_sessions`,
		`SELECT 1 FROM notifications`,
		`SELECT 1 FROM users.friendships`,
		`SELECT 1 FROM ratings.ratings`,
		`SELECT 1 FROM admin.audit_logs`,
		`UPDATE players SET username = 'x'`,
		`INSERT INTO room_players (room_id, player_id, seat) VALUES (gen_random_uuid(), gen_random_uuid(), 0)`,
		`DELETE FROM direct_messages`,
		`DELETE FROM room_messages`,
		`CREATE TABLE stray (id INT)`,
	)
}
