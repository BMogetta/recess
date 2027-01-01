package runner

import (
	"context"
	"testing"
	"time"

	botpkg "github.com/recess/game-server/internal/bot"
)

// pacedView is a session whose turn started at start with a timeout of
// timeoutSecs (none when zero).
func pacedView(start time.Time, moveCount, timeoutSecs int) sessionView {
	var v sessionView
	v.Session.MoveCount = moveCount
	v.Session.LastMoveAt = start
	if timeoutSecs > 0 {
		v.Session.TurnTimeoutSecs = &timeoutSecs
	}
	return v
}

func TestMoveWait_HumanAtTableLandsWithinRange(t *testing.T) {
	r := &Runner{pacing: botpkg.DefaultPacing, humanAtTable: true}
	start := time.Unix(1_000, 0)
	decided := start.Add(300 * time.Millisecond) // the search time counts inside the delay
	for range 200 {
		wait := r.moveWait(pacedView(start, 3, 120), start, decided)
		if lands := decided.Add(wait).Sub(start); lands < 5*time.Second || lands > 10*time.Second {
			t.Fatalf("move lands %v after the turn start, want [5s, 10s]", lands)
		}
	}
}

func TestMoveWait_BotsOnlyIsZero(t *testing.T) {
	r := &Runner{pacing: botpkg.DefaultPacing, humanAtTable: false}
	start := time.Unix(1_000, 0)
	if wait := r.moveWait(pacedView(start, 3, 120), start, start); wait != 0 {
		t.Fatalf("wait = %v against bots, want 0", wait)
	}
}

func TestMoveWait_CappedBeforeTheDeadline(t *testing.T) {
	r := &Runner{pacing: botpkg.Pacing{Min: 9 * time.Second, Max: 10 * time.Second}, humanAtTable: true}
	start := time.Unix(1_000, 0)
	// A 10 s turn: the move must land by 8 s, whatever the draw.
	for range 50 {
		wait := r.moveWait(pacedView(start, 3, 10), start, start.Add(time.Second))
		if want := 7 * time.Second; wait != want {
			t.Fatalf("wait = %v, want %v", wait, want)
		}
	}
	// Decided after the latest landing time: the move goes at once.
	if wait := r.moveWait(pacedView(start, 3, 10), start, start.Add(9*time.Second)); wait != 0 {
		t.Fatalf("wait = %v past the cap, want 0", wait)
	}
}

func TestTurnStart_KeptForTheSameTurn(t *testing.T) {
	r := &Runner{}
	clock := time.Unix(1_000, 0)
	first := r.turnStart(pacedView(clock, 4, 30), clock)
	again := r.turnStart(pacedView(clock, 4, 30), clock.Add(3*time.Second))
	if !again.Equal(first) {
		t.Fatalf("a retried turn restarted its pacing: %v, want %v", again, first)
	}
	next := r.turnStart(pacedView(clock.Add(5*time.Second), 5, 30), clock.Add(6*time.Second))
	if !next.Equal(clock.Add(6 * time.Second)) {
		t.Fatalf("a new turn kept the old start: %v", next)
	}
}

// pacedGame plays one fake game with default pacing and returns the waits
// the bot asked for, without sleeping.
func pacedGame(t *testing.T, opponentIsBot bool) (*fakeAPI, []time.Duration) {
	t.Helper()
	f := newFakeAPI(t)
	f.opponentIsBot = opponentIsBot
	srv := f.start()
	r := newFakeRunner(t, f, srv)
	r.pacing = botpkg.DefaultPacing
	var waits []time.Duration
	r.sleep = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("game failed: %v", err)
	}
	return f, waits
}

func TestPacing_AgainstAHumanEveryMoveWaits(t *testing.T) {
	f, waits := pacedGame(t, false)
	if f.count("room_players") != 1 {
		t.Errorf("room players read %d times, want once per game", f.count("room_players"))
	}
	f.mu.Lock()
	moves := f.moveCalls
	f.mu.Unlock()
	if len(waits) != moves || moves == 0 {
		t.Fatalf("%d paced waits for %d moves", len(waits), moves)
	}
	for _, w := range waits {
		// The search of an easy bot takes at most a second.
		if w < 4*time.Second || w > 10*time.Second {
			t.Errorf("wait %v outside the pacing range", w)
		}
	}
}

func TestPacing_AgainstABotNoWait(t *testing.T) {
	_, waits := pacedGame(t, true)
	if len(waits) != 0 {
		t.Fatalf("bot against bot waited %v", waits)
	}
}

func TestSleepCtx_WaitsFullDuration(t *testing.T) {
	start := time.Now()
	if err := sleepCtx(context.Background(), 50*time.Millisecond); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Errorf("returned early: %v", elapsed)
	}
}

func TestSleepCtx_ReturnsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- sleepCtx(ctx, 5*time.Second)
	}()

	// Cancel after a short while and ensure sleepCtx unblocks promptly.
	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Error("expected ctx error, got nil")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("sleepCtx did not return within 500ms of cancel")
	}
}

func TestSleepCtx_ZeroDuration_ReturnsImmediately(t *testing.T) {
	start := time.Now()
	if err := sleepCtx(context.Background(), 0); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Millisecond {
		t.Errorf("zero duration should return instantly, took %v", elapsed)
	}
}
