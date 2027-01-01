package testutil_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/asynqx"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

// These tests apply the ACL users documented in shared/redis-keymap.md to a
// real server (the Valkey image docker-compose.yml runs) and run each
// service's Redis traffic through the shared code the services use (streams.Worker and Producer, the session
// denylist, the admin and player rate limiter, an Asynq server, client and inspector,
// Pub/Sub). The server's ACL log must stay empty for every user, which also
// catches refusals the caller ignores and commands run inside Lua scripts.
// Each test then checks a few operations the user must NOT be allowed.
//
// Keys only one service touches (match-service queue, game-server events and
// rate limiter, ws-gateway presence, bot-runner sets) are exercised through
// that service's own code in its module's redis_acl_test.go.

func TestMain(m *testing.M) { testutil.Main(m) }

// allUsers is every documented ACL user: one per service, plus claude-mcp
// (the read-only user of the Redis MCP server in .mcp.json).
var allUsers = []string{
	"auth-service", "bot-runner", "chat-service", "claude-mcp", "game-server", "match-service",
	"notification-service", "rating-service", "user-service", "ws-gateway",
}

func TestACLUsers_EveryServiceIsDocumented(t *testing.T) {
	users := testutil.DocumentedACLUsers(t)
	for _, u := range allUsers {
		if _, ok := users[u]; !ok {
			t.Errorf("no ACL SETUSER line for %s", u)
		}
	}
	if len(users) != len(allUsers) {
		t.Errorf("documented %d ACL users, want %d", len(users), len(allUsers))
	}
}

func TestACL_AuthService(t *testing.T) {
	skipShort(t)
	auth := testutil.NewACLRedis(t, "auth-service")
	user := auth.AddUser(t, "user-service")
	gw := auth.AddUser(t, "ws-gateway")
	rdb := auth.Client(t)

	exerciseStreamConsumer(t, rdb, user.Client(t), "player.banned", "auth-service")
	exerciseDenylistWriter(t, rdb)
	exercisePubSub(t, rdb, gw.Client(t), "player.session.revoked")

	assertNoDenials(t, auth, user, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"xadd", "player.banned", "*", "payload", "{}"},
		[]any{"get", "queue:ranked"},
		[]any{"publish", "admin.broadcast.sent", "x"},
		[]any{"subscribe", "player.session.revoked"},
	)
	// Guards against a vacuous pass: the refusals above must be in the log
	// that assertNoDenials reads.
	if len(auth.Denials(t)) == 0 {
		t.Fatal("ACL log shows no denials after refused commands")
	}
}

func TestACL_ChatService(t *testing.T) {
	skipShort(t)
	chat := testutil.NewACLRedis(t, "chat-service")
	user := chat.AddUser(t, "user-service")
	gw := chat.AddUser(t, "ws-gateway")
	rdb := chat.Client(t)

	exerciseDenylistReader(t, rdb, chat)
	exerciseActorLimiter(t, rdb, sharedmw.AdminActionMessageHide)
	exercisePlayerLimiter(t, rdb, sharedmw.PlayerActionRoomMessage, sharedmw.PlayerActionDM, sharedmw.PlayerActionDMRead, sharedmw.PlayerActionReport, sharedmw.PlayerActionGifSearch)
	exerciseIdempotency(t, rdb, "chat-service")
	exercisePubSub(t, rdb, gw.Client(t), "ws:room:"+uuid.NewString())
	exercisePubSub(t, rdb, gw.Client(t), "ws:player:"+uuid.NewString())
	// audit:record goes from chat-service's task outbox to user-service's
	// queue: chat-service may only add tasks to it.
	exerciseAsynqFlow(t, aclAsynqOpt(chat), aclAsynqOpt(user), "user", false)

	assertNoDenials(t, chat, user, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"hset", "rl:admin:ban:" + uuid.NewString(), "t", "1"},
		[]any{"hset", "rl:player:friend_request:" + uuid.NewString(), "t", "1"},
		[]any{"set", "idem:user-service:x", "1"},
		[]any{"set", "session:revoked:x", "1"},
		[]any{"del", "asynq:{user}:active"},
		[]any{"lpush", "asynq:{notification}:pending", "x"},
		[]any{"subscribe", "ws:room:x"},
	)
}

