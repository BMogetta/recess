package runtime_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/testutil/simgame"
)

// restarted returns a fresh service on e's store, as after a game-server
// restart: no bot turn in flight and an empty bot registry, refilled with
// e's bots (a real game rebuilds them from its bot adapter).
func (e *simEnv) restarted(t *testing.T) *runtime.Service {
	t.Helper()
	svc := runtime.New(e.fs, &fakeRegistry{game: e.game}, nil, nil, nil)
	svc.SetTimer(&phaseTimer{})
	for _, id := range e.players {
		p, err := e.fs.GetPlayer(context.Background(), id)
		if err != nil {
			t.Fatalf("GetPlayer: %v", err)
		}
		if p.IsBot {
			cfg, _ := bot.ConfigFromProfile("easy")
			svc.RegisterBot(&bot.BotPlayer{ID: id, GameID: simgame.ID, Adapter: simgame.Adapter{}, Config: cfg})
		}
	}
	return svc
}

func (e *simEnv) commitCount(t *testing.T, phaseID int) int {
	t.Helper()
	commits, err := e.fs.ListSimultaneousCommits(context.Background(), e.session.ID, phaseID)
	if err != nil {
		t.Fatalf("ListSimultaneousCommits: %v", err)
	}
	return len(commits)
}

// A bot that committed before the restart does not commit again; the bot
// still pending commits its own pick on startup, not the deadline default,
// and its commit reveals the phase.
func TestResumeBotTurns_PhaseWakesOnlyPendingBots(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 1}, 1, 2)
	e.commit(t, 0, 3)
	e.commit(t, 1, 1)

	svc := e.restarted(t)
	svc.ResumeBotTurns(context.Background(), nil)

	deadline := time.Now().Add(10 * time.Second)
	for {
		gs, _ := e.state(t)
		if gs.FinishedAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pending bot did not commit after the restart: move_count %d", gs.MoveCount)
		}
		time.Sleep(50 * time.Millisecond)
	}
	waitPhaseBotsIdle(t, svc, e.session.ID)

	if got := movePlayers(e.moves(t)); !slices.Equal(got, e.players) {
		t.Fatalf("moves = %v, want one per player in seat order %v", got, e.players)
	}
	_, st := e.state(t)
	// The adapter picks 2; the deadline default would be 1.
	for i, want := range []float64{3, 1, 2} {
		if got := simgame.Score(st, e.pid(i)); got != want {
			t.Errorf("player %d score = %v, want %v", i, got, want)
		}
	}
}

// Every bot of the phase commits on startup while the human is still
// pending, and nothing else happens: the phase waits for the human.
func TestResumeBotTurns_PhaseBotsCommitWhileHumanPending(t *testing.T) {
	e := newSimEnv(t, simgame.Game{Rounds: 1}, 1, 2)

	svc := e.restarted(t)
	svc.ResumeBotTurns(context.Background(), nil)

	deadline := time.Now().Add(10 * time.Second)
	for e.commitCount(t, 0) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("bots did not commit after the restart: %d commits", e.commitCount(t, 0))
		}
		time.Sleep(50 * time.Millisecond)
	}
	waitPhaseBotsIdle(t, svc, e.session.ID)

	// A second startup (another replica) commits nothing more.
	other := e.restarted(t)
	other.ResumeBotTurns(context.Background(), nil)
	waitPhaseBotsIdle(t, other, e.session.ID)

	if n := e.commitCount(t, 0); n != 2 {
		t.Fatalf("commits = %d, want 2 (one per bot)", n)
	}
	if gs, _ := e.state(t); gs.MoveCount != 0 || gs.FinishedAt != nil {
		t.Fatalf("phase revealed without the human: move_count %d finished %v", gs.MoveCount, gs.FinishedAt != nil)
	}
	e.commit(t, 0, 3)
	if gs, _ := e.state(t); gs.FinishedAt == nil {
		t.Fatal("the human's commit did not reveal the phase")
	}
}

// A turn-based state with a human on the move wakes no bot, even with bots
// seated; a bot on the move is woken as before.
func TestResumeBotTurns_TurnBasedUnchanged(t *testing.T) {
	humanFirst := newSimEnv(t, simgame.Game{Rounds: 1, Roll: true}, 1, 1)
	svc := humanFirst.restarted(t)
	svc.ResumeBotTurns(context.Background(), nil)
	if runtime.BotTurnInFlight(svc, humanFirst.session.ID) {
		t.Fatal("bot woken while the human is on the move")
	}
	time.Sleep(100 * time.Millisecond)
	if gs, _ := humanFirst.state(t); gs.MoveCount != 0 {
		t.Fatalf("move_count = %d, want 0", gs.MoveCount)
	}

	botFirst := newSimEnv(t, simgame.Game{Rounds: 1, Roll: true}, 0, 2)
	svc = botFirst.restarted(t)
	svc.ResumeBotTurns(context.Background(), nil)
	deadline := time.Now().Add(10 * time.Second)
	for len(botFirst.moves(t)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the bot on the move did not roll after the restart")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if first := botFirst.moves(t)[0].PlayerID; first != botFirst.players[0] {
		t.Fatalf("first move by %s, want the roller %s", first, botFirst.players[0])
	}
	waitSessionIdle(t, botFirst, svc)
}

// waitSessionIdle waits until e's session is finished and no bot turn is in
// flight, so the test does not end with a goroutine still writing.
func waitSessionIdle(t *testing.T, e *simEnv, svc *runtime.Service) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		gs, _ := e.state(t)
		if gs.FinishedAt != nil && !runtime.BotTurnInFlight(svc, e.session.ID) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s not finished: move_count %d", e.session.ID, gs.MoveCount)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
