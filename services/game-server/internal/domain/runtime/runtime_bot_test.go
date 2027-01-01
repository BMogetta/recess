package runtime_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
)

// --- helpers -----------------------------------------------------------------

func newRuntimeWithStore(t *testing.T) (*runtime.Service, *testutil.FakeStore) {
	t.Helper()
	fs := testutil.NewFakeStore()
	reg := &fakeRegistry{game: &stubTicTacToe{}}
	svc := runtime.New(fs, reg, nil, nil, nil)
	return svc, fs
}

// stubTicTacToe is a minimal game that always returns a non-terminal state.
type stubTicTacToe struct{}

func (g *stubTicTacToe) ID() string      { return "tictactoe" }
func (g *stubTicTacToe) Name() string    { return "TicTacToe" }
func (g *stubTicTacToe) MinPlayers() int { return 2 }
func (g *stubTicTacToe) MaxPlayers() int { return 2 }
func (g *stubTicTacToe) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (g *stubTicTacToe) ValidateMove(_ engine.GameState, _ engine.Move) error { return nil }
func (g *stubTicTacToe) ApplyMove(s engine.GameState, _ engine.Move) (engine.GameState, error) {
	return s, nil
}
func (g *stubTicTacToe) IsOver(_ engine.GameState) (bool, engine.Result) {
	return false, engine.Result{}
}

func makeBotPlayer(t *testing.T, id uuid.UUID) *bot.BotPlayer {
	t.Helper()
	adapter, err := botadapter.New("tictactoe")
	if err != nil {
		t.Fatalf("botadapter.New: %v", err)
	}
	cfg, _ := bot.ConfigFromProfile("easy")
	return &bot.BotPlayer{
		ID:      id,
		GameID:  "tictactoe",
		Adapter: adapter,
		Config:  cfg,
		Search:  mcts.Search,
	}
}

func makeActiveSession(t *testing.T, fs *testutil.FakeStore, playerID uuid.UUID) store.GameSession {
	t.Helper()
	ctx := context.Background()

	owner, _ := fs.CreatePlayer(ctx, "alice")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code:       "TEST0001",
		GameID:     "tictactoe",
		OwnerID:    owner.ID,
		MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, owner.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, playerID, 1)

	// Use the real tictactoe game to generate a valid initial state.
	game := &tictactoe.TicTacToe{}
	players := []engine.Player{
		{ID: engine.PlayerID(owner.ID.String())},
		{ID: engine.PlayerID(playerID.String())},
	}
	initState, err := game.Init(players)
	if err != nil {
		t.Fatalf("tictactoe Init: %v", err)
	}
	// Override current player to be the bot.
	initState.CurrentPlayerID = engine.PlayerID(playerID.String())

	stateBytes, _ := json.Marshal(initState)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	return session
}

// --- botRegistry tests -------------------------------------------------------

func TestRegisterAndUnregisterBot(t *testing.T) {
	svc, _ := newRuntimeWithStore(t)

	botID := uuid.New()
	bp := makeBotPlayer(t, botID)

	svc.RegisterBot(bp)
	// If MaybeFireBot does NOT panic, the bot is registered.
	// We verify via unregister — after unregistering, MaybeFireBot is a no-op.
	svc.UnregisterBot(botID)
	// No assertion needed beyond no panic — registry is unexported.
}

func TestRegisterBot_OverwritesExisting(t *testing.T) {
	svc, _ := newRuntimeWithStore(t)

	botID := uuid.New()
	bp1 := makeBotPlayer(t, botID)
	bp2 := makeBotPlayer(t, botID)

	svc.RegisterBot(bp1)
	svc.RegisterBot(bp2) // should not panic or deadlock
	svc.UnregisterBot(botID)
}

func TestUnregisterBot_NonExistentIsNoop(t *testing.T) {
	svc, _ := newRuntimeWithStore(t)
	// Unregistering an ID that was never registered must not panic.
	svc.UnregisterBot(uuid.New())
}

// --- MaybeFireBot tests ------------------------------------------------------

func TestMaybeFireBot_NoopWhenBotNotRegistered(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)

	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)

	// The player is neither registered nor a bot row in the store, so
	// MaybeFireBot returns without claiming a turn.
	svc.MaybeFireBot(context.Background(), nil, session.ID, botID)
	if runtime.BotTurnInFlight(svc, session.ID) {
		t.Fatal("a bot turn started for a player that is not a bot")
	}
	if got := moveCount(t, fs, session.ID); got != 0 {
		t.Errorf("expected move_count 0 for an unregistered bot, got %d", got)
	}
}