func TestACL_GameServer(t *testing.T) {
	skipShort(t)
	game := testutil.NewACLRedis(t, "game-server")
	user := game.AddUser(t, "user-service")
	rating := game.AddUser(t, "rating-service")
	gw := game.AddUser(t, "ws-gateway")
	rdb := game.Client(t)

	exerciseDenylistReader(t, rdb, game)
	exerciseActorLimiter(t, rdb, sharedmw.AdminActionForceClose)
	exercisePlayerLimiter(t, rdb, sharedmw.PlayerActionRoomCreate, sharedmw.PlayerActionRoom, sharedmw.PlayerActionRoomSettings, sharedmw.PlayerActionSession, sharedmw.PlayerActionReaction)
	exerciseIdempotency(t, rdb, "game-server")
	exercisePubSub(t, rdb, gw.Client(t), "ws:room:"+uuid.NewString())
	exercisePubSub(t, rdb, gw.Client(t), "ws:player:"+uuid.NewString())
	// game.session.finished: game-server produces, rating-service consumes.
	exerciseStreamConsumer(t, rating.Client(t), rdb, "game.session.finished", "rating-service")
	exerciseAsynqOwnQueue(t, aclAsynqOpt(game), "game")
	exerciseAsynqFlow(t, aclAsynqOpt(game), aclAsynqOpt(user), "user", false)

	assertNoDenials(t, game, user, rating, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"get", "presence:x"},
		[]any{"zadd", "presence:online", "1", "x"},
		[]any{"scan", "0"},
		// Only its own rate-limit buckets: not the old unprefixed per-IP
		// key, nor other services' admin and player buckets.
		[]any{"zadd", "rl:203.0.113.7", "1", "x"},
		[]any{"hset", "rl:admin:ban:" + uuid.NewString(), "t", "1"},
		[]any{"hset", "rl:player:friend_request:" + uuid.NewString(), "t", "1"},
		[]any{"hset", "rl:player:queue:" + uuid.NewString(), "t", "1"},
		[]any{"xadd", "player.banned", "*", "payload", "{}"},
		[]any{"xreadgroup", "group", "rating-service", "c", "streams", "game.session.finished", ">"},
		[]any{"publish", "asynq:cancel", "x"},
		[]any{"publish", "player.session.revoked", "x"},
		[]any{"del", "asynq:{user}:active"},
		[]any{"lrem", "asynq:{user}:pending", "0", "x"},
		[]any{"del", "asynq:{user}:t:x"},
	)
}

func TestACL_BotRunner(t *testing.T) {
	skipShort(t)
	bot := testutil.NewACLRedis(t, "bot-runner")
	match := bot.AddUser(t, "match-service")
	rdb := bot.Client(t)

	// match-service enqueues bot:activate:{botID} on the bot's own queue,
	// which the bot's Asynq server consumes.
	exerciseAsynqFlow(t, aclAsynqOpt(match), aclAsynqOpt(bot), "bot-activate:"+uuid.NewString(), false)

	assertNoDenials(t, bot, match)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"zadd", "queue:ranked", "1", "x"},
		[]any{"sadd", "asynq:queues", "x"},
		[]any{"get", "asynq:{match}:t:x"},
		[]any{"exists", "session:revoked:x"},
	)
}

func TestACL_MatchService(t *testing.T) {
	skipShort(t)
	match := testutil.NewACLRedis(t, "match-service")
	user := match.AddUser(t, "user-service")
	game := match.AddUser(t, "game-server")
	gw := match.AddUser(t, "ws-gateway")
	rdb := match.Client(t)

	exerciseDenylistReader(t, rdb, match)
	exerciseStreamConsumer(t, rdb, user.Client(t), "player.banned", "match-service")
	exerciseStreamConsumer(t, rdb, game.Client(t), "game.session.finished", "match-service")
	exercisePubSub(t, rdb, gw.Client(t), "ws:player:"+uuid.NewString())
	exerciseAsynqOwnQueue(t, aclAsynqOpt(match), "match")
	exercisePlayerLimiter(t, rdb, sharedmw.PlayerActionQueue, sharedmw.PlayerActionMatchResponse)

	assertNoDenials(t, match, user, game, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"xadd", "game.session.finished", "*", "payload", "{}"},
		[]any{"get", "presence:x"},
		[]any{"del", "asynq:{bot-activate:x}:active"},
		[]any{"lrem", "asynq:{bot-activate:x}:pending", "0", "x"},
		[]any{"del", "asynq:{bot-activate:x}:t:y"},
		[]any{"publish", "ws:room:x", "x"},
		[]any{"set", "session:revoked:x", "1"},
		[]any{"hset", "rl:player:room:" + uuid.NewString(), "t", "1"},
	)
}

