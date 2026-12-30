package presence

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	userv1 "github.com/recess/shared/proto/user/v1"
)

type fakeVisibilityClient struct {
	mu     sync.Mutex
	hidden map[string]bool
	omit   map[string]bool
	err    error
	calls  int
	sizes  []int
}

func (f *fakeVisibilityClient) GetPresenceVisibility(_ context.Context, in *userv1.GetPresenceVisibilityRequest, _ ...grpc.CallOption) (*userv1.GetPresenceVisibilityResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.sizes = append(f.sizes, len(in.PlayerIds))
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]bool{}
	for _, id := range in.PlayerIds {
		if !f.omit[id] {
			out[id] = !f.hidden[id]
		}
	}
	return &userv1.GetPresenceVisibilityResponse{Visible: out}, nil
}

func newTestCache(client VisibilityClient, max int) (*VisibilityCache, *time.Time) {
	c := NewVisibilityCache(client, 5*time.Second, max, nil)
	now := time.Unix(1_700_000_000, 0)
	c.now = func() time.Time { return now }
	return c, &now
}

func TestVisibilityCache_CachesWithinTTL(t *testing.T) {
	shy, open := uuid.New(), uuid.New()
	client := &fakeVisibilityClient{hidden: map[string]bool{shy.String(): true}}
	c, now := newTestCache(client, 100)

	got := c.Visible(context.Background(), []uuid.UUID{shy, open, open})
	if got[shy] || !got[open] || len(got) != 2 {
		t.Fatalf("unexpected visibility: %v", got)
	}
	_ = c.Visible(context.Background(), []uuid.UUID{shy, open})
	if client.calls != 1 {
		t.Fatalf("second lookup within the TTL must hit the cache, got %d calls", client.calls)
	}

	// A changed setting applies once the entry expires.
	client.hidden = map[string]bool{}
	*now = now.Add(6 * time.Second)
	if got := c.Visible(context.Background(), []uuid.UUID{shy}); !got[shy] || client.calls != 2 {
		t.Fatalf("after the TTL the setting must be re-read, got %v after %d calls", got, client.calls)
	}
}

// Failing closed: an error hides everyone it covered and is not cached, so
// the next call asks again.
func TestVisibilityCache_ErrorHidesAndIsNotCached(t *testing.T) {
	id := uuid.New()
	client := &fakeVisibilityClient{err: errors.New("unavailable")}
	c, _ := newTestCache(client, 100)

	if got := c.Visible(context.Background(), []uuid.UUID{id}); got[id] {
		t.Fatal("a player of unknown visibility must be hidden")
	}
	client.err = nil
	if got := c.Visible(context.Background(), []uuid.UUID{id}); !got[id] || client.calls != 2 {
		t.Fatalf("the failure must not be cached, got %v after %d calls", got, client.calls)
	}
}

func TestVisibilityCache_UnansweredIDIsHidden(t *testing.T) {
	id := uuid.New()
	client := &fakeVisibilityClient{omit: map[string]bool{id.String(): true}}
	c, _ := newTestCache(client, 100)
	if got := c.Visible(context.Background(), []uuid.UUID{id}); got[id] {
		t.Fatal("an ID the RPC did not answer must be hidden")
	}
}

func TestVisibilityCache_BoundedAndBatched(t *testing.T) {
	client := &fakeVisibilityClient{}
	c, _ := newTestCache(client, 50)

	ids := make([]uuid.UUID, 450)
	for i := range ids {
		ids[i] = uuid.New()
	}
	got := c.Visible(context.Background(), ids)
	if len(got) != len(ids) {
		t.Fatalf("expected an answer per ID, got %d", len(got))
	}
	if client.calls != 3 || client.sizes[0] != 200 || client.sizes[2] != 50 {
		t.Fatalf("expected batches of at most 200, got %v", client.sizes)
	}
	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	if n > 50 {
		t.Fatalf("cache holds %d entries, cap is 50", n)
	}
}