// positionWatcher counts how often the bot turn looks at the position, which
// it does only after the session and turn guards let it through.
type positionWatcher struct {
	bot.BotAdapter
	looks atomic.Int32
}

func (w *positionWatcher) IsTerminal(s bot.BotGameState) bool {
	w.looks.Add(1)
	return w.BotAdapter.IsTerminal(s)
}

// expectNoBotTurn registers bp, fires its turn and waits until the turn has
// ended, then fails if the turn got past the guards. Waiting on the claim
// (MaybeFireBot takes it before it returns, the turn releases it last) makes
// the negative assertion see the turn's final effect instead of racing it.
func expectNoBotTurn(t *testing.T, svc *runtime.Service, bp *bot.BotPlayer, sessionID uuid.UUID) {
	t.Helper()
	w := &positionWatcher{BotAdapter: bp.Adapter}
	bp.Adapter = w
	svc.RegisterBot(bp)
	svc.MaybeFireBot(context.Background(), nil, sessionID, bp.ID)
	deadline := time.Now().Add(5 * time.Second)
	for runtime.BotTurnInFlight(svc, sessionID) {
		if time.Now().After(deadline) {
			t.Fatal("bot turn still in flight after 5s")
		}
		time.Sleep(time.Millisecond)
	}
	if n := w.looks.Load(); n != 0 {
		t.Errorf("bot turn went past the guards and read the position %d time(s)", n)
	}
}

func TestMaybeFireBot_NoopWhenSessionFinished(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)

	// Mark session as finished before firing bot.
	_ = fs.FinishSession(ctx, session.ID)

	// Must not play a turn on a finished session.
	expectNoBotTurn(t, svc, makeBotPlayer(t, botID), session.ID)

	// Move count must still be 0.
	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.MoveCount != 0 {
		t.Errorf("expected move_count 0 on finished session, got %d", refetched.MoveCount)
	}
}

func TestMaybeFireBot_NoopWhenSessionSuspended(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)

	_ = fs.SuspendSession(ctx, session.ID, "test")

	expectNoBotTurn(t, svc, makeBotPlayer(t, botID), session.ID)

	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.MoveCount != 0 {
		t.Errorf("expected move_count 0 on suspended session, got %d", refetched.MoveCount)
	}
}

func TestMaybeFireBot_NoopWhenNotBotsTurn(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	botID := uuid.New()
	otherPlayerID := uuid.New()

	// Create session where the current player is NOT the bot.
	owner, _ := fs.CreatePlayer(ctx, "alice")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code:       "TEST0002",
		GameID:     "tictactoe",
		OwnerID:    owner.ID,
		MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, owner.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, botID, 1)

	// Current player is otherPlayerID, not botID.
	state := engine.GameState{
		CurrentPlayerID: engine.PlayerID(otherPlayerID.String()),
		Data:            map[string]any{},
	}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)

	expectNoBotTurn(t, svc, makeBotPlayer(t, botID), session.ID)

	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.MoveCount != 0 {
		t.Errorf("expected move_count 0 when not bot's turn, got %d", refetched.MoveCount)
	}
}

func TestMaybeFireBot_FiresMove(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)

	bp := makeBotPlayer(t, botID)
	svc.RegisterBot(bp)

	svc.MaybeFireBot(ctx, nil, session.ID, botID)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		refetched, err := fs.GetGameSession(ctx, session.ID)
		t.Logf("move_count=%d err=%v", refetched.MoveCount, err)
		if refetched.MoveCount > 0 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}

	t.Error("expected bot to apply a move within 3s")
}

