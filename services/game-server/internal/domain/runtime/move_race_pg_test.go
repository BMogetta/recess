package runtime_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
)

// barrierGame never ends. ApplyMove waits until `parties` moves have been
// validated against the same session snapshot, which forces them into the
// write race instead of letting one commit before the other reads.
type barrierGame struct {
	endsOnMoveGame
	arrived *sync.WaitGroup
}

func (g barrierGame) ApplyMove(s engine.GameState, m engine.Move) (engine.GameState, error) {
	g.arrived.Done()
	done := make(chan struct{})
	go func() { g.arrived.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		return s, errors.New("barrier timeout")
	}
	s.Data = map[string]any{"last": string(m.PlayerID)}
	return s, nil
}
func (barrierGame) IsOver(engine.GameState) (bool, engine.Result) { return false, engine.Result{} }

// TestApplyMove_ConcurrentMovesSameTurn races two moves for the same turn on
// real Postgres. One must win; the other must get ErrMoveConflict, not a raw
// unique violation on moves(session_id, move_number).
func TestApplyMove_ConcurrentMovesSameTurn(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	for i := 0; i < 10; i++ {
		gs, p1, _ := seedPGSession(t, rt.st)
		var arrived sync.WaitGroup
		arrived.Add(2)
		svc := runtime.New(rt.st, &fakeRegistry{game: barrierGame{arrived: &arrived}}, nil, rt.rdb, log)

		var wg sync.WaitGroup
		start := make(chan struct{})
		errs := make([]error, 2)
		for j := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[j] = svc.ApplyMove(ctx, gs.ID, p1, map[string]any{})
			}()
		}
		close(start)
		wg.Wait()

		wins, conflicts := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				wins++
			case errors.Is(err, runtime.ErrMoveConflict):
				conflicts++
			default:
				t.Errorf("round %d: unexpected error %v", i, err)
			}
		}
		if wins != 1 {
			t.Errorf("round %d: expected exactly one move to win, got %d (conflicts %d)", i, wins, conflicts)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM moves WHERE session_id = $1`, gs.ID); n != 1 {
			t.Errorf("round %d: expected 1 moves row, got %d", i, n)
		}
		if n := countRows(t, rt.pool, `SELECT move_count FROM game_sessions WHERE id = $1`, gs.ID); n != 1 {
			t.Errorf("round %d: expected move_count 1, got %d", i, n)
		}
	}
}