func TestACL_NotificationService(t *testing.T) {
	skipShort(t)
	notif := testutil.NewACLRedis(t, "notification-service")
	user := notif.AddUser(t, "user-service")
	gw := notif.AddUser(t, "ws-gateway")
	rdb := notif.Client(t)

	exerciseDenylistReader(t, rdb, notif)
	exerciseStreamConsumer(t, rdb, user.Client(t), "player.banned", "notification-service")
	exercisePubSub(t, rdb, gw.Client(t), "ws:player:"+uuid.NewString())
	// notification:* tasks go from user-service (client and outbox relay)
	// to notification-service's queue.
	exerciseAsynqFlow(t, aclAsynqOpt(user), aclAsynqOpt(notif), "notification", false)
	exercisePlayerLimiter(t, rdb, sharedmw.PlayerActionNotification)

	assertNoDenials(t, notif, user, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"xadd", "player.banned", "*", "payload", "{}"},
		[]any{"sadd", "asynq:queues", "x"},
		[]any{"lpush", "asynq:{user}:pending", "x"},
		[]any{"publish", "ws:room:x", "x"},
		[]any{"hset", "rl:player:dm:" + uuid.NewString(), "t", "1"},
	)
}

func TestACL_RatingService(t *testing.T) {
	skipShort(t)
	rating := testutil.NewACLRedis(t, "rating-service")
	game := rating.AddUser(t, "game-server")
	rdb := rating.Client(t)

	exerciseDenylistReader(t, rdb, rating)
	exerciseStreamConsumer(t, rdb, game.Client(t), "game.session.finished", "rating-service")

	assertNoDenials(t, rating, game)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"xadd", "game.session.finished", "*", "payload", "{}"},
		[]any{"publish", "ws:player:x", "x"},
		[]any{"sadd", "asynq:queues", "x"},
	)
}

func TestACL_UserService(t *testing.T) {
	skipShort(t)
	user := testutil.NewACLRedis(t, "user-service")
	game := user.AddUser(t, "game-server")
	gw := user.AddUser(t, "ws-gateway")
	rdb := user.Client(t)

	exerciseDenylistWriter(t, rdb)
	for _, a := range []string{sharedmw.AdminActionBan, sharedmw.AdminActionUnban, sharedmw.AdminActionRoleChange, sharedmw.AdminActionBroadcast, sharedmw.AdminActionReportReview, sharedmw.AdminActionAllowedEmail, sharedmw.AdminActionFeedbackReview, "feedback"} {
		exerciseActorLimiter(t, rdb, a)
	}
	exercisePlayerLimiter(t, rdb, sharedmw.PlayerActionFriendRequest, sharedmw.PlayerActionFriendship, sharedmw.PlayerActionBlock, sharedmw.PlayerActionMute, sharedmw.PlayerActionProfile, sharedmw.PlayerActionSettings, sharedmw.PlayerActionReport)
	exerciseIdempotency(t, rdb, "user-service")
	exerciseStreamConsumer(t, rdb, game.Client(t), "game.session.finished", "user-service")
	exercisePubSub(t, rdb, gw.Client(t), "player.session.revoked")
	exercisePubSub(t, rdb, gw.Client(t), "admin.broadcast.sent")
	// player.unbanned has no subscriber; the publish must still be allowed.
	if err := rdb.Publish(context.Background(), "player.unbanned", "{}").Err(); err != nil {
		t.Fatalf("publish player.unbanned: %v", err)
	}
	exerciseAsynqOwnQueue(t, aclAsynqOpt(user), "user")

	assertNoDenials(t, user, game, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"xadd", "game.session.finished", "*", "payload", "{}"},
		[]any{"hset", "rl:admin:message_hide:" + uuid.NewString(), "t", "1"},
		[]any{"hset", "rl:player:dm:" + uuid.NewString(), "t", "1"},
		[]any{"publish", "ws:player:x", "x"},
		[]any{"del", "asynq:{notification}:active"},
		[]any{"lrem", "asynq:{notification}:pending", "0", "x"},
		[]any{"del", "asynq:{notification}:t:x"},
	)
}

