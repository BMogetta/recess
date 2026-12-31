package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/testutil"
)

// The queue's Redis traffic, run as the match-service ACL user documented in
// shared/redis-keymap.md: enqueue, proposal, the status read, accept,
// decline strikes and the ban they lead to, the expiry task, platform bans,
// session clearing, backfill reservations (including the bot activation it
// enqueues on the bot's queue) and their release. The server must refuse
// nothing.
func TestQueue_RunsAsMatchServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "match-service")
	rdb := acl.Client(t)
	admin := acl.Admin
	ctx := context.Background()

	asynqClient := asynq.NewClient(aclAsynqOpt(acl))
	t.Cleanup(func() { _ = asynqClient.Close() })
	asynqInspector := asynq.NewInspector(aclAsynqOpt(acl))
	t.Cleanup(func() { _ = asynqInspector.Close() })

	svc := New(rdb, &stubRatingClient{}, &syncLobby{rooms: map[string][2]string{}}, &syncGame{},
		DefaultRankedGameID, asynqClient, asynqInspector)

	matchOf := func(p uuid.UUID) uuid.UUID {
		t.Helper()
		v, err := admin.Get(ctx, playerMatchKey(p)).Result()
		if err != nil {
			t.Fatalf("no proposal for %s: %v", p, err)
		}
		return uuid.MustParse(v)
	}
	propose := func(a, b uuid.UUID) uuid.UUID {
		t.Helper()
		for _, p := range []uuid.UUID{a, b} {
			if _, err := svc.Enqueue(ctx, p); err != nil {
				t.Fatalf("enqueue %s: %v", p, err)
			}
		}
		svc.Tick(ctx)
		return matchOf(a)
	}

	// Accepted match: session starts, wait samples recorded, then the
	// session finishes and the guard is cleared.
	a, b := uuid.New(), uuid.New()
	m := propose(a, b)
	if info, err := svc.Status(ctx, a); err != nil || info.Status != StateMatchFound {
		t.Fatalf("Status = %+v, %v; want match_found", info, err)
	}
	for _, p := range []uuid.UUID{a, b} {
		if err := svc.Accept(ctx, p, m); err != nil {
			t.Fatalf("accept %s: %v", p, err)
		}
	}
	sessionID, err := admin.Get(ctx, inSessionKey(a)).Result()
	if err != nil {
		t.Fatalf("no in-session guard: %v", err)
	}
	if err := svc.ClearSession(ctx, sessionID, []uuid.UUID{a, b}); err != nil {
		t.Fatalf("clear session: %v", err)
	}

	// Declines up to the strike threshold, which issues a matchmaking ban.
	c := uuid.New()
	for i := 0; i < DeclinePenaltyThreshold; i++ {
		d := uuid.New()
		m := propose(c, d)
		if err := svc.Decline(ctx, c, m); err != nil {
			t.Fatalf("decline %d: %v", i, err)
		}
		if _, err := svc.Dequeue(ctx, d); err != nil {
			t.Fatalf("dequeue: %v", err)
		}
	}
	if info, err := svc.BanStatus(ctx, c); err != nil || !info.Banned {
		t.Fatalf("BanStatus = %+v, %v; want banned", info, err)
	}

	// Expiry with one acceptor, then a platform ban of the re-queued player.
	e, f := uuid.New(), uuid.New()
	m = propose(e, f)
	if err := svc.Accept(ctx, e, m); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if err := svc.handleMatchExpiry(ctx, m); err != nil {
		t.Fatalf("expiry: %v", err)
	}
	until := time.Now().Add(time.Hour)
	if _, err := svc.RemoveBanned(ctx, e, &until); err != nil {
		t.Fatalf("remove banned: %v", err)
	}

	// Backfill: a waiting human gets a bot reserved and its activation
	// enqueued; once the human leaves, the reservation is released.
	bot := uuid.New()
	for _, k := range []string{keyBotKnown, keyBotAvailable} {
		if err := admin.SAdd(ctx, k, bot.String()).Err(); err != nil {
			t.Fatalf("seed %s: %v", k, err)
		}
	}
	svc.SetBackfillConfig(BackfillConfig{Enabled: true, Threshold: 0, MaxActive: 3})
	h := uuid.New()
	if _, err := svc.Enqueue(ctx, h); err != nil {
		t.Fatalf("enqueue human: %v", err)
	}
	if info, err := svc.Status(ctx, h); err != nil || info.Status != StateQueued {
		t.Fatalf("Status = %+v, %v; want queued", info, err)
	}
	svc.BackfillScan(ctx)
	if n, err := admin.Exists(ctx, keyBackfillPair+bot.String()).Result(); err != nil || n != 1 {
		t.Fatalf("bot not reserved: %d, %v", n, err)
	}
	if n, err := admin.LLen(ctx, "asynq:{"+BotActivateQueue(bot)+"}:pending").Result(); err != nil || n != 1 {
		t.Fatalf("activation not enqueued: %d, %v", n, err)
	}
	if _, err := svc.Dequeue(ctx, h); err != nil {
		t.Fatalf("dequeue human: %v", err)
	}
	svc.BackfillScan(ctx)
	if err := svc.ResetPlayer(ctx, h); err != nil {
		t.Fatalf("reset player: %v", err)
	}

	// No-show cooldown: count, redelivery, refused enqueue, status, reset.
	n, session := uuid.New(), uuid.NewString()
	for range 2 {
		if _, err := svc.RecordNoShow(ctx, session, n); err != nil {
			t.Fatalf("record no-show: %v", err)
		}
	}
	var cd *ErrNoShowCooldown
	if _, err := svc.Enqueue(ctx, n); !errors.As(err, &cd) {
		t.Fatalf("enqueue during cooldown: %v", err)
	}
	if info, err := svc.CooldownStatus(ctx, n); err != nil || info.Reason != CooldownReasonNoShow {
		t.Fatalf("CooldownStatus = %+v, %v", info, err)
	}
	if err := svc.ResetNoShows(ctx, []uuid.UUID{n}); err != nil {
		t.Fatalf("reset no-shows: %v", err)
	}

	acl.AssertNoDenials(t)

	// The queue may not touch another service's keys.
	if err := rdb.Get(ctx, "presence:"+uuid.NewString()).Err(); err == nil || err == redis.Nil {
		t.Errorf("GET presence:* as match-service: want NOPERM, got %v", err)
	}
}

// aclAsynqOpt returns Asynq connection options authenticated as the ACL user.
func aclAsynqOpt(a *testutil.ACLRedis) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{Addr: a.Addr, Username: a.User, Password: a.Password}
}
