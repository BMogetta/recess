package hub

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	sharedws "github.com/recess/shared/ws"
)

func TestDrainSchedule_SpreadsOneClosePerSlot(t *testing.T) {
	const window = 10 * time.Second
	for _, r := range []float64{0, 0.5, 0.999} {
		offsets := drainSchedule(4, window, func() float64 { return r })
		slot := window / 4
		for i, off := range offsets {
			lo := slot * time.Duration(i)
			if off < lo || off >= lo+slot {
				t.Fatalf("rnd %v: offset %d = %v, want in [%v, %v)", r, i, off, lo, lo+slot)
			}
		}
	}
}

func TestDrainSchedule_Ascending(t *testing.T) {
	vals := []float64{0.9, 0.1, 0.8, 0.2, 0.7}
	i := 0
	offsets := drainSchedule(len(vals), time.Second, func() float64 { v := vals[i]; i++; return v })
	for j := 1; j < len(offsets); j++ {
		if offsets[j] < offsets[j-1] {
			t.Fatalf("offsets not ascending: %v", offsets)
		}
	}
}

func TestDrainSchedule_EmptyOrNoWindow(t *testing.T) {
	if got := drainSchedule(0, time.Second, func() float64 { return 0.5 }); len(got) != 0 {
		t.Fatalf("n=0: got %v", got)
	}
	for _, off := range drainSchedule(3, 0, func() float64 { return 0.5 }) {
		if off != 0 {
			t.Fatalf("zero window should close at once, got %v", off)
		}
	}
}

// closeCodeOf waits for c's send channel to close and returns the close code
// WritePump would send.
func closeCodeOf(t *testing.T, c *Client, within time.Duration) int {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case _, open := <-c.send:
			if !open {
				c.closeMu.Lock()
				defer c.closeMu.Unlock()
				return c.closeCode
			}
		case <-deadline:
			t.Fatal("client was not closed")
			return 0
		}
	}
}

func TestDrain_ClosesEveryClientWithServiceRestartOverTheWindow(t *testing.T) {
	h := New(nil)
	roomID := uuid.New()
	var clients []*Client
	for range 5 {
		c := newTestClient(h, roomID, uuid.New(), false)
		h.SubscribeRoom(roomID, c)
		h.SubscribePlayer(c.PlayerID, c)
		clients = append(clients, c)
	}

	const window = 300 * time.Millisecond
	start := time.Now()
	h.Drain(context.Background(), window)
	elapsed := time.Since(start)

	if !h.Draining() {
		t.Fatal("hub should report draining")
	}
	for i, c := range clients {
		if code := closeCodeOf(t, c, time.Second); code != sharedws.CloseServiceRestart {
			t.Fatalf("client %d closed with %d, want %d", i, code, sharedws.CloseServiceRestart)
		}
	}
	// The last close lands in the last slot, so the closes took most of
	// the window instead of happening at once.
	if elapsed < window*4/5 {
		t.Fatalf("drain took %v, want the closes spread over ~%v", elapsed, window)
	}
	if elapsed > window+time.Second {
		t.Fatalf("drain took %v, want it to end shortly after the window", elapsed)
	}
}

func TestDrain_CancelClosesTheRestAtOnce(t *testing.T) {
	h := New(nil)
	var clients []*Client
	for range 3 {
		c := newTestClient(h, uuid.Nil, uuid.New(), false)
		h.SubscribePlayer(c.PlayerID, c)
		clients = append(clients, c)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	h.Drain(ctx, time.Hour)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancelled drain took %v", elapsed)
	}
	for i, c := range clients {
		if code := closeCodeOf(t, c, time.Second); code != sharedws.CloseServiceRestart {
			t.Fatalf("client %d closed with %d", i, code)
		}
	}
}

// A handshake that passed the draining check just before Drain started
// registers after the closes went out; Drain must still close it.
func TestDrain_ClosesSocketsThatRegisterLate(t *testing.T) {
	h := New(nil)
	playerID := uuid.New()
	if !h.AcquireConn(playerID) {
		t.Fatal("acquire")
	}

	done := make(chan struct{})
	go func() {
		h.Drain(context.Background(), 50*time.Millisecond)
		close(done)
	}()
	for !h.Draining() {
		time.Sleep(time.Millisecond)
	}

	c := newTestClient(h, uuid.Nil, playerID, false)
	h.SubscribePlayer(playerID, c)
	if code := closeCodeOf(t, c, 2*time.Second); code != sharedws.CloseServiceRestart {
		t.Fatalf("late client closed with %d", code)
	}
	h.UnsubscribePlayer(playerID, c)
	h.ReleaseConn(playerID)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("drain did not return once the late socket left")
	}
}