func TestACL_WSGateway(t *testing.T) {
	skipShort(t)
	gw := testutil.NewACLRedis(t, "ws-gateway")
	rdb := gw.Client(t)

	exerciseDenylistReader(t, rdb, gw)
	// ws-gateway both publishes and subscribes room and player channels.
	exercisePubSub(t, rdb, gw.Client(t), "ws:room:"+uuid.NewString())
	exercisePubSub(t, rdb, gw.Client(t), "ws:player:"+uuid.NewString())

	assertNoDenials(t, gw)
	assertDenied(t, rdb, forbiddenEverywhere()...)
	assertDenied(t, rdb,
		[]any{"publish", "player.session.revoked", "x"},
		[]any{"publish", "admin.broadcast.sent", "x"},
		[]any{"get", "queue:ranked"},
		[]any{"set", "session:revoked:x", "1"},
	)
}

// claude-mcp reads every key with the commands the Redis MCP server uses
// (KEYS, GET) and the usual read commands, and can change nothing.
func TestACL_ClaudeMCP(t *testing.T) {
	skipShort(t)
	mcp := testutil.NewACLRedis(t, "claude-mcp")
	rdb := mcp.Client(t)
	ctx := context.Background()

	seed := mcp.Admin
	for _, c := range [][]any{
		{"set", "idem:game-server:mcp", "v"},
		{"hset", "rl:player:move:mcp", "tokens", "1"},
		{"zadd", "presence:online", "1", "mcp"},
		{"xadd", "events:session:mcp", "*", "k", "v"},
		{"sadd", "bot:known", "mcp"},
		{"rpush", "queue:mcp", "a"},
	} {
		if err := seed.Do(ctx, c...).Err(); err != nil {
			t.Fatalf("seed %v: %v", c, err)
		}
	}
	for _, c := range [][]any{
		{"keys", "*"},
		{"scan", "0", "match", "*", "count", "100"},
		{"get", "idem:game-server:mcp"},
		{"hgetall", "rl:player:move:mcp"},
		{"zrange", "presence:online", "0", "-1", "withscores"},
		{"xrange", "events:session:mcp", "-", "+"},
		{"smembers", "bot:known"},
		{"lrange", "queue:mcp", "0", "-1"},
		{"type", "queue:mcp"},
		{"ttl", "queue:mcp"},
		{"exists", "queue:mcp"},
		{"dbsize"},
		{"client", "setinfo", "lib-name", "mcp"},
		{"ping"},
	} {
		if err := rdb.Do(ctx, c...).Err(); err != nil {
			t.Errorf("%v: %v", c, err)
		}
	}

	assertNoDenials(t, mcp)
	assertDenied(t, rdb,
		[]any{"set", "idem:game-server:mcp", "x"},
		[]any{"del", "queue:mcp"},
		[]any{"hset", "rl:player:move:mcp", "tokens", "2"},
		[]any{"xadd", "events:session:mcp", "*", "k", "v"},
		[]any{"expire", "queue:mcp", "1"},
		[]any{"publish", "ws:player:x", "x"},
		[]any{"subscribe", "player.session.revoked"},
		[]any{"eval", "return 1", "0"},
		[]any{"flushall"},
		[]any{"config", "get", "*"},
		[]any{"acl", "list"},
		[]any{"info"},
		[]any{"client", "list"},
	)
	if len(mcp.Denials(t)) == 0 {
		t.Fatal("ACL log shows no denials after refused commands")
	}
}

// --- helpers -----------------------------------------------------------------

func skipShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("requires docker")
	}
}

func assertNoDenials(t *testing.T, users ...*testutil.ACLRedis) {
	t.Helper()
	for _, u := range users {
		u.AssertNoDenials(t)
	}
}

