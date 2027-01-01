package runtime_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/ratelimit"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/shared/asynqx"
	sharedmw "github.com/recess/shared/middleware"
	sharedtestutil "github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

// eventSink is the part of the store events.Store.Persist writes to.
type eventSink struct {
	store.Store
	got int
}

func (s *eventSink) BulkCreateSessionEvents(_ context.Context, p []store.CreateSessionEventParams) error {
	s.got += len(p)
	return nil
}

// game-server's own Redis traffic, run as the game-server ACL user
// documented in shared/redis-keymap.md: the session event stream, the
// rate limiters, turn and ready timers (Asynq delete and delayed
// enqueue), and room and player broadcasts. The server must refuse nothing.
func TestGameServerRedis_RunsAsGameServerACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := sharedtestutil.NewACLRedis(t, "game-server")
	rdb := acl.Client(t)
	ctx := context.Background()

	// Session events: append while live, read back, persist and delete.
	sink := &eventSink{}
	ev := events.New(rdb, sink)
	sessionID := uuid.New()
	player := uuid.New()
	ev.Append(ctx, sessionID, events.TypeGameStarted, nil, map[string]any{"seed": 1})
	ev.Append(ctx, sessionID, events.TypeMoveApplied, &player, map[string]any{"move": "x"})
	got, err := ev.Read(ctx, sessionID)
	if err != nil || len(got) != 2 {
		t.Fatalf("read events = %d, %v; want 2", len(got), err)
	}
	ev.Persist(ctx, sessionID)
	if sink.got != 2 {
		t.Fatalf("persisted %d events, want 2", sink.got)
	}
	if n, _ := acl.Admin.Exists(ctx, "events:session:"+sessionID.String()).Result(); n != 0 {
		t.Fatal("event stream not deleted after persist")
	}

	// Global limiter: the client address and the caller keyspaces.
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	byCaller := func(_ *http.Request) (string, string) { return ratelimit.CallerKeyspace, player.String() }
	for _, l := range []*ratelimit.Limiter{
		ratelimit.New(rdb, 100, time.Minute, ratelimit.ByIP(nil)),
		ratelimit.New(rdb, 100, time.Minute, byCaller),
	} {
		h := l.Middleware(ok)
		for i := 0; i < 2; i++ {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.RemoteAddr = "203.0.113.7:1234"
			h.ServeHTTP(rec, req)
			if rec.Header().Get("X-RateLimit-Remaining") == "" {
				t.Fatal("rate limiter failed open (Redis refused the script?)")
			}
		}
	}
	// Each keyspace keeps its own prefix: the ACL line grants rl:ip:* and
	// rl:caller:*, not every rl:* bucket.
	for _, k := range []string{"rl:ip:203.0.113.7", "rl:caller:" + player.String()} {
		if n, err := acl.Admin.ZCard(ctx, k).Result(); err != nil || n != 2 {
			t.Fatalf("ZCARD %s = %d, %v; want 2", k, n, err)
		}
	}

	// Per-player move budget (token bucket).
	moves := sharedmw.NewActorLimiter(rdb, "game-server")
	if allowed, _, err := moves.Allow(ctx, player, sharedmw.PlayerRateLimit(sharedmw.PlayerActionMove)); err != nil || !allowed {
		t.Fatalf("move budget = %v, %v; want allowed", allowed, err)
	}

	// Turn and ready timers.
	client := asynq.NewClient(aclAsynqOpt(acl))
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspector(aclAsynqOpt(acl))
	t.Cleanup(func() { _ = inspector.Close() })
	timer := runtime.NewAsynqTimer(client, inspector)
	turn := 30
	session := store.GameSession{ID: uuid.New(), TurnTimeoutSecs: &turn, MoveCount: 3}
	timer.Schedule(session)
	timer.Schedule(session) // reschedule: delete then enqueue again
	timer.Cancel(session)
	timer.ScheduleReady(session.ID, time.Minute)
	timer.CancelReady(session.ID)
	timer.ScheduleIn(session, time.Minute)
	if n, err := acl.Admin.ZCard(ctx, "asynq:{game}:scheduled").Result(); err != nil || n != 1 {
		t.Fatalf("scheduled timers = %d, %v; want 1", n, err)
	}

	// Broadcasts to a room (plain and filtered) and to a player.
	hub := ws.NewHubWithRedis(rdb)
	room := uuid.New()
	e := ws.Event{Type: sharedws.EventType("acl_test")}
	hub.Broadcast(ctx, room, e)
	hub.BroadcastFiltered(ctx, room, e, e)
	hub.BroadcastToPlayer(ctx, player, e)

	acl.AssertNoDenials(t)
}

// aclAsynqOpt returns Asynq connection options authenticated as the ACL user.
func aclAsynqOpt(a *sharedtestutil.ACLRedis) asynq.RedisClientOpt {
	return asynqx.RedisOpt(a.Options())
}
