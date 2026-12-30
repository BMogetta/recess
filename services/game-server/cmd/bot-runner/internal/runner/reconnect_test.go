package runner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func fastRedial(t *testing.T) {
	oldAttempts, oldBase, oldMax := redialAttempts, redialBaseDelay, redialMaxDelay
	redialAttempts, redialBaseDelay, redialMaxDelay = 4, 10*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { redialAttempts, redialBaseDelay, redialMaxDelay = oldAttempts, oldBase, oldMax })
}

func assertGameOver(t *testing.T, f *fakeAPI) {
	t.Helper()
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}

// ws-gateway closes a socket whose access token expired with 4001. Mid-game
// the bot must log in again, redial the room socket and finish the game.
func TestBackfill_RoomSocketClosedWithTokenExpiredReconnects(t *testing.T) {
	shortPoll(t)
	fastRedial(t)
	f := newFakeAPI(t)
	f.closeRoomAfter = 1
	f.closeRoomCode = closeTokenExpired
	f.humanDelay = 150 * time.Millisecond // leave time for the redial
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	assertGameOver(t, f)
	if got := f.count("room"); got != 2 {
		t.Errorf("room socket handshakes = %d, want 2 (the original and one reconnection); trace %v", got, f.traceCopy())
	}
}

// 4003 means the socket's session was revoked: its token is dead, so the
// redial must come from a fresh login.
func TestBackfill_RoomSocketClosedWithSessionRevokedLogsInBeforeRedial(t *testing.T) {
	shortPoll(t)
	fastRedial(t)
	f := newFakeAPI(t)
	f.closeRoomAfter = 1
	f.closeRoomCode = closeSessionRevoked
	f.humanDelay = 150 * time.Millisecond
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	assertGameOver(t, f)
	trace := f.traceCopy()
	rooms := 0
	for i, step := range trace {
		if step != "room" {
			continue
		}
		rooms++
		if rooms == 2 && (i == 0 || trace[i-1] != "login") {
			t.Fatalf("the redial was not preceded by a login: %v", trace)
		}
	}
	if rooms != 2 {
		t.Fatalf("room socket handshakes = %d, want 2; trace %v", rooms, trace)
	}
}

// Autonomous mode used to dial one player socket and reuse it for every
// game: once the gateway closed it at token expiry the bot never played
// again. A socket closed while queued must give way to a new one.
func TestRun_PlayerSocketClosedWhileQueuedRedialsAndPlays(t *testing.T) {
	shortPoll(t)
	fastRedial(t)
	f := newFakeAPI(t)
	f.closePlayerOnFirstJoin = closeTokenExpired
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	ctx, cancel := context.WithTimeout(context.Background(), backfillGameLimit)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, 2) }()

	select {
	case <-f.gameOver:
	case <-ctx.Done():
		t.Fatalf("no game finished; trace %v", f.traceCopy())
	}
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run: %v", err)
	}
	if got := f.count("player"); got < 2 {
		t.Errorf("player socket handshakes = %d, want a new socket after the close; trace %v", got, f.traceCopy())
	}
	f.mu.Lock()
	leaves := f.leaves
	f.mu.Unlock()
	if leaves < 1 {
		t.Error("the bot did not leave the queue after its socket dropped")
	}
}

func TestCloseCode(t *testing.T) {
	if got := closeCode(&websocket.CloseError{Code: closeTokenExpired}); got != closeTokenExpired {
		t.Errorf("closeCode = %d", got)
	}
	if got := closeCode(errors.New("eof")); got != 0 {
		t.Errorf("closeCode of a plain error = %d, want 0", got)
	}
}
