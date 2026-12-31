package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

// A room holds one active session: a second one is refused as
// ErrActiveSessionExists, and a finished or deleted session frees the room.
func TestCreateGameSession_OneActivePerRoom(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	_, _, room := setupRoom(t, s)
	other := func() error {
		_, err := s.CreateGameSession(ctx, room.ID, "tictactoe", []byte(`{}`), nil, store.SessionModeCasual)
		return err
	}

	first := createSession(t, s, room.ID)
	if err := other(); !errors.Is(err, store.ErrActiveSessionExists) {
		t.Fatalf("second active session: err = %v, want ErrActiveSessionExists", err)
	}

	if err := s.FinishSession(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	second := createSession(t, s, room.ID)
	if err := s.SoftDeleteSession(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	createSession(t, s, room.ID)

	// Other rooms are not affected.
	_, _, room2 := setupRoom(t, s)
	createSession(t, s, room2.ID)
}

// Migration 033 keeps the newest active session of a room, soft-deletes the
// older active ones, leaves finished sessions alone, then adds the index.
func TestMigrationOneActiveSession_DedupesExistingSessions(t *testing.T) {
	ctx := context.Background()
	var before []testutil.Migration
	for _, m := range testutil.AllMigrations(t) {
		if m >= testutil.MigrationOneActiveSession {
			break
		}
		before = append(before, m)
	}
	dsn := testutil.NewTestDB(t, before...)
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

	_, _, room := setupRoom(t, s)
	_, _, single := setupRoom(t, s)
	// insert writes a session row directly, started offsetSecs from now, as
	// the store could before the index existed.
	insert := func(roomID uuid.UUID, offsetSecs int, finished bool) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := pool.QueryRow(ctx,
			`INSERT INTO game_sessions (room_id, game_id, started_at, finished_at)
			 VALUES ($1, 'tictactoe', NOW() + make_interval(secs => $2),
			         CASE WHEN $3 THEN NOW() END)
			 RETURNING id`,
			roomID, offsetSecs, finished).Scan(&id); err != nil {
			t.Fatalf("insert session: %v", err)
		}
		return id
	}
	// Inserted out of start order, so the newest is not the last row.
	older := []uuid.UUID{insert(room.ID, 0, false), insert(room.ID, -10, false)}
	newest := insert(room.ID, 5, false)
	older = append(older, insert(room.ID, 1, false))
	finished := insert(room.ID, 10, true)
	alone := insert(single.ID, 0, false)

	testutil.ApplyMigration(t, dsn, testutil.MigrationOneActiveSession)

	deleted := func(id uuid.UUID) bool {
		t.Helper()
		var d bool
		if err := pool.QueryRow(ctx,
			`SELECT deleted_at IS NOT NULL FROM game_sessions WHERE id = $1`, id).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, id := range older {
		if !deleted(id) {
			t.Errorf("older active session %s was kept", id)
		}
	}
	for name, id := range map[string]uuid.UUID{"newest": newest, "finished": finished, "other room": alone} {
		if deleted(id) {
			t.Errorf("%s session %s was deleted", name, id)
		}
	}
	if _, err := s.CreateGameSession(ctx, room.ID, "tictactoe", []byte(`{}`), nil, store.SessionModeCasual); !errors.Is(err, store.ErrActiveSessionExists) {
		t.Fatalf("after the migration: err = %v, want ErrActiveSessionExists", err)
	}
}
