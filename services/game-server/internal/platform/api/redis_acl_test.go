package api

import (
	"context"
	"testing"

	"github.com/recess/shared/testutil"
)

// One container serves the package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }

// The admin stats count of online players SCANs presence:*, which
// ws-gateway owns. The game-server ACL user may SCAN (SCAN is not limited by
// key patterns) but holds no key permission on presence:*.
func TestCountOnlinePlayers_RunsAsGameServerACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "game-server")
	ctx := context.Background()
	for _, k := range []string{"presence:a", "presence:b", "queue:ranked"} {
		if err := acl.Admin.Set(ctx, k, "1", 0).Err(); err != nil {
			t.Fatalf("seed %s: %v", k, err)
		}
	}
	if got := countOnlinePlayers(ctx, acl.Client(t)); got != 2 {
		t.Fatalf("countOnlinePlayers = %d, want 2", got)
	}
	acl.AssertNoDenials(t)
}