// TestMaybeFireBot_RefiresWhenBotStaysCurrent guards the rootaccess "bot wins
// the round, starts the next one" bug. If the state returned by ApplyMove
// still has the bot as current player (e.g. because resolveRound made the
// bot first in the next round), MaybeFireBot must re-fire itself —
// otherwise nothing wakes the bot until the turn timer fires (~60s later).
func TestMaybeFireBot_RefiresWhenBotStaysCurrent(t *testing.T) {
	fs := testutil.NewFakeStore()
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)

	// Game that returns the bot as current for the first move, then a
	// different player on subsequent moves (to keep the test bounded).
	stub := &staysCurrentGame{
		botID:   engine.PlayerID(botID.String()),
		humanID: engine.PlayerID(uuid.New().String()),
	}
	reg := &fakeRegistry{game: stub}
	svc := runtime.New(fs, reg, nil, nil, nil)

	bp := makeBotPlayer(t, botID)
	svc.RegisterBot(bp)

	svc.MaybeFireBot(context.Background(), nil, session.ID, botID)

	// Two moves should land — one from the initial call, one from the
	// recursive re-fire when the state still named the bot as current.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		refetched, _ := fs.GetGameSession(context.Background(), session.ID)
		if refetched.MoveCount >= 2 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}

	refetched, _ := fs.GetGameSession(context.Background(), session.ID)
	t.Errorf("expected >= 2 moves (bot re-fires when it stays current); got %d", refetched.MoveCount)
}

// staysCurrentGame keeps the same bot as current for the first ApplyMove,
// then hands off to a human. This mimics rootaccess's round-transition
// behaviour without pulling in the full game engine.
type staysCurrentGame struct {
	botID, humanID engine.PlayerID
	calls          int
}

func (g *staysCurrentGame) ID() string      { return "tictactoe" }
func (g *staysCurrentGame) Name() string    { return "TicTacToe" }
func (g *staysCurrentGame) MinPlayers() int { return 2 }
func (g *staysCurrentGame) MaxPlayers() int { return 2 }
func (g *staysCurrentGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (g *staysCurrentGame) ValidateMove(_ engine.GameState, _ engine.Move) error { return nil }
func (g *staysCurrentGame) ApplyMove(s engine.GameState, _ engine.Move) (engine.GameState, error) {
	g.calls++
	if g.calls == 1 {
		s.CurrentPlayerID = g.botID
	} else {
		s.CurrentPlayerID = g.humanID
	}
	return s, nil
}
func (g *staysCurrentGame) IsOver(_ engine.GameState) (bool, engine.Result) {
	return false, engine.Result{}
}

// makeSessionWithBotRow creates a bot player row and a session in mode where
// it is the bot's turn, without registering the bot in the runtime: what a
// replica sees after a restart, or when another replica handled add-bot.
func makeSessionWithBotRow(t *testing.T, fs *testutil.FakeStore, username, profile string, mode store.SessionMode) (store.Player, store.GameSession) {
	t.Helper()
	ctx := context.Background()
	botRow, err := fs.CreateBotPlayer(ctx, username, profile)
	if err != nil {
		t.Fatal(err)
	}
	session := makeActiveSession(t, fs, botRow.ID)
	if mode != store.SessionModeCasual {
		s := fs.Sessions[session.ID]
		s.Mode = mode
		fs.Sessions[session.ID] = s
		session.Mode = mode
	}
	return botRow, session
}

func waitForMoves(fs *testutil.FakeStore, sessionID uuid.UUID, want int, within time.Duration) int {
	deadline := time.Now().Add(within)
	for {
		got, _ := fs.GetGameSession(context.Background(), sessionID)
		if got.MoveCount >= want || time.Now().After(deadline) {
			return got.MoveCount
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// The registry is in memory. A room bot whose replica restarted (or whose
// add went to another replica) must still play, rebuilt from its player row.
func TestMaybeFireBot_RebuildsUnregisteredRoomBot(t *testing.T) {
	for _, tc := range []struct{ username, profile string }{
		{"bot:easy:abcd1234", "easy"},
		{"bot:hard:abcd5678", ""}, // added before bot_profile was written
	} {
		svc, fs := newRuntimeWithStore(t)
		botRow, session := makeSessionWithBotRow(t, fs, tc.username, tc.profile, store.SessionModeCasual)

		svc.MaybeFireBot(context.Background(), nil, session.ID, botRow.ID)

		if got := waitForMoves(fs, session.ID, 1, 4*time.Second); got == 0 {
			t.Errorf("%s: the unregistered room bot never moved", tc.username)
		}
	}
}

// Ranked bots are bot-runner API clients. The server must not play their
// turns as well.
func TestMaybeFireBot_LeavesRankedBotsToBotRunner(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	botRow, session := makeSessionWithBotRow(t, fs, "bot_easy_1", "easy", store.SessionModeRanked)

	svc.MaybeFireBot(context.Background(), nil, session.ID, botRow.ID)

	if got := waitForMoves(fs, session.ID, 1, 2500*time.Millisecond); got != 0 {
		t.Errorf("the server played %d moves for a bot-runner bot", got)
	}
}
