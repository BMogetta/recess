package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	sharedtestutil "github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

const testSoloIdle = time.Hour

// ageSession moves the session's last move back by d.
func (f pgSolo) ageSession(t *testing.T, id uuid.UUID, d time.Duration) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE game_sessions SET last_move_at = NOW() - $2::interval WHERE id = $1`, id, d.String(),
	); err != nil {
		t.Fatalf("age session: %v", err)
	}
}

func (f pgSolo) roomStatus(t *testing.T, roomID uuid.UUID) string {
	t.Helper()
	var status string
	if err := f.pool.QueryRow(context.Background(), `SELECT status FROM rooms WHERE id = $1`, roomID).Scan(&status); err != nil {
		t.Fatalf("read room status: %v", err)
	}
	return status
}

func TestSoloIdlePG_EndsIdleRunOnce(t *testing.T) {
	f := newPGSolo(t)
	ctx := context.Background()
	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 3}); err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	f.ageSession(t, f.session.ID, testSoloIdle+time.Minute)

	n, err := f.svc.ExpireIdleSoloSessions(ctx, ws.NewHub(), testSoloIdle)
	if err != nil || n != 1 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 1, nil", n, err)
	}
	f.check(t, store.EndedByTimeout, store.TeamResult{Outcome: "defeat", Score: 3, MaxScore: 6}, store.OutcomeCooperative)
	if got := f.roomStatus(t, f.session.RoomID); got != string(store.RoomStatusFinished) {
		t.Errorf("room status = %s, want finished", got)
	}

	n, err = f.svc.ExpireIdleSoloSessions(ctx, ws.NewHub(), testSoloIdle)
	if err != nil || n != 0 {
		t.Fatalf("second pass = %d, %v; want 0, nil", n, err)
	}
	if c := countRows(t, f.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, f.session.ID); c != 1 {
		t.Errorf("%d results, want 1", c)
	}
}

// An open game page replaces its cached session with the game_over payload,
// so the payload must carry the final state and the team result.
func TestSoloIdlePG_BroadcastsGameOverWithState(t *testing.T) {
	f := newPGSolo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 2}); err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	f.ageSession(t, f.session.ID, testSoloIdle+time.Minute)

	rdb, _ := sharedtestutil.NewTestRedis(t)
	sub := rdb.Subscribe(ctx, sharedws.RoomChannelKey(f.session.RoomID))
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if n, err := f.svc.ExpireIdleSoloSessions(ctx, ws.NewHubWithRedis(rdb), testSoloIdle); err != nil || n != 1 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 1, nil", n, err)
	}

	msg, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	var env sharedws.FilteredEnvelope
	if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
		t.Fatalf("envelope: %v", err)
	}
	var event struct {
		Type    string `json:"type"`
		Payload struct {
			Session store.GameSession `json:"session"`
			State   *engine.GameState `json:"state"`
			IsOver  bool              `json:"is_over"`
			Result  *engine.Result    `json:"result"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(env.Data, &event); err != nil {
		t.Fatalf("event: %v", err)
	}
	p := event.Payload
	if event.Type != string(ws.EventGameOver) || !p.IsOver || p.Session.FinishedAt == nil {
		t.Fatalf("event type=%s is_over=%v finished_at=%v, want a finished game_over", event.Type, p.IsOver, p.Session.FinishedAt)
	}
	if p.State == nil || p.State.Data == nil {
		t.Fatal("game_over carries no state")
	}
	if p.Result == nil || p.Result.Status != engine.ResultCooperative || p.Result.EndedBy != string(store.EndedByTimeout) ||
		p.Result.Team == nil || p.Result.Team.Outcome != engine.TeamDefeat || p.Result.Team.Score != 2 {
		t.Errorf("result = %+v, want a cooperative timeout defeat at score 2", p.Result)
	}
}

