package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/platform/store"
)

// newSoloTestStore is newTestStore (game-server's role) plus a superuser
// pool, to write rows the store never would.
func newSoloTestStore(t *testing.T) (store.Store, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	dsn, roleDSN := newRoleDB(t)
	s, err := store.New(ctx, roleDSN)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(s.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	return s, pool
}

func TestCreateSoloGameSession(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, err := s.CreatePlayer(ctx, "solo-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	room, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "sologame", OwnerID: owner.ID, MaxPlayers: 1,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if err := s.AddPlayerToRoom(ctx, room.ID, owner.ID, 0); err != nil {
		t.Fatalf("AddPlayerToRoom: %v", err)
	}

	gs, err := s.CreateSoloGameSession(ctx, room.ID, "sologame", []byte(`{"data":{}}`))
	if err != nil {
		t.Fatalf("CreateSoloGameSession: %v", err)
	}
	if !gs.Solo || gs.Mode != store.SessionModeCasual || gs.TurnTimeoutSecs != nil {
		t.Fatalf("created session solo=%v mode=%s timeout=%v, want solo casual without timeout", gs.Solo, gs.Mode, gs.TurnTimeoutSecs)
	}

	got, err := s.GetGameSession(ctx, gs.ID)
	if err != nil {
		t.Fatalf("GetGameSession: %v", err)
	}
	if !got.Solo {
		t.Error("GetGameSession lost solo")
	}
	if active, err := s.GetActiveSessionByRoom(ctx, room.ID); err != nil || !active.Solo {
		t.Errorf("GetActiveSessionByRoom solo=%v err=%v, want solo", active.Solo, err)
	}
	sessions, err := s.ListActiveSessions(ctx, owner.ID)
	if err != nil || len(sessions) != 1 || !sessions[0].Solo {
		t.Errorf("ListActiveSessions = %+v, %v, want the solo session", sessions, err)
	}
	// Listed for the startup timer net: it has a ready timer to re-arm.
	timed, err := s.ListSessionsNeedingTimer(ctx)
	if err != nil || len(timed) != 1 || timed[0].ID != gs.ID {
		t.Errorf("ListSessionsNeedingTimer = %+v, %v, want the solo session", timed, err)
	}

	// A table session stays solo = false.
	_, guest, table := setupRoom(t, s)
	_ = guest
	ts, err := s.CreateGameSession(ctx, table.ID, "tictactoe", []byte(`{"data":{}}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	if ts.Solo {
		t.Error("a table session is solo")
	}
}

// The database refuses a session that is both solo and ranked, whatever the
// writer.
func TestSoloSessionCannotBeRanked(t *testing.T) {
	s, pool := newSoloTestStore(t)
	ctx := context.Background()
	owner, guest, room := setupRoom(t, s)
	_, _ = owner, guest

	gs, err := s.CreateSoloGameSession(ctx, room.ID, "sologame", []byte(`{"data":{}}`))
	if err != nil {
		t.Fatalf("CreateSoloGameSession: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE game_sessions SET mode = 'ranked' WHERE id = $1`, gs.ID); err == nil {
		t.Fatal("a solo session was made ranked")
	}
	// Another room: a room has at most one active session.
	_, _, rankedRoom := setupRoom(t, s)
	ranked, err := s.CreateGameSession(ctx, rankedRoom.ID, "tictactoe", []byte(`{"data":{}}`), nil, store.SessionModeRanked)
	if err != nil {
		t.Fatalf("CreateGameSession ranked: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE game_sessions SET solo = TRUE WHERE id = $1`, ranked.ID); err == nil {
		t.Fatal("a ranked session was made solo")
	}
}

// Solo rooms (one seat) never appear in the open rooms list or its count.
func TestListWaitingRooms_ExcludesSoloRooms(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, err := s.CreatePlayer(ctx, "solo-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	if _, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "sologame", OwnerID: owner.ID, MaxPlayers: 1,
	}); err != nil {
		t.Fatalf("CreateRoom solo: %v", err)
	}
	table, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "sologame", OwnerID: owner.ID, MaxPlayers: 3,
	})
	if err != nil {
		t.Fatalf("CreateRoom table: %v", err)
	}

	rooms, err := s.ListWaitingRooms(ctx, 20, 0)
	if err != nil {
		t.Fatalf("ListWaitingRooms: %v", err)
	}
	if len(rooms) != 1 || rooms[0].ID != table.ID {
		t.Fatalf("ListWaitingRooms = %+v, want only the table", rooms)
	}
	n, err := s.CountWaitingRooms(ctx)
	if err != nil || n != 1 {
		t.Fatalf("CountWaitingRooms = %d, %v, want 1", n, err)
	}
}