// forbiddenEverywhere lists commands no service user may run.
func forbiddenEverywhere() [][]any {
	return [][]any{
		{"flushall"},
		{"keys", "*"},
		{"config", "get", "*"},
		{"acl", "list"},
		{"info"},
		{"client", "list"},
		{"script", "flush"},
		{"set", "unrelated:key", "1"},
	}
}

// assertDenied runs each command and fails unless Redis refuses it with a
// NOPERM error.
func assertDenied(t *testing.T, rdb *redis.Client, cmds ...[]any) {
	t.Helper()
	ctx := context.Background()
	for _, c := range cmds {
		var err error
		if c[0] == "subscribe" {
			sub := rdb.Subscribe(ctx, fmt.Sprint(c[1]))
			_, err = sub.Receive(ctx)
			_ = sub.Close()
		} else {
			err = rdb.Do(ctx, c...).Err()
		}
		if err == nil || !strings.Contains(err.Error(), "NOPERM") {
			t.Errorf("%v: want NOPERM, got %v", c, err)
		}
	}
}

// exerciseStreamConsumer runs a streams.Worker for group on stream as
// consumer, fed by producer, through a handled entry, a failing entry routed
// to the DLQ, and the metrics refresh (XINFO GROUPS, XPENDING, XLEN).
func exerciseStreamConsumer(t *testing.T, consumer, producer *redis.Client, stream, group string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var handled atomic.Int64
	w := streams.NewWorker(consumer, stream, group, "c1",
		func(_ context.Context, payload []byte) error {
			if strings.Contains(string(payload), "fail") {
				return errors.New("handler failure")
			}
			handled.Add(1)
			return nil
		},
		streams.WithBlock(100*time.Millisecond),
		streams.WithMaxRetries(1),
		streams.WithClaimMinIdle(50*time.Millisecond),
		streams.WithClaimInterval(100*time.Millisecond),
		streams.WithMetricsInterval(100*time.Millisecond),
	)
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	select {
	case <-w.Started():
	case <-done:
		t.Fatalf("%s/%s: worker stopped before starting (group create refused?)", stream, group)
	}

	prod := streams.NewProducer(producer)
	if _, err := prod.Publish(ctx, stream, map[string]string{"k": "ok"}); err != nil {
		t.Fatalf("publish %s: %v", stream, err)
	}
	if _, err := prod.Publish(ctx, stream, map[string]string{"k": "fail"}); err != nil {
		t.Fatalf("publish %s: %v", stream, err)
	}

	waitFor(t, stream+" handled and DLQ", func() bool {
		n, err := consumer.XLen(ctx, stream+".dlq").Result()
		return err == nil && n >= 1 && handled.Load() >= 1
	})

	// The admin dead-letter tools (shared/deadletter) list, replay and
	// discard the group's DLQ entries with the consumer's own user.
	dls, err := w.DeadLetters(ctx, 10)
	if err != nil || len(dls) == 0 {
		t.Fatalf("%s/%s: list dead letters: %v, %d", stream, group, err, len(dls))
	}
	if err := w.ReplayDeadLetter(ctx, dls[0].ID); err == nil || errors.Is(err, streams.ErrDeadLetterNotFound) {
		t.Fatalf("%s/%s: replay of a failing entry: %v", stream, group, err)
	}
	if err := w.DiscardDeadLetter(ctx, dls[0].ID); err != nil {
		t.Fatalf("%s/%s: discard dead letter: %v", stream, group, err)
	}
	// Let the metrics loop run at least once more.
	time.Sleep(250 * time.Millisecond)
	cancel()
	<-done
}

// exerciseDenylistWriter revokes a session and reads it back.
func exerciseDenylistWriter(t *testing.T, rdb *redis.Client) {
	t.Helper()
	ctx := context.Background()
	d := sharedmw.NewRedisDenylist(rdb)
	sid := uuid.NewString()
	if err := d.Revoke(ctx, sid, uuid.NewString()); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	revoked, err := d.IsRevoked(ctx, sid)
	if err != nil || !revoked {
		t.Fatalf("IsRevoked = %v, %v; want true", revoked, err)
	}
}

