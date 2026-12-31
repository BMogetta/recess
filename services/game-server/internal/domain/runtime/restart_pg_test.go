package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/games"
	_ "github.com/recess/game-server/games/rootaccess"
	_ "github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	sharedtestutil "github.com/recess/shared/testutil"
)

// gameServer is one game-server process as far as game state goes: its own
// store pool, runtime, Asynq client and server, started the way
// cmd/server does it.
type gameServer struct {
	st       *store.PGStore
	svc      *runtime.Service
	hub      *ws.Hub
	srv      *asynq.Server
	client   *asynq.Client
	inspect  *asynq.Inspector
	stopOnce sync.Once
}

func startGameServer(t *testing.T, dsn string, opt asynq.RedisClientOpt) *gameServer {
	t.Helper()
	return startGameServerWith(t, dsn, opt, games.DefaultRegistry(), nil)
}

// startGameServerWith starts a game-server with reg as its game registry.
// beforeResume, when set, runs before the startup bot recovery, for a test
// to register bots this server could not rebuild from the store.
func startGameServerWith(t *testing.T, dsn string, opt asynq.RedisClientOpt, reg engine.Registry, beforeResume func(*runtime.Service)) *gameServer {
	t.Helper()
	ctx := context.Background()
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	gs := &gameServer{
		st:      st,
		hub:     ws.NewHub(),
		client:  asynq.NewClient(opt),
		inspect: asynq.NewInspector(opt),
	}
	gs.svc = runtime.New(st, reg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	timer := runtime.NewAsynqTimer(gs.client, gs.inspect)
	gs.svc.SetTimer(timer)
	h := runtime.NewTimerHandlers(gs.svc, gs.hub, st, nil, timer, reg)

	h.ReschedulePending(ctx)
	gs.srv = asynq.NewServer(opt, asynq.Config{
		Queues:                   map[string]int{"game": 1},
		Concurrency:              4,
		DelayedTaskCheckInterval: 100 * time.Millisecond,
		ShutdownTimeout:          2 * time.Second,
		Logger:                   quietAsynqLogger{},
	})
	mux := asynq.NewServeMux()
	mux.HandleFunc(runtime.TypeTurnTimeout, h.HandleTurnTimeout)
	mux.HandleFunc(runtime.TypeReadyTimeout, h.HandleReadyTimeout)
	if err := gs.srv.Start(mux); err != nil {
		t.Fatalf("asynq server start: %v", err)
	}
	if beforeResume != nil {
		beforeResume(gs.svc)
	}
	gs.svc.ResumeBotTurns(ctx, gs.hub)
	t.Cleanup(gs.stop)
	return gs
}

// stop ends the process abruptly: the store pool closes first, so a bot turn
// still running in a goroutine can no longer write anything, as when the
// process dies, then the Asynq server stops taking tasks.
func (gs *gameServer) stop() {
	gs.stopOnce.Do(func() {
		gs.st.Close()
		gs.srv.Shutdown()
		_ = gs.client.Close()
		_ = gs.inspect.Close()
	})
}

type restartGame struct {
	session store.GameSession
	humans  []uuid.UUID
	bot     uuid.UUID
}

// seedRestartGame seats humans, then bots, and creates a casual session with
// the game's real initial state. The first human moves first.
func seedRestartGame(t *testing.T, st *store.PGStore, gameID string, humans, bots int, timeout *int) restartGame {
	t.Helper()
	ctx := context.Background()
	var g restartGame
	var seated []uuid.UUID
	for range humans {
		p, err := st.CreatePlayer(ctx, "h_"+uuid.NewString()[:8])
		if err != nil {
			t.Fatalf("CreatePlayer: %v", err)
		}
		g.humans = append(g.humans, p.ID)
		seated = append(seated, p.ID)
	}
	for range bots {
		p, err := st.CreateBotPlayer(ctx, "bot:easy:"+uuid.NewString()[:8], "easy")
		if err != nil {
			t.Fatalf("CreateBotPlayer: %v", err)
		}
		g.bot = p.ID
		seated = append(seated, p.ID)
	}
	room, err := st.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: gameID, OwnerID: seated[0], MaxPlayers: len(seated),
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	players := make([]engine.Player, len(seated))
	for i, id := range seated {
		if err := st.AddPlayerToRoom(ctx, room.ID, id, i); err != nil {
			t.Fatalf("AddPlayerToRoom: %v", err)
		}
		players[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	game, err := games.Get(gameID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := game.Init(players)
	if err != nil {
		t.Fatalf("%s Init: %v", gameID, err)
	}
	state.CurrentPlayerID = players[0].ID
	raw, _ := json.Marshal(state)
	g.session, err = st.CreateGameSession(ctx, room.ID, gameID, raw, timeout, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	return g
}

// readyUp starts the ready check and confirms the given humans, starting the
// game on the last vote the way the ready endpoint does.
func readyUp(t *testing.T, gs *gameServer, g restartGame, humans ...uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	for _, h := range humans {
		res, err := gs.svc.VoteReady(ctx, g.session.ID, h)
		if err != nil {
			t.Fatalf("VoteReady: %v", err)
		}
		if res.AllReady {
			session, err := gs.st.GetGameSession(ctx, g.session.ID)
			if err != nil {
				t.Fatal(err)
			}
			gs.svc.OnAllReady(ctx, session, gs.hub)
		}
	}
}

// playHuman applies a legal move for the human on the move, picked by an easy
// bot, and wakes a bot that moves next, as the move endpoint does.
func playHuman(t *testing.T, gs *gameServer, sessionID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	session, err := gs.st.GetGameSession(ctx, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		t.Fatal(err)
	}
	mover := uuid.MustParse(string(state.CurrentPlayerID))
	cfg, _ := bot.ConfigFromProfile("easy")
	adapter, err := botadapter.NewWithProfile(session.GameID, cfg.Personality)
	if err != nil {
		t.Fatal(err)
	}
	picker := &bot.BotPlayer{ID: mover, GameID: session.GameID, Adapter: adapter, Config: cfg, Search: mcts.Search}
	payload, err := picker.DecideMove(ctx, state)
	if err != nil {
		t.Fatalf("pick move: %v", err)
	}
	res, err := gs.svc.ApplyMove(ctx, sessionID, mover, payload)
	if err != nil {
		t.Fatalf("ApplyMove (%s, move %d): %v", session.GameID, session.MoveCount+1, err)
	}
	if !res.IsOver {
		gs.svc.MaybeFireBot(ctx, gs.hub, sessionID, uuid.MustParse(string(res.State.CurrentPlayerID)))
	}
}

func sessionNow(t *testing.T, st *store.PGStore, id uuid.UUID) store.GameSession {
	t.Helper()
	s, err := st.GetGameSession(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func waitMoveCount(t *testing.T, st *store.PGStore, id uuid.UUID, want int, within time.Duration) store.GameSession {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		s := sessionNow(t, st, id)
		if s.MoveCount >= want || time.Now().After(deadline) {
			if s.MoveCount != want {
				t.Fatalf("session %s: move_count = %d, want %d", id, s.MoveCount, want)
			}
			return s
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// assertMoveLog checks that the session's moves are numbered 1..move_count
// with no gap, and that each was made by the player the previous state had
// on the move: no move was lost, replayed or applied out of turn.
func assertMoveLog(t *testing.T, st *store.PGStore, g restartGame, initial []byte) []store.Move {
	t.Helper()
	ctx := context.Background()
	s := sessionNow(t, st, g.session.ID)
	moves, err := st.ListSessionMoves(ctx, g.session.ID, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != s.MoveCount {
		t.Fatalf("%s: %d moves recorded, move_count %d", s.GameID, len(moves), s.MoveCount)
	}
	prev := initial
	for i, m := range moves {
		if m.MoveNumber != i+1 {
			t.Fatalf("%s: move %d has number %d", s.GameID, i+1, m.MoveNumber)
		}
		var state engine.GameState
		if err := json.Unmarshal(prev, &state); err != nil {
			t.Fatal(err)
		}
		if string(state.CurrentPlayerID) != m.PlayerID.String() {
			t.Fatalf("%s: move %d by %s, but %s was on the move", s.GameID, m.MoveNumber, m.PlayerID, state.CurrentPlayerID)
		}
		prev = m.StateAfter
	}
	if len(moves) > 0 && string(prev) != string(s.State) {
		var a, b any
		_ = json.Unmarshal(prev, &a)
		_ = json.Unmarshal(s.State, &b)
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if string(ja) != string(jb) {
			t.Fatalf("%s: session state differs from the last move's state", s.GameID)
		}
	}
	return moves
}

// TestRestart_InProgressGamesResume stops a game-server in the middle of
// games of every kind and starts a fresh one on the same Postgres and Redis.
// Every game must go on from where it was: state intact, the pending turn
// timer firing once on the new server, the interrupted bot turn played once,
// the paused game still paused until resumed, and the game in its ready
// check not timed out before it starts.
func TestRestart_InProgressGamesResume(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres and Redis containers")
	}
	ctx := context.Background()
	dsn := sharedtestutil.NewTestDB(t, sharedtestutil.AllMigrations(t)...)
	// Both servers run as game-server's database role, as in production.
	roleDSN := sharedtestutil.NewServiceDSN(t, dsn, sharedtestutil.RoleGame)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx,
		`INSERT INTO game_configs (game_id, timeout_penalty) VALUES ('tictactoe', 'lose_turn')`); err != nil {
		t.Fatal(err)
	}
	rdb := sharedtestutil.NewTestRedisContainer(t)
	opt := asynq.RedisClientOpt{Addr: rdb.Options().Addr, DB: rdb.Options().DB}

	const timerSecs = 4
	timerTimeout, shortTimeout := timerSecs, 3

	a := startGameServer(t, roleDSN, opt)

	twoPlayer := seedRestartGame(t, a.st, "tictactoe", 2, 0, nil)
	rootAccess := seedRestartGame(t, a.st, "rootaccess", 3, 0, nil)
	paused := seedRestartGame(t, a.st, "tictactoe", 2, 0, &shortTimeout)
	inReady := seedRestartGame(t, a.st, "tictactoe", 2, 0, &shortTimeout)
	timed := seedRestartGame(t, a.st, "tictactoe", 2, 0, &timerTimeout)
	withBot := seedRestartGame(t, a.st, "tictactoe", 1, 1, nil)
	all := []restartGame{twoPlayer, rootAccess, paused, inReady, timed, withBot}
	initial := map[uuid.UUID][]byte{}
	for _, g := range all {
		initial[g.session.ID] = g.session.State
		a.svc.StartSession(ctx, g.session, a.hub, time.Minute)
	}

	readyUp(t, a, twoPlayer, twoPlayer.humans...)
	playHuman(t, a, twoPlayer.session.ID)
	playHuman(t, a, twoPlayer.session.ID)

	readyUp(t, a, rootAccess, rootAccess.humans...)
	for range 3 {
		playHuman(t, a, rootAccess.session.ID)
	}

	readyUp(t, a, paused, paused.humans...)
	playHuman(t, a, paused.session.ID)
	for _, h := range paused.humans {
		if _, err := a.svc.VotePause(ctx, paused.session.ID, h); err != nil {
			t.Fatalf("VotePause: %v", err)
		}
	}

	readyUp(t, a, inReady, inReady.humans[0])

	readyUp(t, a, timed, timed.humans...)
	playHuman(t, a, timed.session.ID)

	// The bot's turn starts last: it is paced to at least a second, so it is
	// still running when the server stops.
	readyUp(t, a, withBot, withBot.humans...)
	playHuman(t, a, withBot.session.ID)
	if !runtime.BotTurnInFlight(a.svc, withBot.session.ID) {
		t.Fatal("bot turn not in flight before the restart")
	}

	before := map[uuid.UUID]store.GameSession{}
	for _, g := range all {
		before[g.session.ID] = sessionNow(t, a.st, g.session.ID)
	}
	a.stop()
	restartedAt := time.Now()

	b := startGameServer(t, roleDSN, opt)

	// Nothing was lost or changed by the restart itself.
	for _, g := range all {
		got := sessionNow(t, b.st, g.session.ID)
		want := before[g.session.ID]
		if got.MoveCount != want.MoveCount || (got.SuspendedAt == nil) != (want.SuspendedAt == nil) || got.FinishedAt != nil {
			t.Fatalf("%s: after restart move_count=%d suspended=%v finished=%v, before move_count=%d suspended=%v",
				got.GameID, got.MoveCount, got.SuspendedAt != nil, got.FinishedAt != nil, want.MoveCount, want.SuspendedAt != nil)
		}
	}

	// The human games go on from the same state. Each count is checked right
	// after its move, before any turn timer can add one.
	playHuman(t, b, twoPlayer.session.ID)
	waitMoveCount(t, b.st, twoPlayer.session.ID, 3, time.Second)
	for range 3 {
		playHuman(t, b, rootAccess.session.ID)
	}
	waitMoveCount(t, b.st, rootAccess.session.ID, 6, time.Second)

	// The interrupted bot turn is played on the new server, once: the human
	// is on the move afterwards and the bot does not move again.
	waitMoveCount(t, b.st, withBot.session.ID, 2, 10*time.Second)
	botMoves := assertMoveLog(t, b.st, withBot, initial[withBot.session.ID])
	if botMoves[1].PlayerID != withBot.bot {
		t.Fatalf("move 2 by %s, want the bot %s", botMoves[1].PlayerID, withBot.bot)
	}
	assertMoveCountStays(t, b.st, withBot.session.ID, 2, 2*time.Second)

	// The pending turn timer fires once, on the new server, when the turn
	// runs out and not earlier.
	waitMoveCount(t, b.st, timed.session.ID, 2, 3*timerSecs*time.Second)
	timedMoves := assertMoveLog(t, b.st, timed, initial[timed.session.ID])
	var timeoutPayload map[string]any
	if err := json.Unmarshal(timedMoves[1].Payload, &timeoutPayload); err != nil {
		t.Fatal(err)
	}
	if _, ok := timeoutPayload["timeout_action"]; !ok {
		t.Fatalf("move 2 is not a turn timeout: %s", timedMoves[1].Payload)
	}
	// The time left is last_move_at (database clock) plus the timeout minus
	// now (service clock), so the gap carries any skew between the two
	// clocks; a Docker VM on macOS can drift by several hundred ms.
	if gap := timedMoves[1].AppliedAt.Sub(timedMoves[0].AppliedAt); gap < timerSecs*time.Second-time.Second {
		t.Fatalf("turn timed out after %s, want about %ds", gap, timerSecs)
	}
	playHuman(t, b, timed.session.ID)
	waitMoveCount(t, b.st, timed.session.ID, 3, time.Second)

	// Long enough for any turn timer of the paused and ready-check sessions
	// to have fired, had one been armed.
	time.Sleep(time.Until(restartedAt.Add(time.Duration(shortTimeout)*time.Second + time.Second)))

	if s := sessionNow(t, b.st, paused.session.ID); s.SuspendedAt == nil || s.MoveCount != 1 {
		t.Fatalf("paused game: suspended=%v move_count=%d, want still paused at 1", s.SuspendedAt != nil, s.MoveCount)
	}
	for _, h := range paused.humans {
		if _, err := b.svc.VoteResume(ctx, paused.session.ID, h); err != nil {
			t.Fatalf("VoteResume: %v", err)
		}
	}
	playHuman(t, b, paused.session.ID)
	waitMoveCount(t, b.st, paused.session.ID, 2, time.Second)

	if s := sessionNow(t, b.st, inReady.session.ID); s.MoveCount != 0 {
		t.Fatalf("game in its ready check has %d moves after the restart", s.MoveCount)
	}
	readyUp(t, b, inReady, inReady.humans[1])
	playHuman(t, b, inReady.session.ID)
	waitMoveCount(t, b.st, inReady.session.ID, 1, time.Second)

	// Later turn timeouts may add moves by now; whatever is there must still
	// be one move per turn, by the player on the move.
	for _, g := range all {
		assertMoveLog(t, b.st, g, initial[g.session.ID])
	}
}

// assertMoveCountStays fails if the session's move count leaves want at any
// point during d.
func assertMoveCountStays(t *testing.T, st *store.PGStore, id uuid.UUID, want int, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if s := sessionNow(t, st, id); s.MoveCount != want {
			t.Fatalf("session %s: move_count = %d, want it to stay %d", id, s.MoveCount, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
