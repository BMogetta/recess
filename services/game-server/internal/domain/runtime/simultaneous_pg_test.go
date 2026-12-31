package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil/simgame"
)

func seedPGSimSession(t *testing.T, st *store.PGStore, n int) (store.GameSession, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var ids []uuid.UUID
	players := make([]engine.Player, n)
	for i := range n {
		p, err := st.CreatePlayer(ctx, "sim_"+uuid.NewString()[:8])
		if err != nil {
			t.Fatalf("CreatePlayer: %v", err)
		}
		ids = append(ids, p.ID)
		players[i] = engine.Player{ID: engine.PlayerID(p.ID.String())}
	}
	room, err := st.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: simgame.ID, OwnerID: ids[0], MaxPlayers: n,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	for i, id := range ids {
		if err := st.AddPlayerToRoom(ctx, room.ID, id, i); err != nil {
			t.Fatalf("AddPlayerToRoom: %v", err)
		}
	}
	state, _ := simgame.Game{Rounds: 3}.Init(players)
	raw, _ := json.Marshal(state)
	gs, err := st.CreateGameSession(ctx, room.ID, simgame.ID, raw, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	for _, id := range ids {
		if _, err := st.VoteReady(ctx, gs.ID, id); err != nil {
			t.Fatalf("VoteReady: %v", err)
		}
	}
	return gs, ids
}

func newPGSimService(rt pgRuntime) *runtime.Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return runtime.New(rt.st, &fakeRegistry{game: simgame.Game{Rounds: 3}}, nil, rt.rdb, log)
}

// Every player commits at once: each commit succeeds, exactly one of them
// reveals, and the phase is recorded once.
func TestSimultaneousPG_ConcurrentCommits(t *testing.T) {
	rt := newPGRuntime(t)
	svc := newPGSimService(rt)
	ctx := context.Background()

	for round := range 10 {
		gs, ids := seedPGSimSession(t, rt.st, 3)
		errs := make([]error, len(ids))
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = svc.ApplyMove(ctx, gs.ID, id, map[string]any{"pick": float64(i + 1)})
			}()
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Errorf("round %d: player %d commit: %v", round, i, err)
			}
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM moves WHERE session_id = $1`, gs.ID); n != 3 {
			t.Errorf("round %d: moves = %d, want 3", round, n)
		}
		if n := countRows(t, rt.pool, `SELECT move_count FROM game_sessions WHERE id = $1`, gs.ID); n != 3 {
			t.Errorf("round %d: move_count = %d, want 3", round, n)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM simultaneous_commits WHERE session_id = $1`, gs.ID); n != 0 {
			t.Errorf("round %d: %d commits left after the reveal", round, n)
		}
	}
}

// Two commits from the same player at once: one stands, the other is
// refused.
func TestSimultaneousPG_ConcurrentDuplicateCommit(t *testing.T) {
	rt := newPGRuntime(t)
	svc := newPGSimService(rt)
	ctx := context.Background()
	gs, ids := seedPGSimSession(t, rt.st, 2)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = svc.ApplyMove(ctx, gs.ID, ids[0], map[string]any{"pick": float64(i + 1)})
		}()
	}
	close(start)
	wg.Wait()
	ok, dup := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, runtime.ErrAlreadyCommitted):
			dup++
		default:
			t.Errorf("unexpected error %v", err)
		}
	}
	if ok != 1 || dup != 1 {
		t.Errorf("ok %d, duplicates %d; want 1 and 1", ok, dup)
	}
	if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM simultaneous_commits WHERE session_id = $1`, gs.ID); n != 1 {
		t.Errorf("commits = %d, want 1", n)
	}
}

// A commit that names phase 0 races the phase 0 deadline: whichever order
// the race takes, it either lands in phase 0 or is refused, never held for
// the next phase. TestSimultaneous_PhaseCommitRefusedAtTheLock forces the
// reveal between the read and the lock.
func TestSimultaneousPG_PhaseCommitRacesDeadline(t *testing.T) {
	rt := newPGRuntime(t)
	svc := newPGSimService(rt)
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), rt.st, nil, nil, &fakeRegistry{game: simgame.Game{Rounds: 3}})
	ctx := context.Background()

	for round := range 20 {
		gs, ids := seedPGSimSession(t, rt.st, 2)
		if _, err := svc.ApplyMove(ctx, gs.ID, ids[0], map[string]any{"pick": float64(2)}); err != nil {
			t.Fatalf("round %d: first commit: %v", round, err)
		}
		var commitErr, timerErr error
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, commitErr = svc.ApplyPhaseMove(ctx, gs.ID, ids[1], map[string]any{"pick": float64(3)}, 0)
		}()
		go func() {
			defer wg.Done()
			<-start
			timerErr = h.HandleTurnTimeout(ctx, turnTask(gs.ID, 0))
		}()
		close(start)
		wg.Wait()

		if timerErr != nil {
			t.Errorf("round %d: timer: %v", round, timerErr)
		}
		if commitErr != nil && !errors.Is(commitErr, runtime.ErrMoveConflict) {
			t.Errorf("round %d: commit: %v", round, commitErr)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM simultaneous_commits WHERE session_id = $1`, gs.ID); n != 0 {
			t.Errorf("round %d: %d commits held after the reveal (commit err %v)", round, n, commitErr)
		}
		if n := countRows(t, rt.pool, `SELECT move_count FROM game_sessions WHERE id = $1`, gs.ID); n != 2 {
			t.Errorf("round %d: move_count = %d, want 2", round, n)
		}
		want := 1 // the default pick
		if commitErr == nil {
			want = 3
		}
		got := countRows(t, rt.pool, `SELECT (payload->>'pick')::INT FROM moves WHERE session_id = $1 AND player_id = $2`, gs.ID, ids[1])
		if got != want {
			t.Errorf("round %d: player 1 pick = %d, want %d (commit err %v)", round, got, want, commitErr)
		}
	}
}

