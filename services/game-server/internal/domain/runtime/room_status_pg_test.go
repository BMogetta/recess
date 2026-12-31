package runtime_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// failRoomFinish installs a trigger that rejects moving one room to
// finished, so the room status update fails inside Postgres. Each test has
// its own database, so the trigger needs no cleanup.
func failRoomFinish(t *testing.T, rt pgRuntime, roomID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`CREATE OR REPLACE FUNCTION test_reject_room_finish() RETURNS trigger AS $$
		BEGIN
			IF NEW.status = 'finished' AND NEW.id::text = TG_ARGV[0] THEN
				RAISE EXCEPTION 'room finish rejected by test';
			END IF;
			RETURN NEW;
		END $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER test_reject_room_finish BEFORE UPDATE ON rooms
			FOR EACH ROW EXECUTE FUNCTION test_reject_room_finish('` + roomID.String() + `')`,
	}
	for _, s := range stmts {
		if _, err := rt.pool.Exec(ctx, s); err != nil {
			t.Fatalf("install trigger: %v", err)
		}
	}
}

// TestApplyMove_RoomStatusFailureKeepsFinish makes the room status update
// fail on the winning move. A failed statement aborts a Postgres transaction,
// so it must not run inside the move's: the move and the finish commit, and
// only the room status stays stale.
func TestApplyMove_RoomStatusFailureKeepsFinish(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	gs, p1, _ := seedPGSession(t, rt.st)
	failRoomFinish(t, rt, gs.RoomID)

	res, err := rt.svc.ApplyMove(ctx, gs.ID, p1, map[string]any{})
	if err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	if !res.IsOver || res.Session.FinishedAt == nil {
		t.Fatalf("expected a finished session, got over=%v finished_at=%v", res.IsOver, res.Session.FinishedAt)
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM moves WHERE session_id = $1`, gs.ID); n != 1 {
		t.Errorf("expected 1 recorded move, got %d", n)
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, gs.ID); n != 1 {
		t.Errorf("expected 1 game_results row, got %d", n)
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM event_outbox WHERE payload->>'session_id' = $1`, gs.ID.String()); n != 1 {
		t.Errorf("expected 1 outbox event, got %d", n)
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM rooms WHERE id = $1 AND status = 'finished'`, gs.RoomID); n != 0 {
		t.Errorf("expected the room status update to have failed, room is finished")
	}
}
