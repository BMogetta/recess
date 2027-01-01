package hub

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Control message budget per socket. The browser sends a subscribe_room when
// it opens a room or reconnects and an unsubscribe_room when it leaves one,
// so even fast navigation stays well under a few messages per second. Each
// subscribe costs a gRPC access check, a Redis SUBSCRIBE and presence
// publishes, which is why the rate is bounded at all.
const (
	controlBurst = 20
	controlRate  = 5 // tokens per second
	// controlMaxDrops closes the socket once this many messages were dropped
	// without the client calming down in between (see controlLimiter.allow).
	controlMaxDrops = 50
)

var wsControlThrottled = promauto.NewCounter(prometheus.CounterOpts{
	Name: "recess_ws_control_throttled_total",
	Help: "Client WebSocket messages dropped by the per-socket rate limit.",
})

var wsControlRateClosed = promauto.NewCounter(prometheus.CounterOpts{
	Name: "recess_ws_control_rate_closed_total",
	Help: "WebSocket connections closed for exceeding the message rate limit.",
})

// controlLimiter is a token bucket for the messages one socket sends. Only
// ReadPump calls it, so it needs no lock.
type controlLimiter struct {
	burst    float64
	rate     float64 // tokens per second
	maxDrops int
	now      func() time.Time

	tokens float64
	last   time.Time
	drops  int
}

// limitVerdict is what to do with one client message.
type limitVerdict int

const (
	limitAllow limitVerdict = iota
	limitDrop
	limitClose
)

func newControlLimiter(now func() time.Time) *controlLimiter {
	return &controlLimiter{
		burst:    controlBurst,
		rate:     controlRate,
		maxDrops: controlMaxDrops,
		now:      now,
		tokens:   controlBurst,
		last:     now(),
	}
}

// allow takes a token for one message. Without one the message is dropped,
// and after maxDrops drops the socket is closed. The drop count resets once
// the bucket has refilled completely, so a client that bursts now and then
// is never closed.
func (l *controlLimiter) allow() limitVerdict {
	t := l.now()
	if elapsed := t.Sub(l.last).Seconds(); elapsed > 0 {
		l.tokens = min(l.burst, l.tokens+elapsed*l.rate)
	}
	l.last = t
	if l.tokens >= l.burst {
		l.drops = 0
	}
	if l.tokens >= 1 {
		l.tokens--
		return limitAllow
	}
	l.drops++
	if l.drops >= l.maxDrops {
		return limitClose
	}
	return limitDrop
}
