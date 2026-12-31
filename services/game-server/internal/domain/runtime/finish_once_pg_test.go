package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	sharedtestutil "github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
)

// endsOnMoveGame finishes the game on the first move, won by the mover.
type endsOnMoveGame struct{}

func (endsOnMoveGame) ID() string      { return "tictactoe" }
func (endsOnMoveGame) Name() string    { return "EndsOnMove" }
func (endsOnMoveGame) MinPlayers() int { return 2 }
func (endsOnMoveGame) MaxPlayers() int { return 2 }
func (endsOnMoveGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (endsOnMoveGame) ValidateMove(engine.GameState, engine.Move) error { return nil }
func (endsOnMoveGame) ApplyMove(s engine.GameState, m engine.Move) (engine.GameState, error) {
	s.Data = map[string]any{"winner": string(m.PlayerID)}
	return s, nil
}
func (endsOnMoveGame) IsOver(s engine.GameState) (bool, engine.Result) {
	w, ok := s.Data["winner"].(string)
	if !ok {
		return false, engine.Result{}
	}
	id := engine.PlayerID(w)
	return true, engine.Result{Status: engine.ResultWin, WinnerID: &id}
}

type pgRuntime struct {
	svc  *runtime.Service
	st   *store.PGStore
	pool *pgxpool.Pool
	rdb  *redis.Client
	mr   *miniredis.Miniredis
}

func newPGRuntime(t *testing.T) pgRuntime {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a Postgres container")
	}
	dsn := sharedtestutil.NewTestDB(t,
		sharedtestutil.MigrationInitial,
		sharedtestutil.MigrationUserService,
		sharedtestutil.MigrationRating,
		sharedtestutil.MigrationBotProfile,
		sharedtestutil.MigrationCoopResults,
		sharedtestutil.MigrationEventOutbox,
		sharedtestutil.MigrationWithdrawals,
		sharedtestutil.MigrationSimultaneousCommits,
		sharedtestutil.MigrationSoloSessions,
		sharedtestutil.MigrationResultsLoser,
		// Without UNIQUE (session_id) on game_results, so the test proves the
		// code-level guard in FinishSession on its own.
	)
	ctx := context.Background()
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	rdb, mr := sharedtestutil.NewTestRedis(t)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := runtime.New(st, &fakeRegistry{game: endsOnMoveGame{}}, nil, rdb, log)
	return pgRuntime{svc: svc, st: st, pool: pool, rdb: rdb, mr: mr}
}

