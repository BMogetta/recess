package hub

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	sharedws "github.com/recess/shared/ws"
)

// fakeClock is a manual clock for the limiter: tests move it forward
// instead of sleeping.
type fakeClock struct{ t time.Time }

func (f *fakeClock) now() time.Time          { return f.t }
func (f *fakeClock) advance(d time.Duration) { f.t = f.t.Add(d) }

func newFakeLimiter() (*controlLimiter, *fakeClock) {
	clk := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	return newControlLimiter(clk.now), clk
}

func TestControlLimiter_AllowsBurstThenDrops(t *testing.T) {
	l, _ := newFakeLimiter()
	for i := range controlBurst {
		if v := l.allow(); v != limitAllow {
			t.Fatalf("message %d within the burst: got %v, want allow", i, v)
		}
	}
	if v := l.allow(); v != limitDrop {
		t.Fatalf("message past the burst: got %v, want drop", v)
	}
}

func TestControlLimiter_RefillsAtRate(t *testing.T) {
	l, clk := newFakeLimiter()
	for range controlBurst {
		l.allow()
	}
	clk.advance(time.Second)
	for i := range controlRate {
		if v := l.allow(); v != limitAllow {
			t.Fatalf("message %d after one second: got %v, want allow", i, v)
		}
	}
	if v := l.allow(); v != limitDrop {
		t.Fatalf("message past the refill: got %v, want drop", v)
	}
}

// A client at a steady pace under the rate is never dropped.
func TestControlLimiter_SteadyPaceUnderRateNeverDrops(t *testing.T) {
	l, clk := newFakeLimiter()
	for i := range 1000 {
		if v := l.allow(); v != limitAllow {
			t.Fatalf("message %d at the steady pace: got %v, want allow", i, v)
		}
		clk.advance(time.Second / (controlRate - 1))
	}
}

func TestControlLimiter_ClosesAfterSustainedAbuse(t *testing.T) {
	l, clk := newFakeLimiter()
	for range controlBurst {
		l.allow()
	}
	// A flood at 100 messages per second: the rate still lets some through,
	// but the drops keep adding up because the bucket never refills.
	var verdict limitVerdict
	for i := 0; i < 10_000 && verdict != limitClose; i++ {
		clk.advance(10 * time.Millisecond)
		verdict = l.allow()
	}
	if verdict != limitClose {
		t.Fatal("a sustained flood was never closed")
	}
}

// A client that bursts over the limit now and then, but calms down in
// between, gets its drops forgiven and is never closed.
func TestControlLimiter_OccasionalBurstsAreForgiven(t *testing.T) {
	l, clk := newFakeLimiter()
	for round := range 20 {
		for i := range controlBurst + controlMaxDrops/2 {
			if v := l.allow(); v == limitClose {
				t.Fatalf("round %d message %d: closed", round, i)
			}
		}
		clk.advance(controlBurst / controlRate * time.Second)
	}
}

func TestHandleMessage_DropsOverLimitAndClosesWithCode(t *testing.T) {
	h := New(nil)
	c := newTestClient(h, uuid.Nil, uuid.New(), false)
	c.limiter, _ = newFakeLimiter()
	calls := 0
	c.OnRoomSubscribe = func(*Client, uuid.UUID) { calls++ }
	msg := []byte(`{"action":"subscribe_room","room_id":"` + uuid.NewString() + `"}`)

	for range controlBurst + controlMaxDrops + 5 {
		c.handleMessage(msg)
	}

	if calls != controlBurst {
		t.Fatalf("subscribe handled %d times, want %d (the burst)", calls, controlBurst)
	}
	if _, ok := <-c.send; ok {
		t.Fatal("send channel still open after sustained abuse")
	}
	want := websocket.FormatCloseMessage(sharedws.CloseRateLimited, "rate_limited")
	if got := c.closeFrame(); string(got) != string(want) {
		t.Fatalf("close frame = %q, want %q", got, want)
	}
}

// Every client message counts, not only the actions the gateway knows.
func TestHandleMessage_UnknownMessagesCount(t *testing.T) {
	h := New(nil)
	c := newTestClient(h, uuid.Nil, uuid.New(), false)
	c.limiter, _ = newFakeLimiter()
	calls := 0
	c.OnRoomSubscribe = func(*Client, uuid.UUID) { calls++ }

	for range controlBurst {
		c.handleMessage([]byte(`not json`))
	}
	c.handleMessage([]byte(`{"action":"subscribe_room","room_id":"` + uuid.NewString() + `"}`))

	if calls != 0 {
		t.Fatal("subscribe handled although the burst was spent on unknown messages")
	}
}
