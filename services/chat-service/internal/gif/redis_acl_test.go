package gif

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/recess/shared/testutil"
)

// One container serves the package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }

// The GIF search's Redis traffic (budget script, page cache, served GIFs),
// run as the chat-service ACL user documented in shared/redis-keymap.md.
// The server must refuse nothing.
func TestService_RunsAsChatServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "chat-service")
	f := newFakeGiphy(t)
	s := New(Config{APIKey: testKey, BaseURL: f.srv.URL, HourlyBudget: 1, CacheTTL: time.Hour}, acl.Client(t))
	ctx := context.Background()

	if _, err := s.Search(ctx, "cat", "en", 0); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if _, err := s.Search(ctx, "cat", "en", 0); err != nil {
		t.Fatalf("cached Search: %v", err)
	}
	// The budget is spent: the script's refusal path (ZRANGE) runs too.
	var busy *BusyError
	if _, err := s.Search(ctx, "dog", "en", 0); !errors.As(err, &busy) {
		t.Fatalf("Search over budget err = %v, want BusyError", err)
	}
	if _, err := s.Lookup(ctx, "abc0"); err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	acl.AssertNoDenials(t)
}
