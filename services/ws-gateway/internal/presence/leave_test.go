package presence

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
)

// A socket closing on one replica while another replica holds a socket of
// the same player in the same room keeps the player online.
func TestLeave_AnotherSocketKeepsPlayerOnline(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	id := uuid.New()
	if err := s.Set(ctx, id, testRoom, "replica-a"); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	if err := s.Set(ctx, id, testRoom, "replica-b"); err != nil {
		t.Fatalf("Set b: %v", err)
	}

	res, err := s.Leave(ctx, id, testRoom, "replica-a")
	if err != nil {
		t.Fatalf("Leave a: %v", err)
	}
	if res != (LeaveResult{InRoom: true}) {
		t.Fatalf("Leave a = %+v, want in room and online", res)
	}
	if online, _ := s.IsOnline(ctx, id); !online {
		t.Fatal("presence cleared while another socket holds it")
	}

	res, err = s.Leave(ctx, id, testRoom, "replica-b")
	if err != nil {
		t.Fatalf("Leave b: %v", err)
	}
	if res != (LeaveResult{Offline: true}) {
		t.Fatalf("Leave b = %+v, want offline", res)
	}
	if online, _ := s.IsOnline(ctx, id); online {
		t.Fatal("presence kept after the last socket left")
	}
}

// A socket of the player in another room keeps them online but does not
// count as being in the room that was left.
func TestLeave_SocketInAnotherRoom(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	id, other := uuid.New(), uuid.New()
	if err := s.Set(ctx, id, testRoom, "c1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := s.Set(ctx, id, other, "c2"); err != nil {
		t.Fatalf("Set other: %v", err)
	}
	res, err := s.Leave(ctx, id, testRoom, "c1")
	if err != nil {
		t.Fatalf("Leave: %v", err)
	}
	if res != (LeaveResult{}) {
		t.Fatalf("Leave = %+v, want not in room and not offline", res)
	}
	if online, _ := s.IsOnline(ctx, id); !online {
		t.Fatal("presence cleared while a socket in another room holds it")
	}
}

// A socket whose heartbeat stopped (its replica died) does not keep the
// player online once it is older than the presence TTL.
func TestLeave_StaleSocketDoesNotCount(t *testing.T) {
	s, rdb := newTestStore(t)
	ctx := context.Background()
	id := uuid.New()
	old := float64(time.Now().Add(-2 * ttl).UnixMilli())
	if err := rdb.ZAdd(ctx, connsKey(id), redis.Z{Score: old, Member: connMember(testRoom, "dead")}).Err(); err != nil {
		t.Fatalf("ZADD: %v", err)
	}
	if err := s.Set(ctx, id, testRoom, "c1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	res, err := s.Leave(ctx, id, testRoom, "c1")
	if err != nil {
		t.Fatalf("Leave: %v", err)
	}
	if !res.Offline {
		t.Fatalf("Leave = %+v, want offline", res)
	}
	if n, _ := rdb.Exists(ctx, connsKey(id)).Result(); n != 0 {
		t.Fatal("connections key left behind")
	}
}

func TestSetExpiresConnections(t *testing.T) {
	rdb, mr := testutil.NewTestRedis(t)
	s := New(rdb)
	id := uuid.New()
	if err := s.Set(context.Background(), id, testRoom, "c1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got := mr.TTL(connsKey(id)); got <= 0 || got > ttl {
		t.Fatalf("connections TTL = %v, want (0, %v]", got, ttl)
	}
}

func TestLeave_RedisDown(t *testing.T) {
	rdb, mr := testutil.NewTestRedis(t)
	s := New(rdb)
	mr.Close()
	if _, err := s.Leave(context.Background(), uuid.New(), testRoom, "c1"); err == nil {
		t.Fatal("Leave with Redis down: want an error")
	}
}
