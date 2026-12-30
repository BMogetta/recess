package queue

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

// pendingPairs returns the player pairs of every pending proposal.
func pendingPairs(t *testing.T, svc *Service) [][2]string {
	t.Helper()
	ctx := context.Background()
	keys, err := svc.rdb.Keys(ctx, keyPending+"*").Result()
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	var out [][2]string
	for _, k := range keys {
		f, err := svc.rdb.HGetAll(ctx, k).Result()
		if err != nil {
			t.Fatalf("hgetall %s: %v", k, err)
		}
		out = append(out, [2]string{f["player_a"], f["player_b"]})
	}
	return out
}

func samePair(p [2]string, a, b uuid.UUID) bool {
	return (p[0] == a.String() && p[1] == b.String()) || (p[0] == b.String() && p[1] == a.String())
}

// BackfillScan records which human the bot was activated for, with a TTL,
// so the tick can pair them once the bot joins.
func TestBackfillScan_RecordsPair(t *testing.T) {
	human, bot := uuid.New(), uuid.New()
	rc := &ratingByPlayer{mmrs: map[string]float64{bot.String(): 1000}}
	svc, rdb, mr := newBackfillTestService(t, rc, testBackfillCfg(time.Second, 3))
	enqueuePlayer(t, rdb, human, 1000, time.Now().Add(-time.Minute))
	registerBot(t, rdb, bot)

	svc.BackfillScan(context.Background())

	got, err := rdb.Get(context.Background(), keyBackfillPair+bot.String()).Result()
	if err != nil || got != human.String() {
		t.Fatalf("backfill pair = %q (%v), want %s", got, err, human)
	}
	if ttl := mr.TTL(keyBackfillPair + bot.String()); ttl <= 0 || ttl > backfillPairTTL {
		t.Errorf("backfill pair TTL = %s, want (0, %s]", ttl, backfillPairTTL)
	}
}

// The human-bot pair created by backfill does not have to fit the spread:
// the bot just joined, so its zero-wait spread (120 MMR) would never accept
// a 400 MMR gap.
func TestFindAndPropose_BackfillPairSkipsSpread(t *testing.T) {
	svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(time.Second, 3))
	ctx := context.Background()
	human, bot := uuid.New(), uuid.New()
	registerBot(t, rdb, bot)
	enqueuePlayer(t, rdb, human, 1500, time.Now().Add(-2*time.Minute))
	enqueuePlayer(t, rdb, bot, 1900, time.Now())

	svc.FindAndPropose(ctx)
	if pairs := pendingPairs(t, svc); len(pairs) != 0 {
		t.Fatalf("paired outside the spread without a backfill record: %v", pairs)
	}

	if err := rdb.Set(ctx, keyBackfillPair+bot.String(), human.String(), backfillPairTTL).Err(); err != nil {
		t.Fatal(err)
	}
	svc.FindAndPropose(ctx)
	pairs := pendingPairs(t, svc)
	if len(pairs) != 1 || !samePair(pairs[0], human, bot) {
		t.Fatalf("pending pairs = %v, want the human with its backfill bot", pairs)
	}
	if n, _ := rdb.Exists(ctx, keyBackfillPair+bot.String()).Result(); n != 0 {
		t.Error("backfill pair not cleared after the proposal")
	}
}

// Human-human pairs keep the normal spread and go first: a human who fits
// another human is not handed to the bot activated for them.
func TestFindAndPropose_HumanPairBeatsBackfillPair(t *testing.T) {
	svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(time.Second, 3))
	ctx := context.Background()
	human, other, bot := uuid.New(), uuid.New(), uuid.New()
	registerBot(t, rdb, bot)
	enqueuePlayer(t, rdb, human, 1500, time.Now().Add(-2*time.Minute))
	enqueuePlayer(t, rdb, other, 1550, time.Now())
	enqueuePlayer(t, rdb, bot, 1900, time.Now())
	if err := rdb.Set(ctx, keyBackfillPair+bot.String(), human.String(), backfillPairTTL).Err(); err != nil {
		t.Fatal(err)
	}

	svc.FindAndPropose(ctx)
	pairs := pendingPairs(t, svc)
	if len(pairs) != 1 || !samePair(pairs[0], human, other) {
		t.Fatalf("pending pairs = %v, want the two humans", pairs)
	}
	if _, err := rdb.ZScore(ctx, keyQueueSortedSet, bot.String()).Result(); err != nil {
		t.Errorf("bot should stay queued: %v", err)
	}
}

// A backfill record whose human is no longer queued pairs nothing.
func TestFindAndPropose_BackfillPairWithoutHuman(t *testing.T) {
	svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(time.Second, 3))
	ctx := context.Background()
	gone, other, bot := uuid.New(), uuid.New(), uuid.New()
	registerBot(t, rdb, bot)
	enqueuePlayer(t, rdb, other, 1000, time.Now())
	enqueuePlayer(t, rdb, bot, 1900, time.Now())
	if err := rdb.Set(ctx, keyBackfillPair+bot.String(), gone.String(), backfillPairTTL).Err(); err != nil {
		t.Fatal(err)
	}

	svc.FindAndPropose(ctx)
	if pairs := pendingPairs(t, svc); len(pairs) != 0 {
		t.Fatalf("pending pairs = %v, want none", pairs)
	}
}
