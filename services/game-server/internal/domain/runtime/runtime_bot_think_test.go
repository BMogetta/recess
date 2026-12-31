package runtime_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/testutil"
)

// gatedSearch is a bot SearchFunc that counts its calls and blocks each one
// until release is closed, so a test controls the bot's think window.
type gatedSearch struct {
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func newGatedSearch() *gatedSearch {
	return &gatedSearch{entered: make(chan struct{}, 8), release: make(chan struct{})}
}

func (g *gatedSearch) search(_ context.Context, root bot.BotGameState, _ engine.PlayerID, a bot.BotAdapter, _ bot.BotConfig) (bot.BotMove, error) {
	g.calls.Add(1)
	g.entered <- struct{}{}
	<-g.release
	moves := a.ValidMoves(root)
	if len(moves) == 0 {
		return "", bot.ErrNoMoves
	}
	return moves[0], nil
}

// handsOffGame passes the turn to the human after every move, so a bot plays
// exactly one move per turn. The first rejectFirst moves are invalid.
type handsOffGame struct {
	humanID     engine.PlayerID
	rejectFirst int32
	validations atomic.Int32
}

func (g *handsOffGame) ID() string      { return "tictactoe" }
func (g *handsOffGame) Name() string    { return "TicTacToe" }
func (g *handsOffGame) MinPlayers() int { return 2 }
func (g *handsOffGame) MaxPlayers() int { return 2 }
func (g *handsOffGame) Init(players []engine.Player) (engine.GameState, error) {
	return engine.GameState{CurrentPlayerID: players[0].ID, Data: map[string]any{}}, nil
}
func (g *handsOffGame) ValidateMove(_ engine.GameState, _ engine.Move) error {
	if g.validations.Add(1) <= g.rejectFirst {
		return errors.New("rejected by test")
	}
	return nil
}
func (g *handsOffGame) ApplyMove(s engine.GameState, _ engine.Move) (engine.GameState, error) {
	s.CurrentPlayerID = g.humanID
	return s, nil
}
func (g *handsOffGame) IsOver(_ engine.GameState) (bool, engine.Result) {
	return false, engine.Result{}
}

func waitEntered(t *testing.T, g *gatedSearch) {
	t.Helper()
	select {
	case <-g.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("the bot never started thinking")
	}
}

// A pause and resume inside the bot's think window wakes the bot again. That
// wake must not start a second think for the same turn (#465).
func TestWakeBot_PauseResumeDuringThinkStartsOneThink(t *testing.T) {
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	game := &handsOffGame{humanID: engine.PlayerID(uuid.New().String())}
	svc := runtime.New(fs, &fakeRegistry{game: game}, nil, nil, nil)

	gate := newGatedSearch()
	bp := makeBotPlayer(t, botID)
	bp.Search = gate.search
	svc.RegisterBot(bp)

	svc.MaybeFireBot(ctx, nil, session.ID, botID)
	waitEntered(t, gate)

	if err := fs.SuspendSession(ctx, session.ID, "pause_vote"); err != nil {
		t.Fatal(err)
	}
	if err := fs.ResumeSession(ctx, session.ID); err != nil {
		t.Fatal(err)
	}
	svc.WakeBot(ctx, nil, session.ID)

	// Give a second think, if one was started, time to reach the search.
	time.Sleep(300 * time.Millisecond)
	close(gate.release)

	if got := waitForMoves(fs, session.ID, 1, 4*time.Second); got != 1 {
		t.Fatalf("move_count = %d, want 1", got)
	}
	// Let any follow-up wake run to completion before counting.
	time.Sleep(300 * time.Millisecond)
	if got := gate.calls.Load(); got != 1 {
		t.Errorf("bot thought %d times for one turn, want 1", got)
	}
}

// A wake that arrives while the bot is thinking is held, not dropped: when the
// think ends without a move, the bot is woken again and plays its turn.
func TestWakeBot_DuringThinkIsReplayedWhenTheThinkFails(t *testing.T) {
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	botID := uuid.New()
	session := makeActiveSession(t, fs, botID)
	game := &handsOffGame{humanID: engine.PlayerID(uuid.New().String()), rejectFirst: 1}
	svc := runtime.New(fs, &fakeRegistry{game: game}, nil, nil, nil)

	gate := newGatedSearch()
	bp := makeBotPlayer(t, botID)
	bp.Search = gate.search
	svc.RegisterBot(bp)

	svc.MaybeFireBot(ctx, nil, session.ID, botID)
	waitEntered(t, gate)
	svc.WakeBot(ctx, nil, session.ID)
	close(gate.release)

	if got := waitForMoves(fs, session.ID, 1, 6*time.Second); got != 1 {
		t.Fatalf("move_count = %d, want 1 (the held wake was lost)", got)
	}
	if got := gate.calls.Load(); got != 2 {
		t.Errorf("bot thought %d times, want 2 (rejected move, then the replayed wake)", got)
	}
}
