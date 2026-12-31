package api

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
)

// One container serves the package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }

// The admin stats count of online players reads ws-gateway's presence:online
// ZSET with ZCOUNT. The game-server ACL user may read that one key and run
// nothing else on it; it has no SCAN and no access to presence:{player_id}.
func TestCountOnlinePlayers_RunsAsGameServerACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "game-server")
	ctx := context.Background()
	now := time.Now()
	ms := func(d time.Duration) float64 { return float64(now.Add(-d).UnixMilli()) }
	seed := []redis.Z{
		{Score: ms(0), Member: "fresh"},
		{Score: ms(20 * time.Second), Member: "recent"},
		{Score: ms(2 * time.Minute), Member: "stale"},
	}
	if err := acl.Admin.ZAdd(ctx, presenceOnlineKey, seed...).Err(); err != nil {
		t.Fatalf("seed %s: %v", presenceOnlineKey, err)
	}
	rdb := acl.Client(t)
	if got := countOnlinePlayers(ctx, rdb); got != 2 {
		t.Fatalf("countOnlinePlayers = %d, want 2 (the stale member is older than %s)", got, presenceWindow)
	}
	acl.AssertNoDenials(t)

	// Read only: game-server cannot write the set, read a presence key or
	// list key names.
	for _, c := range [][]any{
		{"zadd", presenceOnlineKey, strconv.FormatInt(now.UnixMilli(), 10), "x"},
		{"zrange", presenceOnlineKey, "0", "-1"},
		{"get", "presence:x"},
		{"scan", "0"},
	} {
		if err := rdb.Do(ctx, c...).Err(); err == nil || !strings.HasPrefix(err.Error(), "NOPERM") {
			t.Errorf("%v as game-server: want NOPERM, got %v", c, err)
		}
	}
}

func TestCountOnlinePlayers_NilClient(t *testing.T) {
	if got := countOnlinePlayers(context.Background(), nil); got != 0 {
		t.Fatalf("countOnlinePlayers(nil) = %d, want 0", got)
	}
}
