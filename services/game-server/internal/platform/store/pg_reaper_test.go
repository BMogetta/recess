package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

// A ranked room whose session never started (StartSession failed after
// CreateRankedRoom) must be reaped so its players are no longer "busy".
func TestCleanupOrphanRooms_ReapsRankedRoomWithoutSession(t *testing.T) {
	dsn := testutil.NewTestDB(t,
		testutil.MigrationInitial,
		testutil.MigrationUserService,
		testutil.MigrationRating,
		testutil.MigrationBotProfile,
		testutil.MigrationCoopResults,
	)
	ctx := context.Background()
	s, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	backdate := func(roomID uuid.UUID) {
		t.Helper()
		if _, err := pool.Exec(ctx,
			`UPDATE rooms SET created_at = NOW() - $2::interval, updated_at = NOW() - $2::interval WHERE id = $1`,
			roomID, store.RankedRoomStartGrace+time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	rankedRoom := func() (store.Room, store.Player) {
		t.Helper()
		owner, _, room := setupRoom(t, s)
		if err := s.SetRoomSetting(ctx, room.ID, "session_mode", string(store.SessionModeRanked)); err != nil {
			t.Fatal(err)
		}
		return room, owner
	}

	orphan, orphanOwner := rankedRoom()
	backdate(orphan.ID)

	started, _ := rankedRoom()
	createSession(t, s, started.ID)
	backdate(started.ID)

	fresh, _ := rankedRoom()

	_, _, casual := setupRoom(t, s)
	backdate(casual.ID)

	// Targeted cleanup only touches the given players' rooms.
	other, otherOwner := rankedRoom()
	backdate(other.ID)
	n, err := s.DeleteUnstartedRankedRooms(ctx, []uuid.UUID{otherOwner.ID}, time.Minute)
	if err != nil {
		t.Fatalf("DeleteUnstartedRankedRooms: %v", err)
	}
	if n != 1 {
		t.Errorf("DeleteUnstartedRankedRooms deleted %d rooms, want 1", n)
	}
	if _, err := s.GetRoom(ctx, orphan.ID); err != nil {
		t.Errorf("targeted cleanup removed another player's room: %v", err)
	}

	if _, err := s.CleanupOrphanRooms(ctx, time.Hour, time.Hour); err != nil {
		t.Fatalf("CleanupOrphanRooms: %v", err)
	}

	if _, err := s.GetRoom(ctx, orphan.ID); err == nil {
		t.Error("ranked room without a session was not reaped")
	}
	busy, err := s.IsPlayerInActiveRoom(ctx, orphanOwner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if busy {
		t.Error("player of the reaped ranked room is still busy")
	}
	for name, id := range map[string]uuid.UUID{"started": started.ID, "fresh": fresh.ID, "casual": casual.ID} {
		if _, err := s.GetRoom(ctx, id); err != nil {
			t.Errorf("%s room was reaped: %v", name, err)
		}
	}

	// CancelUnstartedRankedRoom deletes a fresh unstarted ranked room at
	// once, answers false on a repeat, and never touches a started or a
	// casual room.
	cancelled, err := s.CancelUnstartedRankedRoom(ctx, fresh.ID)
	if err != nil {
		t.Fatalf("CancelUnstartedRankedRoom: %v", err)
	}
	if !cancelled {
		t.Error("fresh unstarted ranked room was not cancelled")
	}
	if _, err := s.GetRoom(ctx, fresh.ID); err == nil {
		t.Error("cancelled room still exists")
	}
	for name, id := range map[string]uuid.UUID{"repeat": fresh.ID, "started": started.ID, "casual": casual.ID} {
		cancelled, err := s.CancelUnstartedRankedRoom(ctx, id)
		if err != nil {
			t.Fatalf("CancelUnstartedRankedRoom %s: %v", name, err)
		}
		if cancelled {
			t.Errorf("%s room: cancelled = true, want false", name)
		}
	}
	for name, id := range map[string]uuid.UUID{"started": started.ID, "casual": casual.ID} {
		if _, err := s.GetRoom(ctx, id); err != nil {
			t.Errorf("%s room was cancelled: %v", name, err)
		}
	}
}