// The last commit races the phase deadline: whichever locks the session
// first decides, and the phase is revealed exactly once. The commit names no
// phase, so the race has three outcomes: it locks first and reveals phase 0;
// it reads phase 0 but locks after the reveal and gets a conflict; or it
// reads the session after the reveal and is held for phase 2, the documented
// behavior of a move without a phase (TestSimultaneous_LateCommitWithoutPhase
// forces that order).
func TestSimultaneousPG_CommitRacesDeadline(t *testing.T) {
	rt := newPGRuntime(t)
	svc := newPGSimService(rt)
	h := runtime.NewTimerHandlers(svc, ws.NewHub(), rt.st, nil, nil, &fakeRegistry{game: simgame.Game{Rounds: 3}})
	ctx := context.Background()

	for round := range 10 {
		gs, ids := seedPGSimSession(t, rt.st, 2)
		if _, err := svc.ApplyMove(ctx, gs.ID, ids[0], map[string]any{"pick": float64(2)}); err != nil {
			t.Fatalf("round %d: first commit: %v", round, err)
		}
		var commitErr, timerErr error
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, commitErr = svc.ApplyMove(ctx, gs.ID, ids[1], map[string]any{"pick": float64(3)})
		}()
		go func() {
			defer wg.Done()
			<-start
			timerErr = h.HandleTurnTimeout(ctx, turnTask(gs.ID, 0))
		}()
		close(start)
		wg.Wait()

		if timerErr != nil {
			t.Errorf("round %d: timer: %v", round, timerErr)
		}
		if commitErr != nil && !errors.Is(commitErr, runtime.ErrMoveConflict) {
			t.Errorf("round %d: commit: %v", round, commitErr)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM moves WHERE session_id = $1`, gs.ID); n != 2 {
			t.Errorf("round %d: moves = %d, want 2", round, n)
		}
		held := countRows(t, rt.pool, `SELECT COUNT(*) FROM simultaneous_commits WHERE session_id = $1`, gs.ID)
		heldForNext := commitErr == nil && held == 1
		if heldForNext {
			// Read after the reveal: the commit is phase 2's, not phase 0's.
			if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM simultaneous_commits WHERE session_id = $1 AND phase_id = 2 AND player_id = $2 AND (payload->>'pick')::INT = 3`, gs.ID, ids[1]); n != 1 {
				t.Errorf("round %d: the held commit is not player 1's pick for phase 2", round)
			}
		} else if held != 0 {
			t.Errorf("round %d: %d commits held after the reveal (commit err %v)", round, held, commitErr)
		}
		want := 1 // the default pick
		if commitErr == nil && !heldForNext {
			want = 3
		}
		got := countRows(t, rt.pool, `SELECT (payload->>'pick')::INT FROM moves WHERE session_id = $1 AND player_id = $2`, gs.ID, ids[1])
		if got != want {
			t.Errorf("round %d: player 1 pick = %d, want %d (commit err %v, held for phase 2 %v)", round, got, want, commitErr, heldForNext)
		}
	}
}
