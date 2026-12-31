package runtime_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	"github.com/recess/game-server/internal/testutil/sologame"
	sharedtestutil "github.com/recess/shared/testutil"
)

const unitSoloIdle = time.Hour

// age moves the fixture session's last move back by d.
func (f soloFixture) age(d time.Duration) {
	gs := f.fs.Sessions[f.session.ID]
	gs.LastMoveAt = time.Now().Add(-d)
	f.fs.Sessions[f.session.ID] = gs
}

func (f soloFixture) result(t *testing.T) store.GameResult {
	t.Helper()
	gr, err := f.fs.GetGameResult(context.Background(), f.session.ID)
	if err != nil {
		t.Fatalf("GetGameResult: %v", err)
	}
	return gr
}

func TestSoloIdle_EndsIdleRunAsTimeoutDefeat(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{Rounds: 2})
	ctx := context.Background()
	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 2}); err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	f.age(unitSoloIdle + time.Minute)
	rdb, _ := sharedtestutil.NewTestRedis(t)

	n, err := f.svc.ExpireIdleSoloSessions(ctx, ws.NewHubWithRedis(rdb), unitSoloIdle)
	if err != nil || n != 1 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 1, nil", n, err)
	}
	gr := f.result(t)
	if gr.EndedBy != store.EndedByTimeout || gr.Team == nil || gr.Team.Outcome != "defeat" || gr.Team.Score != 2 {
		t.Errorf("result ended_by=%s team=%+v, want timeout defeat at 2", gr.EndedBy, gr.Team)
	}
	checkSoloEvent(t, f.fs, store.TeamResult{Outcome: "defeat", Score: 2, MaxScore: 6}, string(store.OutcomeCooperative))
	if !slices.Contains(f.timer.cancelled, f.session.ID) {
		t.Error("the turn timer of the ended run was not cancelled")
	}
	if room := f.fs.Rooms[f.session.RoomID]; room.Status != store.RoomStatusFinished {
		t.Errorf("room status = %s, want finished", room.Status)
	}
}

func TestSoloIdle_RecentRunUntouched(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{Rounds: 2})
	n, err := f.svc.ExpireIdleSoloSessions(context.Background(), nil, unitSoloIdle)
	if err != nil || n != 0 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 0, nil", n, err)
	}
	if f.fs.Sessions[f.session.ID].FinishedAt != nil {
		t.Error("a run with a recent move was ended")
	}
}

// A state that does not decode still ends the run, as a bare defeat.
func TestSoloIdle_UndecodableStateEndsAsBareDefeat(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{Rounds: 2})
	gs := f.fs.Sessions[f.session.ID]
	gs.State = []byte("not json")
	f.fs.Sessions[f.session.ID] = gs
	f.age(unitSoloIdle + time.Minute)

	if n, err := f.svc.ExpireIdleSoloSessions(context.Background(), nil, unitSoloIdle); err != nil || n != 1 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 1, nil", n, err)
	}
	if gr := f.result(t); gr.Team == nil || *gr.Team != (store.TeamResult{Outcome: "defeat"}) {
		t.Errorf("team = %+v, want a bare defeat", gr.Team)
	}
}

type missingGameRegistry struct{}

func (missingGameRegistry) Get(string) (engine.Game, error) { return nil, errors.New("not registered") }

// A game no longer registered still ends the run, as a bare defeat.
func TestSoloIdle_UnregisteredGameEndsAsBareDefeat(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{Rounds: 2})
	f.age(unitSoloIdle + time.Minute)
	svc := runtime.New(f.fs, missingGameRegistry{}, nil, nil, nil)

	if n, err := svc.ExpireIdleSoloSessions(context.Background(), nil, unitSoloIdle); err != nil || n != 1 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 1, nil", n, err)
	}
	if gr := f.result(t); gr.Team == nil || *gr.Team != (store.TeamResult{Outcome: "defeat"}) {
		t.Errorf("team = %+v, want a bare defeat", gr.Team)
	}
}

// failingIdleStore fails the idle listing or the finish on demand.
type failingIdleStore struct {
	*testutil.FakeStore
	listErr, finishErr error
}

func (s *failingIdleStore) ListIdleSoloSessions(ctx context.Context, before time.Time, limit int) ([]store.GameSession, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.FakeStore.ListIdleSoloSessions(ctx, before, limit)
}

func (s *failingIdleStore) FinishIdleSoloSession(ctx context.Context, id uuid.UUID, before time.Time) (bool, error) {
	if s.finishErr != nil {
		return false, s.finishErr
	}
	return s.FakeStore.FinishIdleSoloSession(ctx, id, before)
}

func (s *failingIdleStore) WithTx(ctx context.Context, fn func(store.Store) error) error {
	return fn(s)
}

func TestSoloIdle_StoreErrors(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{Rounds: 2})
	f.age(unitSoloIdle + time.Minute)
	ctx := context.Background()

	listing := &failingIdleStore{FakeStore: f.fs, listErr: errors.New("db down")}
	if _, err := runtime.New(listing, f.reg, nil, nil, nil).ExpireIdleSoloSessions(ctx, nil, unitSoloIdle); err == nil {
		t.Error("a failed listing returned no error")
	}

	// A failed finish is logged and skipped: the pass goes on.
	finishing := &failingIdleStore{FakeStore: f.fs, finishErr: errors.New("db down")}
	n, err := runtime.New(finishing, f.reg, nil, nil, nil).ExpireIdleSoloSessions(ctx, nil, unitSoloIdle)
	if err != nil || n != 0 {
		t.Errorf("failed finish = %d, %v; want 0, nil", n, err)
	}
	if f.fs.Sessions[f.session.ID].FinishedAt != nil {
		t.Error("the session finished although the finish failed")
	}
}

// The loop ends an idle run on its own and stops with its context.
func TestSoloIdle_RunLoop(t *testing.T) {
	f := newSoloFixture(t, sologame.Game{Rounds: 2})
	f.age(time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		f.svc.RunSoloIdleExpiry(ctx, nil, 20*time.Millisecond)
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := f.fs.GetGameResult(context.Background(), f.session.ID); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the loop never ended the idle run")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not stop with its context")
	}
}
