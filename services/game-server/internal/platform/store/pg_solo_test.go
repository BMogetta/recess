package store_test

import (
	"context"
	"testing"
	"time"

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

// Ranked rooms never appear in the open rooms list or its count.
func TestListWaitingRooms_ExcludesRankedRooms(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, err := s.CreatePlayer(ctx, "ranked-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	if _, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "tictactoe", OwnerID: owner.ID, MaxPlayers: 2,
		DefaultSettings: map[string]string{store.RankedRoomSetting: string(store.SessionModeRanked)},
	}); err != nil {
		t.Fatalf("CreateRoom ranked: %v", err)
	}
	casual, err := s.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "tictactoe", OwnerID: owner.ID, MaxPlayers: 2,
		DefaultSettings: map[string]string{store.RankedRoomSetting: string(store.SessionModeCasual)},
	})
	if err != nil {
		t.Fatalf("CreateRoom casual: %v", err)
	}

	rooms, err := s.ListWaitingRooms(ctx, 20, 0)
	if err != nil {
		t.Fatalf("ListWaitingRooms: %v", err)
	}
	if len(rooms) != 1 || rooms[0].ID != casual.ID {
		t.Fatalf("ListWaitingRooms = %+v, want only the casual room", rooms)
	}
	n, err := s.CountWaitingRooms(ctx)
	if err != nil || n != 1 {
		t.Fatalf("CountWaitingRooms = %d, %v, want 1", n, err)
	}
}

// Idle solo sessions: listed by last move, and finished only while still
// idle and unfinished.
func TestIdleSoloSessions(t *testing.T) {
	s, pool := newSoloTestStore(t)
	ctx := context.Background()
	// One room per session: a room holds at most one active session.
	age := func(id uuid.UUID, d time.Duration) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE game_sessions SET last_move_at = NOW() - $2::interval WHERE id = $1`, id, d.String()); err != nil {
			t.Fatalf("age session: %v", err)
		}
	}
	newSolo := func() store.GameSession {
		t.Helper()
		_, _, room := setupRoom(t, s)
		gs, err := s.CreateSoloGameSession(ctx, room.ID, "sologame", []byte(`{"data":{}}`))
		if err != nil {
			t.Fatalf("CreateSoloGameSession: %v", err)
		}
		return gs
	}

	idle := newSolo()
	age(idle.ID, 3*time.Hour)
	older := newSolo()
	age(older.ID, 5*time.Hour)
	recent := newSolo()
	_, _, tableRoom := setupRoom(t, s)
	table, err := s.CreateGameSession(ctx, tableRoom.ID, "tictactoe", []byte(`{"data":{}}`), nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	age(table.ID, 5*time.Hour)

	cutoff := time.Now().Add(-time.Hour)
	got, err := s.ListIdleSoloSessions(ctx, cutoff, 10)
	if err != nil {
		t.Fatalf("ListIdleSoloSessions: %v", err)
	}
	if len(got) != 2 || got[0].ID != older.ID || got[1].ID != idle.ID {
		t.Fatalf("ListIdleSoloSessions = %v, want [older idle]", sessionIDs(got))
	}
	if got, _ := s.ListIdleSoloSessions(ctx, cutoff, 1); len(got) != 1 || got[0].ID != older.ID {
		t.Errorf("limit 1 = %v, want [older]", sessionIDs(got))
	}

	// Neither a recent solo session nor an idle table session is finished.
	for _, id := range []uuid.UUID{recent.ID, table.ID} {
		if ok, err := s.FinishIdleSoloSession(ctx, id, cutoff); err != nil || ok {
			t.Errorf("FinishIdleSoloSession(%s) = %v, %v; want false", id, ok, err)
		}
	}
	// A move since the listing makes the run no longer idle.
	if err := s.TouchLastMoveAt(ctx, idle.ID); err != nil {
		t.Fatalf("TouchLastMoveAt: %v", err)
	}
	if ok, err := s.FinishIdleSoloSession(ctx, idle.ID, cutoff); err != nil || ok {
		t.Errorf("after a move = %v, %v; want false", ok, err)
	}
	// An idle run is finished once.
	if ok, err := s.FinishIdleSoloSession(ctx, older.ID, cutoff); err != nil || !ok {
		t.Fatalf("FinishIdleSoloSession(older) = %v, %v; want true", ok, err)
	}
	if ok, err := s.FinishIdleSoloSession(ctx, older.ID, cutoff); err != nil || ok {
		t.Errorf("second finish = %v, %v; want false", ok, err)
	}
	if got, _ := s.ListIdleSoloSessions(ctx, cutoff, 10); len(got) != 0 {
		t.Errorf("after finishing, listed %v, want none", sessionIDs(got))
	}
}

func sessionIDs(ss []store.GameSession) []uuid.UUID {
	ids := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		ids[i] = s.ID
	}
	return ids
}