// exerciseDenylistReader checks a session revoked by the admin client.
func exerciseDenylistReader(t *testing.T, rdb *redis.Client, a *testutil.ACLRedis) {
	t.Helper()
	ctx := context.Background()
	sid := uuid.NewString()
	if err := sharedmw.NewRedisDenylist(a.Admin).Revoke(ctx, sid); err != nil {
		t.Fatalf("seed revoke: %v", err)
	}
	d := sharedmw.NewRedisDenylist(rdb)
	for _, c := range []struct {
		sid  string
		want bool
	}{{sid, true}, {uuid.NewString(), false}} {
		got, err := d.IsRevoked(ctx, c.sid)
		if err != nil || got != c.want {
			t.Fatalf("IsRevoked(%s) = %v, %v; want %v", c.sid, got, err, c.want)
		}
	}
}

// exerciseActorLimiter takes a token and refunds it (both Lua scripts, run
// first by EVALSHA and then by EVAL after NOSCRIPT).
func exerciseActorLimiter(t *testing.T, rdb *redis.Client, action string) {
	t.Helper()
	exerciseLimit(t, rdb, sharedmw.ActorRateLimit{Action: action, Limit: 5, Per: time.Hour})
}

// exercisePlayerLimiter runs one take and one refund of a player budget.
func exercisePlayerLimiter(t *testing.T, rdb *redis.Client, actions ...string) {
	t.Helper()
	for _, action := range actions {
		exerciseLimit(t, rdb, sharedmw.ActorRateLimit{Scope: sharedmw.ScopePlayer, Action: action, Limit: 5, Per: time.Hour})
	}
}

func exerciseLimit(t *testing.T, rdb *redis.Client, limit sharedmw.ActorRateLimit) {
	t.Helper()
	ctx := context.Background()
	action := limit.Action
	l := sharedmw.NewActorLimiter(rdb, "acl-test")
	actor := uuid.New()
	ok, _, err := l.Allow(ctx, actor, limit)
	if err != nil || !ok {
		t.Fatalf("Allow(%s) = %v, %v", action, ok, err)
	}
	if err := l.Refund(ctx, actor, limit); err != nil {
		t.Fatalf("Refund(%s): %v", action, err)
	}
}

// exerciseIdempotency runs one request with an Idempotency-Key through the
// middleware twice: claim, store and replay a response, then a failed
// request that frees its key.
func exerciseIdempotency(t *testing.T, rdb *redis.Client, service string) {
	t.Helper()
	runs := 0
	h := sharedmw.NewIdempotency(rdb, service).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		runs++
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	caller := uuid.New()
	for _, path := range []string{"/ok", "/ok", "/fail"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set(sharedmw.IdempotencyHeader, path)
		req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), caller, "u", sharedmw.RolePlayer))
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	if runs != 2 {
		t.Fatalf("%s idempotency: handler ran %d times, want 2 (the repeat is replayed)", service, runs)
	}
}

// exercisePubSub publishes on channel and checks the subscriber receives it.
func exercisePubSub(t *testing.T, publisher, subscriber *redis.Client, channel string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sub := subscriber.Subscribe(ctx, channel)
	defer func() { _ = sub.Close() }()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe %s: %v", channel, err)
	}
	if err := publisher.Publish(ctx, channel, "hello").Err(); err != nil {
		t.Fatalf("publish %s: %v", channel, err)
	}
	msg, err := sub.ReceiveMessage(ctx)
	if err != nil || msg.Payload != "hello" {
		t.Fatalf("receive on %s: %v, %v", channel, msg, err)
	}
	if err := sub.Unsubscribe(ctx, channel); err != nil {
		t.Fatalf("unsubscribe %s: %v", channel, err)
	}
}

// exerciseAsynqOwnQueue runs a service that produces, consumes and inspects
// its own queue: delete-then-enqueue with a task ID and a delay (the timer
// and expiry pattern), an immediate task, a failing task that gets archived,
// queue metrics, and server shutdown.
func exerciseAsynqOwnQueue(t *testing.T, opt asynq.RedisClientOpt, queue string) {
	t.Helper()
	exerciseAsynqFlow(t, opt, opt, queue, true)
}

