package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil/sologame"
	sharedEvents "github.com/recess/shared/events"
	sharedtestutil "github.com/recess/shared/testutil"
)

type pgSolo struct {
	svc     *runtime.Service
	st      *store.PGStore
	pool    *pgxpool.Pool
	reg     *fakeRegistry
	session store.GameSession
	player  uuid.UUID
}

// newPGSolo starts a solo session of a two-round sologame on Postgres,
// through the lobby as in production.
func newPGSolo(t *testing.T) pgSolo {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a Postgres container")
	}
	ctx := context.Background()
	dsn := sharedtestutil.NewTestDB(t, sharedtestutil.AllMigrations(t)...)
	// The runtime runs as game-server's database role, as in production;
	// the pool reads back as the superuser.
	roleDSN := sharedtestutil.NewServiceDSN(t, dsn, sharedtestutil.RoleGame)
	st, err := store.New(ctx, roleDSN)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	reg := &fakeRegistry{game: sologame.Game{Rounds: 2}}
	svc := runtime.New(st, reg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	lob := lobby.New(st, reg)
	p, err := st.CreatePlayer(ctx, "solo_"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}
	view, err := lob.CreateSoloRoom(ctx, sologame.ID, p.ID)
	if err != nil {
		t.Fatalf("CreateSoloRoom: %v", err)
	}
	session, err := lob.StartGame(ctx, view.Room.ID, p.ID, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	if !session.Solo || session.TurnTimeoutSecs != nil {
		t.Fatalf("session solo=%v timeout=%v, want solo without timeout", session.Solo, session.TurnTimeoutSecs)
	}
	return pgSolo{svc: svc, st: st, pool: pool, reg: reg, session: session, player: p.ID}
}

// check reads back the persisted result, its player row and the outboxed
// finished event of the solo session.
func (f pgSolo) check(t *testing.T, endedBy store.EndedBy, team store.TeamResult, outcome store.Outcome) {
	t.Helper()
	ctx := context.Background()
	gr, err := f.st.GetGameResult(ctx, f.session.ID)
	if err != nil {
		t.Fatalf("GetGameResult: %v", err)
	}
	if gr.EndedBy != endedBy || gr.WinnerID != nil || gr.IsDraw || gr.Team == nil || *gr.Team != team {
		t.Fatalf("result ended_by=%s winner=%v draw=%v team=%+v, want %s, none, false, %+v", gr.EndedBy, gr.WinnerID, gr.IsDraw, gr.Team, endedBy, team)
	}
	var got string
	if err := f.pool.QueryRow(ctx,
		`SELECT outcome FROM game_result_players WHERE result_id = $1 AND player_id = $2`, gr.ID, f.player,
	).Scan(&got); err != nil {
		t.Fatalf("read result player: %v", err)
	}
	if got != string(outcome) {
		t.Errorf("player outcome = %s, want %s", got, outcome)
	}

	var payload []byte
	if err := f.pool.QueryRow(ctx,
		`SELECT payload FROM event_outbox WHERE stream = 'game.session.finished'`,
	).Scan(&payload); err != nil {
		t.Fatalf("read outbox: %v", err)
	}
	var evt sharedEvents.GameSessionFinished
	if err := json.Unmarshal(payload, &evt); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	if !evt.Solo || !evt.Cooperative || evt.Team == nil || evt.Team.Outcome != team.Outcome || evt.Team.Score != team.Score || evt.Team.MaxScore != team.MaxScore {
		t.Errorf("event solo=%v cooperative=%v team=%+v, want solo, cooperative, %+v", evt.Solo, evt.Cooperative, evt.Team, team)
	}
	if len(evt.Players) != 1 || evt.Players[0].Outcome != string(outcome) {
		t.Errorf("event players = %+v, want one with %s", evt.Players, outcome)
	}
}

func TestSoloPG_NormalEnd(t *testing.T) {
	f := newPGSolo(t)
	ctx := context.Background()
	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 2}); err != nil {
		t.Fatalf("first move: %v", err)
	}
	res, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 2})
	if err != nil {
		t.Fatalf("last move: %v", err)
	}
	if !res.IsOver {
		t.Fatal("expected the run to be over")
	}
	f.check(t, store.EndedByNormal, store.TeamResult{Outcome: "completed", Score: 4, MaxScore: 6}, store.OutcomeCooperative)
}

func TestSoloPG_Surrender(t *testing.T) {
	f := newPGSolo(t)
	ctx := context.Background()
	if _, err := f.svc.ApplyMove(ctx, f.session.ID, f.player, map[string]any{"points": 3}); err != nil {
		t.Fatalf("ApplyMove: %v", err)
	}
	if _, err := f.svc.Surrender(ctx, f.session.ID, f.player); err != nil {
		t.Fatalf("Surrender: %v", err)
	}
	if n := countRows(t, f.pool, `SELECT COUNT(*) FROM session_withdrawals WHERE session_id = $1`, f.session.ID); n != 0 {
		t.Errorf("%d withdrawals recorded, want none", n)
	}
	f.check(t, store.EndedByForfeit, store.TeamResult{Outcome: "defeat", Score: 3, MaxScore: 6}, store.OutcomeForgeit)
}

func TestSoloPG_ReadyTimeout(t *testing.T) {
	f := newPGSolo(t)
	timer := &noopTimer{}
	f.svc.SetTimer(timer)
	h := runtime.NewTimerHandlers(f.svc, ws.NewHub(), f.st, nil, timer, f.reg)
	if err := h.HandleReadyTimeout(context.Background(), makeTask("timer:ready", f.session.ID)); err != nil {
		t.Fatalf("HandleReadyTimeout: %v", err)
	}
	f.check(t, store.EndedByReadyTimeout, store.TeamResult{Outcome: "defeat", Score: 0, MaxScore: 6}, store.OutcomeCooperative)
}