// seedPGSession creates two players in a room and an active session whose
// first player is on the move.
func seedPGSession(t *testing.T, st *store.PGStore) (store.GameSession, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	p1, err := st.CreatePlayer(ctx, "p1_"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	p2, err := st.CreatePlayer(ctx, "p2_"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	room, err := st.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if err := st.AddPlayerToRoom(ctx, room.ID, p1.ID, 0); err != nil {
		t.Fatalf("AddPlayerToRoom: %v", err)
	}
	if err := st.AddPlayerToRoom(ctx, room.ID, p2.ID, 1); err != nil {
		t.Fatalf("AddPlayerToRoom: %v", err)
	}
	state, _ := json.Marshal(engine.GameState{
		CurrentPlayerID: engine.PlayerID(p1.ID.String()),
		Data:            map[string]any{},
	})
	gs, err := st.CreateGameSession(ctx, room.ID, "tictactoe", state, nil, store.SessionModeRanked)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	return gs, p1.ID, p2.ID
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

// raceFinish runs every fn at once behind a start barrier and returns how
// many of them reported success.
func raceFinish(fns ...func() error) int {
	var (
		wg    sync.WaitGroup
		start = make(chan struct{})
		mu    sync.Mutex
		ok    int
	)
	for _, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if fn() == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	return ok
}

// TestFinishOnce_ConcurrentFinishPaths races finish paths against each other
// on real Postgres. Exactly one may win: one game_results row and one
// game.session.finished event per session.
func TestFinishOnce_ConcurrentFinishPaths(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()

	const rounds = 10
	for i := 0; i < rounds; i++ {
		gs, p1, p2 := seedPGSession(t, rt.st)

		var fns []func() error
		if i%2 == 0 {
			// Both players surrender at once, twice each (double click).
			for _, p := range []uuid.UUID{p1, p2, p1, p2} {
				fns = append(fns, func() error { _, err := rt.svc.Surrender(ctx, gs.ID, p); return err })
			}
		} else {
			// The player on the move wins while the opponent surrenders.
			fns = append(fns,
				func() error { _, err := rt.svc.ApplyMove(ctx, gs.ID, p1, map[string]any{}); return err },
				func() error { _, err := rt.svc.Surrender(ctx, gs.ID, p2); return err },
				func() error { _, err := rt.svc.Surrender(ctx, gs.ID, p2); return err },
			)
		}

		wins := raceFinish(fns...)
		if wins != 1 {
			t.Errorf("round %d: expected exactly 1 successful finish, got %d", i, wins)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, gs.ID); n != 1 {
			t.Errorf("round %d: expected 1 game_results row, got %d", i, n)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM event_outbox WHERE payload->>'session_id' = $1`, gs.ID.String()); n != 1 {
			t.Errorf("round %d: expected 1 outbox event, got %d", i, n)
		}
	}

	if n, err := rt.rdb.XLen(ctx, "game.session.finished").Result(); err != nil || n != rounds {
		t.Errorf("expected %d game.session.finished events, got %d (err=%v)", rounds, n, err)
	}
}

// TestOutbox_RedisOutageDefersPublish finishes a match while Redis is down.
// The finish must commit, and game.session.finished must reach the stream
// exactly once after Redis recovers, carrying the event_id from the outbox.
func TestOutbox_RedisOutageDefersPublish(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	gs, p1, p2 := seedPGSession(t, rt.st)

	rt.mr.Close()
	if _, err := rt.svc.Surrender(ctx, gs.ID, p1); err != nil {
		t.Fatalf("Surrender with Redis down: %v", err)
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM event_outbox WHERE published_at IS NULL`); n != 1 {
		t.Fatalf("expected 1 pending outbox event, got %d", n)
	}

	if err := rt.mr.Restart(); err != nil {
		t.Fatalf("restart redis: %v", err)
	}
	n, err := rt.svc.RelayPendingOutbox(ctx)
	if err != nil || n != 1 {
		t.Fatalf("RelayPendingOutbox: n=%d err=%v", n, err)
	}
	if n, _ := rt.svc.RelayPendingOutbox(ctx); n != 0 {
		t.Fatalf("second relay republished %d events", n)
	}

	msgs, err := rt.rdb.XRange(ctx, "game.session.finished", "-", "+").Result()
	if err != nil || len(msgs) != 1 {
		t.Fatalf("expected 1 stream entry, got %d (err=%v)", len(msgs), err)
	}
	var evt struct {
		EventID   string `json:"event_id"`
		SessionID string `json:"session_id"`
		WinnerID  string `json:"winner_id"`
		EndedBy   string `json:"ended_by"`
	}
	if err := json.Unmarshal([]byte(msgs[0].Values["payload"].(string)), &evt); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if evt.SessionID != gs.ID.String() || evt.WinnerID != p2.String() || evt.EndedBy != "forfeit" {
		t.Errorf("unexpected event: %+v", evt)
	}
	var outboxID string
	if err := rt.pool.QueryRow(ctx, `SELECT event_id::text FROM event_outbox`).Scan(&outboxID); err != nil {
		t.Fatalf("read outbox: %v", err)
	}
	if evt.EventID != outboxID {
		t.Errorf("stream event_id %s does not match outbox event_id %s", evt.EventID, outboxID)
	}
}