// exerciseAsynqFlow enqueues tasks on queue as producer and processes them
// with an Asynq server as consumer. The consumer also inspects the queue
// (Queues, GetQueueInfo, DeleteTask), as the services' queue collectors and
// bot-runner's reconciler do. scheduled adds a delayed task with an ID that
// the producer first deletes through its own inspector, which only services
// that own the queue do.
func exerciseAsynqFlow(t *testing.T, producer, consumer asynq.RedisClientOpt, queue string, scheduled bool) {
	t.Helper()
	var processed atomic.Int64
	mux := asynq.NewServeMux()
	mux.HandleFunc("acl:ok", func(context.Context, *asynq.Task) error {
		processed.Add(1)
		return nil
	})
	mux.HandleFunc("acl:fail", func(context.Context, *asynq.Task) error {
		return errors.New("handler failure")
	})
	srv := asynq.NewServer(consumer, asynq.Config{
		Concurrency:              2,
		Queues:                   map[string]int{queue: 1},
		LogLevel:                 asynq.FatalLevel,
		DelayedTaskCheckInterval: 100 * time.Millisecond,
		JanitorInterval:          200 * time.Millisecond,
		HealthCheckInterval:      200 * time.Millisecond,
	})
	if err := srv.Start(mux); err != nil {
		t.Fatalf("asynq server on %s: %v", queue, err)
	}
	defer srv.Shutdown()

	client := asynq.NewClient(producer)
	defer func() { _ = client.Close() }()

	want := int64(1)
	if _, err := client.Enqueue(asynq.NewTask("acl:ok", nil),
		asynq.Queue(queue), asynq.TaskID(uuid.NewString()), asynq.Retention(time.Second)); err != nil {
		t.Fatalf("enqueue on %s: %v", queue, err)
	}
	if _, err := client.Enqueue(asynq.NewTask("acl:fail", nil),
		asynq.Queue(queue), asynq.MaxRetry(0)); err != nil {
		t.Fatalf("enqueue failing task on %s: %v", queue, err)
	}
	if scheduled {
		insp := asynq.NewInspector(producer)
		defer func() { _ = insp.Close() }()
		id := "acl:delayed:" + uuid.NewString()
		if err := insp.DeleteTask(queue, id); err != nil && !errors.Is(err, asynq.ErrTaskNotFound) && !errors.Is(err, asynq.ErrQueueNotFound) {
			t.Fatalf("delete task on %s: %v", queue, err)
		}
		if _, err := client.Enqueue(asynq.NewTask("acl:ok", nil),
			asynq.Queue(queue), asynq.TaskID(id), asynq.ProcessIn(200*time.Millisecond), asynq.MaxRetry(3)); err != nil {
			t.Fatalf("schedule on %s: %v", queue, err)
		}
		// A second scheduled task, deleted before it runs (Cancel).
		cancelID := "acl:cancelled:" + uuid.NewString()
		if _, err := client.Enqueue(asynq.NewTask("acl:ok", nil),
			asynq.Queue(queue), asynq.TaskID(cancelID), asynq.ProcessIn(time.Hour)); err != nil {
			t.Fatalf("schedule on %s: %v", queue, err)
		}
		if err := insp.DeleteTask(queue, cancelID); err != nil {
			t.Fatalf("delete scheduled task on %s: %v", queue, err)
		}
		want = 2
	}

	waitFor(t, "tasks processed on "+queue, func() bool { return processed.Load() >= want })

	insp := asynq.NewInspector(consumer)
	defer func() { _ = insp.Close() }()
	waitFor(t, "failing task archived on "+queue, func() bool {
		info, err := insp.GetQueueInfo(queue)
		return err == nil && info.Archived >= 1
	})
	queues, err := insp.Queues()
	if err != nil {
		t.Fatalf("list queues: %v", err)
	}
	found := false
	for _, q := range queues {
		found = found || q == queue
	}
	if !found {
		t.Fatalf("queue %s not listed in %v", queue, queues)
	}
	// Let the heartbeater, forwarder, janitor and health check run.
	time.Sleep(1500 * time.Millisecond)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// aclAsynqOpt returns Asynq connection options authenticated as the ACL user.
func aclAsynqOpt(a *testutil.ACLRedis) asynq.RedisClientOpt {
	return asynqx.RedisOpt(a.Options())
}