func TestSoloIdlePG_LeavesOtherSessionsAlone(t *testing.T) {
	f := newPGSolo(t)
	ctx := context.Background()

	// A table session idle for days: not solo, never touched.
	table, _, _ := seedPGSession(t, f.st)
	f.ageSession(t, table.ID, 72*time.Hour)

	// f.session itself started just now.
	n, err := f.svc.ExpireIdleSoloSessions(ctx, nil, testSoloIdle)
	if err != nil || n != 0 {
		t.Fatalf("ExpireIdleSoloSessions = %d, %v; want 0, nil", n, err)
	}
	for _, id := range []uuid.UUID{f.session.ID, table.ID} {
		gs, err := f.st.GetGameSession(ctx, id)
		if err != nil {
			t.Fatalf("GetGameSession: %v", err)
		}
		if gs.FinishedAt != nil {
			t.Errorf("session %s finished, want it untouched", id)
		}
	}
	if c := countRows(t, f.pool, `SELECT COUNT(*) FROM game_results`); c != 0 {
		t.Errorf("%d results in this database, want 0", c)
	}

	// A finished solo session, however long ago its last move, is left as
	// it ended.
	if _, err := f.svc.Surrender(ctx, f.session.ID, f.player); err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	f.ageSession(t, f.session.ID, 72*time.Hour)
	n, err = f.svc.ExpireIdleSoloSessions(ctx, nil, testSoloIdle)
	if err != nil || n != 0 {
		t.Fatalf("after surrender = %d, %v; want 0, nil", n, err)
	}
	gr, err := f.st.GetGameResult(ctx, f.session.ID)
	if err != nil || gr.EndedBy != store.EndedByForfeit {
		t.Errorf("result ended_by = %s, %v; want forfeit", gr.EndedBy, err)
	}
}

// TestSoloIdlePG_ConcurrentPasses runs two expiry passes (two replicas) at
// once: the run ends once, with one result and one finished event.
func TestSoloIdlePG_ConcurrentPasses(t *testing.T) {
	f := newPGSolo(t)
	ctx := context.Background()
	f.ageSession(t, f.session.ID, testSoloIdle+time.Minute)
	other := runtime.New(f.st, f.reg, nil, nil, nil)

	ended := make(chan int, 2)
	pass := func(svc *runtime.Service) func() error {
		return func() error {
			n, err := svc.ExpireIdleSoloSessions(ctx, nil, testSoloIdle)
			ended <- n
			return err
		}
	}
	if ok := raceFinish(pass(f.svc), pass(other)); ok != 2 {
		t.Fatalf("%d passes succeeded, want 2 (losing one skips quietly)", ok)
	}
	close(ended)
	total := 0
	for n := range ended {
		total += n
	}
	if total != 1 {
		t.Errorf("sessions ended across passes = %d, want 1", total)
	}
	if c := countRows(t, f.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, f.session.ID); c != 1 {
		t.Errorf("%d results, want 1", c)
	}
	if c := countRows(t, f.pool, `SELECT COUNT(*) FROM event_outbox WHERE stream = 'game.session.finished'`); c != 1 {
		t.Errorf("%d finished events, want 1", c)
	}
}

// TestSoloIdlePG_RacesMove races the expiry against a move landing at the
// same moment. Either the move lands first (the run is no longer idle and
// stays open) or the expiry does (the move is refused): never both.
func TestSoloIdlePG_RacesMove(t *testing.T) {
	for range 5 {
		f := newPGSolo(t)
		ctx := context.Background()
		f.ageSession(t, f.session.ID, testSoloIdle+time.Minute)

		var (
			expired int
			moveErr error
		)
		raceFinish(
			func() error {
				n, err := f.svc.ExpireIdleSoloSessions(ctx, nil, testSoloIdle)
				expired = n
				return err
			},
			func() error {
				_, moveErr = f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 1})
				return moveErr
			},
		)
		gs, err := f.st.GetGameSession(ctx, f.session.ID)
		if err != nil {
			t.Fatalf("GetGameSession: %v", err)
		}
		switch {
		case expired == 1 && errors.Is(moveErr, runtime.ErrGameOver):
			if gs.FinishedAt == nil {
				t.Fatal("expiry won but the session is open")
			}
		case expired == 0 && moveErr == nil:
			if gs.FinishedAt != nil || gs.MoveCount != 1 {
				t.Fatalf("move won but session finished=%v moves=%d", gs.FinishedAt, gs.MoveCount)
			}
		default:
			t.Fatalf("expired=%d move error=%v: want exactly one to win", expired, moveErr)
		}
	}
}

func TestSoloIdlePG_RacesSurrender(t *testing.T) {
	f := newPGSolo(t)
	ctx := context.Background()
	f.ageSession(t, f.session.ID, testSoloIdle+time.Minute)

	raceFinish(
		func() error {
			_, err := f.svc.ExpireIdleSoloSessions(ctx, nil, testSoloIdle)
			return err
		},
		func() error {
			_, err := f.svc.Surrender(ctx, f.session.ID, f.player)
			return err
		},
	)
	if c := countRows(t, f.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1`, f.session.ID); c != 1 {
		t.Errorf("%d results, want 1", c)
	}
	if c := countRows(t, f.pool, `SELECT COUNT(*) FROM event_outbox WHERE stream = 'game.session.finished'`); c != 1 {
		t.Errorf("%d finished events, want 1", c)
	}
}
