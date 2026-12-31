package hub

import (
	"context"
	"math/rand/v2"
	"sort"
	"time"

	sharedws "github.com/recess/shared/ws"
)

// drainPoll is how often Drain checks whether every socket has gone once
// the last close was sent.
const drainPoll = 20 * time.Millisecond

// drainLinger bounds the wait for sockets to finish closing after the
// window: WritePump closes the connection right after the close frame, so
// this only covers a slow write or a handshake that was mid-flight.
const drainLinger = 3 * time.Second

// Draining reports whether Drain has started. A draining replica fails
// readiness and refuses new sockets so reconnects land on other replicas.
func (h *Hub) Draining() bool { return h.draining.Load() }

// ConnCount returns how many sockets this replica holds.
func (h *Hub) ConnCount() int {
	h.cmu.Lock()
	defer h.cmu.Unlock()
	n := 0
	for _, c := range h.conns {
		n += c
	}
	return n
}

// Drain moves this replica's clients elsewhere before it exits. It marks the
// hub draining, then closes every socket with CloseServiceRestart, one at a
// time at jittered offsets spread over window so the clients do not all
// reconnect at once. It returns once every socket is gone, or after window
// plus a short linger. Cancelling ctx closes the remaining sockets at once.
func (h *Hub) Drain(ctx context.Context, window time.Duration) {
	h.draining.Store(true)

	clients := h.allClients()
	offsets := drainSchedule(len(clients), window, rand.Float64) //nolint:gosec // G404: close timing jitter, not a secret
	start := time.Now()
	timer := time.NewTimer(0)
	defer timer.Stop()
	<-timer.C

	for i, c := range clients {
		if wait := offsets[i] - time.Since(start); wait > 0 && ctx.Err() == nil {
			timer.Reset(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
			}
		}
		c.closeWith(sharedws.CloseServiceRestart, "service_restart")
	}

	deadline := start.Add(window + drainLinger)
	ticker := time.NewTicker(drainPoll)
	defer ticker.Stop()
	for {
		// Sockets whose handshake passed the draining check before the
		// flag was set register late: close them too (closeWith is
		// idempotent).
		for _, c := range h.allClients() {
			c.closeWith(sharedws.CloseServiceRestart, "service_restart")
		}
		if h.ConnCount() == 0 || !time.Now().Before(deadline) {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

// drainSchedule returns n close offsets inside [0, window), ascending: the
// window is cut into n equal slots and each close lands at a random point of
// its own slot, so closes are evenly spread but never on a fixed beat.
func drainSchedule(n int, window time.Duration, rnd func() float64) []time.Duration {
	offsets := make([]time.Duration, n)
	if n == 0 || window <= 0 {
		return offsets
	}
	slot := window / time.Duration(n)
	for i := range offsets {
		offsets[i] = slot*time.Duration(i) + time.Duration(rnd()*float64(slot))
	}
	sort.Slice(offsets, func(i, j int) bool { return offsets[i] < offsets[j] })
	return offsets
}

// allClients snapshots every client once, whether it is indexed by room,
// by player or both.
func (h *Hub) allClients() []*Client {
	seen := make(map[*Client]struct{})
	var out []*Client
	add := func(c *Client) {
		if _, ok := seen[c]; ok {
			return
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	h.mu.RLock()
	for _, clients := range h.rooms {
		for c := range clients {
			add(c)
		}
	}
	h.mu.RUnlock()
	h.pmu.RLock()
	for _, clients := range h.players {
		for c := range clients {
			add(c)
		}
	}
	h.pmu.RUnlock()
	return out
}
