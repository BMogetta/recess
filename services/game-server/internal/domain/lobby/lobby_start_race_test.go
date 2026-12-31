package lobby_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

type startRacePG struct {
	svc  *lobby.Service
	st   *store.PGStore
	pool *pgxpool.Pool
}

func newStartRacePG(t *testing.T) startRacePG {
	t.Helper()
	if testing.Short() {
		t.Skip("requires docker")
	}
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	ctx := context.Background()
	// The store runs as game-server's database role, as in production.
	st, err := store.New(ctx, testutil.NewServiceDSN(t, dsn, testutil.RoleGame))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := lobby.New(st, newFakeRegistry(&stubGame{id: "duel", minPlayers: 2, maxPlayers: 2}))
	return startRacePG{svc: svc, st: st, pool: pool}
}

// seedRoom creates a waiting two-player room and returns it with its owner.
func (p startRacePG) seedRoom(t *testing.T) (roomID, ownerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	owner, err := p.st.CreatePlayer(ctx, "owner_"+uuid.NewString()[:8])
	if err != nil {
		t.Fatal(err)
	}
	guest, err := p.st.CreatePlayer(ctx, "guest_"+uuid.NewString()[:8])
	if err != nil {
		t.Fatal(err)
	}
	view, err := p.svc.CreateRoom(ctx, "duel", owner.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.JoinRoom(ctx, view.Room.Code, guest.ID); err != nil {
		t.Fatal(err)
	}
	return view.Room.ID, owner.ID
}

// finishAndReset ends the room's active session with a draw and puts the
// room back to waiting, as the last rematch vote does.
func (p startRacePG) finishAndReset(t *testing.T, gs store.GameSession) {
	t.Helper()
	ctx := context.Background()
	if err := p.st.FinishSession(ctx, gs.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.st.CreateGameResult(ctx, store.CreateGameResultParams{
		SessionID: gs.ID, GameID: gs.GameID, IsDraw: true, EndedBy: store.EndedByDraw,
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.st.UpdateRoomStatus(ctx, gs.RoomID, store.RoomStatusWaiting); err != nil {
		t.Fatal(err)
	}
}

func (p startRacePG) activeSessions(t *testing.T, roomID uuid.UUID) int {
	t.Helper()
	var n int
	if err := p.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM game_sessions WHERE room_id = $1 AND finished_at IS NULL AND deleted_at IS NULL`,
		roomID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// raceStarts runs every start at once behind a barrier and returns the
// sessions that started. Any error other than ErrGameAlreadyStarted fails
// the test.
func raceStarts(t *testing.T, starts ...func() (store.GameSession, error)) []store.GameSession {
	t.Helper()
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		started []store.GameSession
		errs    []error
		barrier = make(chan struct{})
	)
	for _, start := range starts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-barrier
			gs, err := start()
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				started = append(started, gs)
			case errors.Is(err, lobby.ErrGameAlreadyStarted):
			default:
				errs = append(errs, err)
			}
		}()
	}
	close(barrier)
	wg.Wait()
	for _, err := range errs {
		t.Errorf("unexpected start error: %v", err)
	}
	return started
}

// Many owner Starts of one room at once: exactly one session starts and
// every other request is told the game already started.
func TestStartGame_Concurrent_OneActiveSession(t *testing.T) {
	p := newStartRacePG(t)
	ctx := context.Background()

	const rounds, starters = 10, 8
	for i := 0; i < rounds; i++ {
		roomID, owner := p.seedRoom(t)
		starts := make([]func() (store.GameSession, error), starters)
		for j := range starts {
			starts[j] = func() (store.GameSession, error) {
				return p.svc.StartGame(ctx, roomID, owner, store.SessionModeCasual)
			}
		}
		started := raceStarts(t, starts...)
		if len(started) != 1 {
			t.Fatalf("round %d: %d starts succeeded, want 1", i, len(started))
		}
		if n := p.activeSessions(t, roomID); n != 1 {
			t.Fatalf("round %d: %d active sessions, want 1", i, n)
		}
	}
}

// The owner's Start and the rematch auto-start race for a room that just
// reset to waiting after a finished game, round after round: one of them
// starts the next session, the other gets ErrGameAlreadyStarted.
func TestStartGameAndRematch_Concurrent_OneActiveSession(t *testing.T) {
	p := newStartRacePG(t)
	ctx := context.Background()
	roomID, owner := p.seedRoom(t)
	gs, err := p.svc.StartGame(ctx, roomID, owner, store.SessionModeCasual)
	if err != nil {
		t.Fatal(err)
	}

	const rounds = 15
	for i := 0; i < rounds; i++ {
		p.finishAndReset(t, gs)
		started := raceStarts(t,
			func() (store.GameSession, error) {
				return p.svc.StartGame(ctx, roomID, owner, store.SessionModeCasual)
			},
			func() (store.GameSession, error) {
				return p.svc.StartRematch(ctx, roomID, store.SessionModeCasual)
			},
		)
		if len(started) != 1 {
			t.Fatalf("round %d: %d starts succeeded, want 1", i, len(started))
		}
		if n := p.activeSessions(t, roomID); n != 1 {
			t.Fatalf("round %d: %d active sessions, want 1", i, n)
		}
		gs = started[0]
	}
}
