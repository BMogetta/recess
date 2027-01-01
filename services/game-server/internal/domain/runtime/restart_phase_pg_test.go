package runtime_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil/simgame"
	sharedtestutil "github.com/recess/shared/testutil"
)

// simRegistry serves the test-only simgame next to the real games.
type simRegistry struct{ game simgame.Game }

func (r simRegistry) Get(id string) (engine.Game, error) {
	if id == simgame.ID {
		return r.game, nil
	}
	return games.Get(id)
}

// registerSimBots registers bots as simgame bots: simgame has no adapter in
// the bot package, so a server cannot rebuild them from their rows.
func registerSimBots(bots []uuid.UUID) func(*runtime.Service) {
	return func(svc *runtime.Service) {
		cfg, _ := bot.ConfigFromProfile("easy")
		for _, id := range bots {
			svc.RegisterBot(&bot.BotPlayer{ID: id, GameID: simgame.ID, Adapter: simgame.Adapter{}, Config: cfg})
		}
	}
}

// slowSimAdapter decides like simgame.Adapter after a second, so a bot turn is
// still in flight while the one before it lands (bot pacing is off in tests).
type slowSimAdapter struct{ simgame.Adapter }

func (a slowSimAdapter) Decide(s bot.BotGameState, me engine.PlayerID) (bot.BotMove, error) {
	time.Sleep(time.Second)
	return a.Adapter.Decide(s, me)
}

// registerSlowSimBots is registerSimBots with slowSimAdapter.
func registerSlowSimBots(bots []uuid.UUID) func(*runtime.Service) {
	return func(svc *runtime.Service) {
		cfg, _ := bot.ConfigFromProfile("easy")
		for _, id := range bots {
			svc.RegisterBot(&bot.BotPlayer{ID: id, GameID: simgame.ID, Adapter: slowSimAdapter{}, Config: cfg})
		}
	}
}

