package runtime_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/testutil"
)

// relayGame hands the turn to nextPlayer[mover] after every move, accepts
// every move and never ends.
type relayGame struct {
	nextPlayer map[engine.PlayerID]engine.PlayerID
}

func (g *relayGame) ID() string      { return "tictactoe" }
func (g *relayGame) Name() string    { return "TicTacToe" }
func (g *relayGame) MinPlayers() int { return 2 }
func (g *relayGame) MaxPlayers() int { return 2 }
func (g *relayGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (g *relayGame) ValidateMove(_ engine.GameState, _ engine.Move) error { return nil }
func (g *relayGame) ApplyMove(s engine.GameState, m engine.Move) (engine.GameState, error) {
	s.CurrentPlayerID = g.nextPlayer[m.PlayerID]
	return s, nil
}
func (g *relayGame) IsOver(_ engine.GameState) (bool, engine.Result) {
	return false, engine.Result{}
}

// steppedSearch holds the Nth think until releases[N] is closed. Thinks past
// the last release find no move, so a test counts only the thinks it planned.
type steppedSearch struct {
	calls    atomic.Int32
	entered  chan struct{}
	releases []chan struct{}
}

func newSteppedSearch(thinks int) *steppedSearch {
	s := &steppedSearch{entered: make(chan struct{}, thinks)}
	for range thinks {
		s.releases = append(s.releases, make(chan struct{}))
	}
	return s
}

func (s *steppedSearch) search(_ context.Context, root bot.BotGameState, _ engine.PlayerID, a bot.BotAdapter, _ bot.BotConfig) (bot.BotMove, error) {
	n := int(s.calls.Add(1)) - 1
	if n >= len(s.releases) {
		return "", bot.ErrNoMoves
	}
	s.entered <- struct{}{}
	<-s.releases[n]
	moves := a.ValidMoves(root)
	if len(moves) == 0 {
		return "", bot.ErrNoMoves
	}
	return moves[0], nil
}

func (s *steppedSearch) waitThinking(t *testing.T, n int) {
	t.Helper()
	for range n {
		select {
		case <-s.entered:
		case <-time.After(3 * time.Second):
			t.Fatal("the bot never started thinking")
		}
	}
}

// waitBotsIdle waits until at least minThinks thinks started and no service
// has a bot turn in flight for sessionID, so every move they would apply has
// been applied or dropped.
func waitBotsIdle(t *testing.T, s *steppedSearch, minThinks int, sessionID uuid.UUID, svcs ...*runtime.Service) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		idle := int(s.calls.Load()) >= minThinks
		for _, svc := range svcs {
			idle = idle && !runtime.BotTurnInFlight(svc, sessionID)
		}
		if idle {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("bot turns did not finish")
}

func moveCount(t *testing.T, fs *testutil.FakeStore, sessionID uuid.UUID) int {
	t.Helper()
	got, err := fs.GetGameSession(context.Background(), sessionID)
	if err != nil {
		t.Fatal(err)
	}
	return got.MoveCount
}

// The turn ends while the bot thinks (its timer plays for it), the human
// moves, and the turn is the bot's again. The move computed for the first
// turn must not land on the new one (#577), and the bot still plays the new
// turn when woken.
func TestBotTurn_MoveForAnEndedTurnIsDropped(t *testing.T) {
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	var humanID uuid.UUID
	players, err := fs.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range players {
		if p.PlayerID != botID {
			humanID = p.PlayerID
		}
	}
	botPID, humanPID := engine.PlayerID(botID.String()), engine.PlayerID(humanID.String())
	game := &relayGame{nextPlayer: map[engine.PlayerID]engine.PlayerID{botPID: humanPID, humanPID: botPID}}
	svc := runtime.New(fs, &fakeRegistry{game: game}, nil, nil, nil)

	gate := newSteppedSearch(2)
	bp := makeBotPlayer(t, botID)
	bp.Search = gate.search
	svc.RegisterBot(bp)

	svc.MaybeFireBot(ctx, nil, session.ID, botID)
	gate.waitThinking(t, 1)

	// The turn moves on twice while the bot thinks and comes back to it.
	if _, err := svc.ApplyMove(ctx, session.ID, botID, map[string]any{"cell": 0}); err != nil {
		t.Fatalf("move standing in for the turn timer: %v", err)
	}
	if _, err := svc.ApplyMove(ctx, session.ID, humanID, map[string]any{"cell": 1}); err != nil {
		t.Fatalf("human move: %v", err)
	}
	close(gate.releases[0])
	waitBotsIdle(t, gate, 1, session.ID, svc)

	if got := moveCount(t, fs, session.ID); got != 2 {
		t.Fatalf("move_count = %d, want 2 (the bot's move for an ended turn was applied)", got)
	}

	// The wake a human move handler sends: the bot plays the current turn.
	close(gate.releases[1])
	svc.MaybeFireBot(ctx, nil, session.ID, botID)
	waitBotsIdle(t, gate, 2, session.ID, svc)
	if got := moveCount(t, fs, session.ID); got != 3 {
		t.Errorf("move_count = %d, want 3 (the bot did not play the current turn)", got)
	}
}

// Two replicas wake the same bot turn and think on it. The first move lands;
// the second, computed for the same turn, is dropped even though the bot
// kept the turn after the first.
func TestBotTurn_TwoReplicasWakingOneTurnApplyOneMove(t *testing.T) {
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	botPID := engine.PlayerID(botID.String())
	game := &relayGame{nextPlayer: map[engine.PlayerID]engine.PlayerID{botPID: botPID}}

	gate := newSteppedSearch(2)
	var svcs []*runtime.Service
	for range 2 {
		svc := runtime.New(fs, &fakeRegistry{game: game}, nil, nil, nil)
		bp := makeBotPlayer(t, botID)
		bp.Search = gate.search
		svc.RegisterBot(bp)
		svc.MaybeFireBot(ctx, nil, session.ID, botID)
		svcs = append(svcs, svc)
	}
	gate.waitThinking(t, 2)

	// One replica commits first. Its follow-up think finds no move (third
	// think), so the session waits on the other replica's move alone.
	close(gate.releases[0])
	if got := waitForMoves(fs, session.ID, 1, 4*time.Second); got != 1 {
		t.Fatalf("move_count = %d, want 1 after the first replica's move", got)
	}
	close(gate.releases[1])
	waitBotsIdle(t, gate, 3, session.ID, svcs...)

	if got := moveCount(t, fs, session.ID); got != 1 {
		t.Errorf("move_count = %d, want 1 (both replicas applied a move for the same turn)", got)
	}
}
