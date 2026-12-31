package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

func TestAddPlayerToRoomNextSeat(t *testing.T) {
	dsn := testutil.NewTestDB(t,
		testutil.MigrationInitial,
		testutil.MigrationUserService,
		testutil.MigrationRating,
		testutil.MigrationBotProfile,
		testutil.MigrationCoopResults,
		testutil.Migration("012_room_players_unique_seat.up.sql"),
	)
	ctx := context.Background()
	s, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	owner, guest, room := setupRoom(t, s) // seats 0 and 1, max 2
	extra, _ := s.CreatePlayer(ctx, "extra-"+uuid.NewString()[:8])

	if _, err := s.AddPlayerToRoomNextSeat(ctx, room.ID, extra.ID); !errors.Is(err, store.ErrSeatRoomFull) {
		t.Errorf("full room: want ErrSeatRoomFull, got %v", err)
	}
	if _, err := s.AddPlayerToRoomNextSeat(ctx, room.ID, guest.ID); !errors.Is(err, store.ErrSeatAlreadyInRoom) {
		t.Errorf("member: want ErrSeatAlreadyInRoom, got %v", err)
	}
	if _, err := s.AddPlayerToRoomNextSeat(ctx, uuid.New(), extra.ID); !errors.Is(err, store.ErrSeatRoomNotFound) {
		t.Errorf("missing room: want ErrSeatRoomNotFound, got %v", err)
	}

	if err := s.RemovePlayerFromRoom(ctx, room.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	seat, err := s.AddPlayerToRoomNextSeat(ctx, room.ID, extra.ID)
	if err != nil {
		t.Fatalf("join after leave: %v", err)
	}
	if seat != 0 {
		t.Errorf("join after leave: seat %d, want freed seat 0", seat)
	}

	if err := s.UpdateRoomStatus(ctx, room.ID, store.RoomStatusInProgress); err != nil {
		t.Fatal(err)
	}
	if err := s.RemovePlayerFromRoom(ctx, room.ID, extra.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPlayerToRoomNextSeat(ctx, room.ID, owner.ID); !errors.Is(err, store.ErrSeatRoomNotWaiting) {
		t.Errorf("started room: want ErrSeatRoomNotWaiting, got %v", err)
	}
}

// Add-bot creates the bot row and seats it in one transaction. A seat insert
// that fails (the room filled) must roll the bot row back with it (#459).
func TestCreateBotPlayer_RolledBackWithSeatTx(t *testing.T) {
	dsn := testutil.NewTestDB(t,
		testutil.MigrationInitial,
		testutil.MigrationUserService,
		testutil.MigrationRating,
		testutil.MigrationBotProfile,
		testutil.MigrationCoopResults,
		testutil.Migration("012_room_players_unique_seat.up.sql"),
	)
	ctx := context.Background()
	s, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	_, _, room := setupRoom(t, s) // seats 0 and 1, max 2
	username := "bot:easy:" + uuid.NewString()[:8]

	err = s.WithTx(ctx, func(tx store.Store) error {
		p, err := tx.CreateBotPlayer(ctx, username, "easy")
		if err != nil {
			return err
		}
		_, err = tx.AddPlayerToRoomNextSeat(ctx, room.ID, p.ID)
		return err
	})
	if !errors.Is(err, store.ErrSeatRoomFull) {
		t.Fatalf("want ErrSeatRoomFull, got %v", err)
	}
	p, err := s.GetPlayerByUsername(ctx, username)
	if err == nil {
		t.Errorf("bot row %s survived the rolled back seat transaction", p.ID)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("look up bot row: %v", err)
	}
}

// Migration 012 must succeed on a database that already has duplicate
// seats, renumbering only the affected rooms.
func TestMigration012_RenumbersDuplicateSeats(t *testing.T) {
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

	_, _, broken := setupRoom(t, s)
	third, _ := s.CreatePlayer(ctx, "third-"+uuid.NewString()[:8])
	// Pre-fix join after a leave: seat 1 handed out twice.
	if err := s.AddPlayerToRoom(ctx, broken.ID, third.ID, 1); err != nil {
		t.Fatal(err)
	}
	_, _, clean := setupRoom(t, s)

	_, file, _, _ := runtime.Caller(0)
	sql, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..",
		"shared", "db", "migrations", "012_room_players_unique_seat.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("migration 012: %v", err)
	}

	for name, roomID := range map[string]uuid.UUID{"broken": broken.ID, "clean": clean.ID} {
		players, err := s.ListRoomPlayers(ctx, roomID)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range players {
			if p.Seat != i {
				t.Errorf("%s room: seats not 0..n-1 after migration: %+v", name, players)
				break
			}
		}
	}
}