// seedPhaseGame seats humans, then bots, at a casual simgame session with no
// turn timeout, so nothing but a bot turn can move a bot's commit.
func seedPhaseGame(t *testing.T, st *store.PGStore, game simgame.Game, humans, bots int) (g restartGame, botIDs []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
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
		botIDs = append(botIDs, p.ID)
		seated = append(seated, p.ID)
	}
	room, err := st.CreateRoom(ctx, store.CreateRoomParams{
		Code: uuid.NewString()[:8], GameID: simgame.ID, OwnerID: seated[0], MaxPlayers: len(seated),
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
	state, err := game.Init(players)
	if err != nil {
		t.Fatalf("simgame Init: %v", err)
	}
	raw, _ := json.Marshal(state)
	g.session, err = st.CreateGameSession(ctx, room.ID, simgame.ID, raw, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	return g, botIDs
}

func pgCommits(t *testing.T, st *store.PGStore, sessionID uuid.UUID, phaseID int) []store.SimultaneousCommit {
	t.Helper()
	commits, err := st.ListSimultaneousCommits(context.Background(), sessionID, phaseID)
	if err != nil {
		t.Fatalf("ListSimultaneousCommits: %v", err)
	}
	return commits
}

func waitCommits(t *testing.T, st *store.PGStore, sessionID uuid.UUID, phaseID, want int, within time.Duration) []store.SimultaneousCommit {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		commits := pgCommits(t, st, sessionID, phaseID)
		if len(commits) >= want || time.Now().After(deadline) {
			if len(commits) != want {
				t.Fatalf("phase %d: %d commits, want %d", phaseID, len(commits), want)
			}
			return commits
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestRestart_PhaseBotsResume stops a game-server while the bots of a
// simultaneous phase are committing, one bot in and the other mid-turn, and
// starts a fresh one on the same Postgres and Redis. The session has no turn
// timeout, so without the startup recovery it would stall. The pending bot
// must commit its own pick on the new server, the bot that already committed
// must not commit again, and the game must play on to the end.
func TestRestart_PhaseBotsResume(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres and Redis containers")
	}
	ctx := context.Background()
	dsn := sharedtestutil.NewTestDB(t, sharedtestutil.AllMigrations(t)...)
	roleDSN := sharedtestutil.NewServiceDSN(t, dsn, sharedtestutil.RoleGame)
	rdb := sharedtestutil.NewTestRedisContainer(t)
	opt := asynq.RedisClientOpt{Addr: rdb.Options().Addr, DB: rdb.Options().DB}
	game := simgame.Game{Rounds: 2}
	reg := simRegistry{game: game}

	a := startGameServerWith(t, roleDSN, opt, reg, nil)
	g, bots := seedPhaseGame(t, a.st, game, 1, 2)
	human := g.humans[0]
	registerSlowSimBots(bots)(a.svc)
	a.svc.StartSession(ctx, g.session, a.hub, time.Minute)

	// The last ready vote wakes both bots. They commit one after the other,
	// each thinking for a second, so the second is still thinking when the
	// first commit lands.
	readyUp(t, a, g, human)
	first := waitCommits(t, a.st, g.session.ID, 0, 1, 10*time.Second)
	// The second bot's turn is a replay claimed a few store calls after the
	// first turn ends, so wait for it rather than check once.
	for deadline := time.Now().Add(time.Second); !runtime.BotTurnInFlight(a.svc, g.session.ID); {
		if time.Now().After(deadline) {
			t.Fatal("second bot turn not in flight before the restart")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n := len(pgCommits(t, a.st, g.session.ID, 0)); n != 1 {
		t.Fatalf("%d commits before the restart, want 1", n)
	}
	a.stop()

	b := startGameServerWith(t, roleDSN, opt, reg, registerSimBots(bots))

	// The pending bot commits on the new server; the human is still pending,
	// so the phase does not reveal.
	commits := waitCommits(t, b.st, g.session.ID, 0, 2, 10*time.Second)
	var committed []uuid.UUID
	for _, c := range commits {
		committed = append(committed, c.PlayerID)
		if c.FromTimer {
			t.Fatalf("bot %s got the deadline default, want its own pick", c.PlayerID)
		}
	}
	slices.SortFunc(committed, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	wantBots := slices.Clone(bots)
	slices.SortFunc(wantBots, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	if !slices.Equal(committed, wantBots) {
		t.Fatalf("committed %v, want both bots %v", committed, wantBots)
	}
	for _, c := range commits {
		if c.PlayerID == first[0].PlayerID && !c.CommittedAt.Equal(first[0].CommittedAt) {
			t.Fatalf("bot %s committed again after the restart", c.PlayerID)
		}
	}
	if s := sessionNow(t, b.st, g.session.ID); s.MoveCount != 0 {
		t.Fatalf("phase revealed without the human: move_count %d", s.MoveCount)
	}

	// The human's commit reveals the phase, and the bots play the next one
	// on the new server as the move endpoint wakes them.
	res, err := b.svc.ApplyMove(ctx, g.session.ID, human, map[string]any{"pick": float64(3)})
	if err != nil {
		t.Fatalf("human commit: %v", err)
	}
	b.svc.FireBots(ctx, b.hub, res)
	waitMoveCount(t, b.st, g.session.ID, 3, time.Second)
	waitCommits(t, b.st, g.session.ID, 3, 2, 10*time.Second)
	res, err = b.svc.ApplyMove(ctx, g.session.ID, human, map[string]any{"pick": float64(3)})
	if err != nil {
		t.Fatalf("human commit, round 2: %v", err)
	}
	if !res.IsOver {
		t.Fatal("game not over after two rounds")
	}

	// Each round recorded one move per player, in seat order: nobody
	// committed twice and nobody was skipped.
	moves, err := b.st.ListSessionMoves(ctx, g.session.ID, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	seats := append([]uuid.UUID{human}, bots...)
	var got []uuid.UUID
	for _, m := range moves {
		got = append(got, m.PlayerID)
	}
	if want := append(slices.Clone(seats), seats...); !slices.Equal(got, want) {
		t.Fatalf("moves by %v, want %v", got, want)
	}
}
