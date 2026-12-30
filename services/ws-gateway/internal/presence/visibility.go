package presence

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"google.golang.org/grpc"

	userv1 "github.com/recess/shared/proto/user/v1"
)

// Visibility reports whether others may see each player online (the
// show_online_status setting). A player whose visibility cannot be
// determined is reported hidden: for privacy, failing closed only costs a
// grey dot, while failing open would expose someone who asked not to be.
type Visibility interface {
	Visible(ctx context.Context, playerIDs []uuid.UUID) map[uuid.UUID]bool
}

// VisibilityClient is the user.v1 RPC the cache calls.
type VisibilityClient interface {
	GetPresenceVisibility(ctx context.Context, in *userv1.GetPresenceVisibilityRequest, opts ...grpc.CallOption) (*userv1.GetPresenceVisibilityResponse, error)
}

const (
	// DefaultVisibilityTTL bounds how long a changed setting can take to
	// apply on this replica.
	DefaultVisibilityTTL = 5 * time.Second
	// DefaultVisibilityMaxEntries bounds the cache's memory.
	DefaultVisibilityMaxEntries = 10000

	visibilityBatch   = 200 // user-service's per-call cap
	visibilityTimeout = 2 * time.Second
)

var visibilityLookupFailures = promauto.NewCounter(prometheus.CounterOpts{
	Name: "recess_ws_presence_visibility_failures_total",
	Help: "GetPresenceVisibility calls that failed; the players they covered were shown offline.",
})

type visibilityEntry struct {
	visible bool
	expires time.Time
}

// VisibilityCache answers Visibility from user-service with a short TTL and a
// bounded number of entries. Failed lookups are not cached.
type VisibilityCache struct {
	client VisibilityClient
	ttl    time.Duration
	max    int
	now    func() time.Time
	log    *slog.Logger

	mu      sync.Mutex
	entries map[uuid.UUID]visibilityEntry
}

// NewVisibilityCache returns a cache over client. ttl and maxEntries fall back
// to the defaults when not positive.
func NewVisibilityCache(client VisibilityClient, ttl time.Duration, maxEntries int, log *slog.Logger) *VisibilityCache {
	if ttl <= 0 {
		ttl = DefaultVisibilityTTL
	}
	if maxEntries <= 0 {
		maxEntries = DefaultVisibilityMaxEntries
	}
	if log == nil {
		log = slog.Default()
	}
	return &VisibilityCache{
		client:  client,
		ttl:     ttl,
		max:     maxEntries,
		now:     time.Now,
		log:     log,
		entries: make(map[uuid.UUID]visibilityEntry),
	}
}

// Visible returns an entry for every requested ID: cached answers, then one
// RPC per batch of misses. IDs the RPC does not answer are hidden.
func (c *VisibilityCache) Visible(ctx context.Context, playerIDs []uuid.UUID) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool, len(playerIDs))
	var missing []uuid.UUID
	now := c.now()
	c.mu.Lock()
	for _, id := range playerIDs {
		if _, done := out[id]; done {
			continue
		}
		if e, ok := c.entries[id]; ok && now.Before(e.expires) {
			out[id] = e.visible
			continue
		}
		out[id] = false
		missing = append(missing, id)
	}
	c.mu.Unlock()

	for start := 0; start < len(missing); start += visibilityBatch {
		end := min(start+visibilityBatch, len(missing))
		c.lookup(ctx, missing[start:end], out)
	}
	return out
}

func (c *VisibilityCache) lookup(ctx context.Context, ids []uuid.UUID, out map[uuid.UUID]bool) {
	req := &userv1.GetPresenceVisibilityRequest{PlayerIds: make([]string, len(ids))}
	for i, id := range ids {
		req.PlayerIds[i] = id.String()
	}
	callCtx, cancel := context.WithTimeout(ctx, visibilityTimeout)
	defer cancel()
	resp, err := c.client.GetPresenceVisibility(callCtx, req)
	if err != nil {
		visibilityLookupFailures.Inc()
		c.log.WarnContext(ctx, "presence: visibility lookup failed, hiding players", "count", len(ids), "error", err)
		return
	}
	expires := c.now().Add(c.ttl)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range ids {
		v, ok := resp.Visible[id.String()]
		if !ok {
			continue // unanswered: hidden, and not cached
		}
		out[id] = v
		c.store(id, visibilityEntry{visible: v, expires: expires})
	}
}

// store adds an entry, making room first: expired entries go, then arbitrary
// ones down to 90% of the cap, so the full scan runs once per batch of
// inserts instead of on every insert at capacity. Callers hold mu.
func (c *VisibilityCache) store(id uuid.UUID, e visibilityEntry) {
	if _, ok := c.entries[id]; !ok && len(c.entries) >= c.max {
		now := c.now()
		for k, v := range c.entries {
			if !now.Before(v.expires) {
				delete(c.entries, k)
			}
		}
		target := c.max - max(1, c.max/10)
		for k := range c.entries {
			if len(c.entries) <= target {
				break
			}
			delete(c.entries, k)
		}
	}
	c.entries[id] = e
}
