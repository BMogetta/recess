package queue

import (
	"context"
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	sharedws "github.com/recess/shared/ws"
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

// activations returns the pending activations as bot ID -> human ID and
// deletes them, as bot-runner picking them up would.
func drainActivations(t *testing.T, svc *Service) map[string]string {
	t.Helper()
	insp := asynq.NewInspector(asynq.RedisClientOpt{Addr: svc.rdb.Options().Addr})
	defer func() { _ = insp.Close() }()
	out := map[string]string{}
	for _, task := range pendingActivations(t, insp) {
		var p activatePayload
		if err := json.Unmarshal(task.Payload, &p); err != nil {
			t.Fatal(err)
		}
		out[p.PlayerID] = p.HumanID
		if err := insp.DeleteTask(task.Queue, task.ID); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// Two humans 1000 MMR apart never come within each other's spread before the
// queue limit. Each gets its own closest bot once past the threshold, and the
// next tick pairs each human with its bot.
func TestBackfill_TwoFarApartHumansEachGetABot(t *testing.T) {
	h1, h2, b1, b2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rc := &ratingByPlayer{mmrs: map[string]float64{b1.String(): 1050, b2.String(): 1950}}
	svc, rdb, _ := newBackfillTestService(t, rc, testBackfillCfg(15*time.Second, 3))
	ctx := context.Background()
	joined := time.Now().Add(-30 * time.Second)
	enqueuePlayer(t, rdb, h1, 1000, joined)
	enqueuePlayer(t, rdb, h2, 2000, joined)
	registerBot(t, rdb, b1)
	registerBot(t, rdb, b2)

	svc.Tick(ctx)
	got := drainActivations(t, svc)
	if len(got) != 2 || got[b1.String()] != h1.String() || got[b2.String()] != h2.String() {
		t.Fatalf("activations = %v, want %s->%s and %s->%s", got, b1, h1, b2, h2)
	}

	// bot-runner queues both bots; the next tick pairs each with its human.
	enqueuePlayer(t, rdb, b1, 1050, time.Now())
	enqueuePlayer(t, rdb, b2, 1950, time.Now())
	svc.Tick(ctx)
	pairs := pendingPairs(t, svc)
	if len(pairs) != 2 {
		t.Fatalf("pending pairs = %v, want 2", pairs)
	}
	for _, p := range pairs {
		if !samePair(p, h1, b1) && !samePair(p, h2, b2) {
			t.Errorf("unexpected pair %v", p)
		}
	}
	if extra := drainActivations(t, svc); len(extra) != 0 {
		t.Errorf("extra activations after pairing: %v", extra)
	}
}

// A human with an acceptable human candidate is not backfilled, even past
// the threshold.
func TestBackfillScan_HumanWithAcceptableCandidateNotBackfilled(t *testing.T) {
	bot := uuid.New()
	rc := &ratingByPlayer{mmrs: map[string]float64{bot.String(): 1000}}
	svc, rdb, _ := newBackfillTestService(t, rc, testBackfillCfg(15*time.Second, 3))
	enqueuePlayer(t, rdb, uuid.New(), 1000, time.Now().Add(-time.Minute))
	// Fresh, so the pair's allowed gap is the zero-wait 120 MMR: 50 fits.
	enqueuePlayer(t, rdb, uuid.New(), 1050, time.Now())
	registerBot(t, rdb, bot)

	svc.BackfillScan(context.Background())
	if got := drainActivations(t, svc); len(got) != 0 {
		t.Fatalf("activations = %v, want none", got)
	}
}

// Bots go one per human, longest waiter first, and never past MaxActive.
func TestBackfillScan_OneBotPerHumanWithinMaxActive(t *testing.T) {
	h1, h2, h3 := uuid.New(), uuid.New(), uuid.New()
	b1, b2 := uuid.New(), uuid.New()
	rc := &ratingByPlayer{mmrs: map[string]float64{b1.String(): 1500, b2.String(): 1500}}
	svc, rdb, _ := newBackfillTestService(t, rc, testBackfillCfg(15*time.Second, 2))
	enqueuePlayer(t, rdb, h1, 1000, time.Now().Add(-90*time.Second))
	enqueuePlayer(t, rdb, h2, 2000, time.Now().Add(-60*time.Second))
	enqueuePlayer(t, rdb, h3, 3000, time.Now().Add(-30*time.Second))
	registerBot(t, rdb, b1)
	registerBot(t, rdb, b2)
	registerBot(t, rdb, uuid.New()) // a third bot, beyond MaxActive

	svc.BackfillScan(context.Background())
	got := drainActivations(t, svc)
	if len(got) != 2 {
		t.Fatalf("activations = %v, want 2 (MaxActive)", got)
	}
	humans := map[string]bool{}
	for _, h := range got {
		if humans[h] {
			t.Fatalf("human %s got two bots: %v", h, got)
		}
		humans[h] = true
	}
	if !humans[h1.String()] || !humans[h2.String()] {
		t.Errorf("activations = %v, want the two longest waiters %s and %s", got, h1, h2)
	}
}

// A human who got a human match meanwhile releases their reserved bot: the
// reservation goes, and a bot that already queued is taken out of the queue
// and told so.
func TestBackfillScan_ReleasesBotOfMatchedHuman(t *testing.T) {
	svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(15*time.Second, 3))
	ctx := context.Background()
	human, bot := uuid.New(), uuid.New()
	if err := rdb.SAdd(ctx, keyBotKnown, bot.String()).Err(); err != nil {
		t.Fatal(err)
	}
	enqueuePlayer(t, rdb, bot, 1500, time.Now())
	if err := rdb.Set(ctx, keyBackfillPair+bot.String(), human.String(), backfillPairTTL).Err(); err != nil {
		t.Fatal(err)
	}
	events := collectEvents(t, svc, bot)

	svc.BackfillScan(ctx) // the human is no longer queued

	if n, _ := rdb.Exists(ctx, keyBackfillPair+bot.String()).Result(); n != 0 {
		t.Error("reservation not released")
	}
	if _, err := rdb.ZScore(ctx, keyQueueSortedSet, bot.String()).Result(); err == nil {
		t.Error("released bot still queued")
	}
	if !hasEvent(events()[bot], sharedws.EventQueueLeft, "backfill_released") {
		t.Error("released bot not told with queue_left backfill_released")
	}
}

// A reserved bot is kept out of the matchmaker: a fresh human within its
// spread must not take it from the human it was reserved for.
func TestFindAndPropose_ReservedBotOnlyForItsHuman(t *testing.T) {
	svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(15*time.Second, 3))
	ctx := context.Background()
	human, other, bot := uuid.New(), uuid.New(), uuid.New()
	if err := rdb.SAdd(ctx, keyBotKnown, bot.String()).Err(); err != nil {
		t.Fatal(err)
	}
	enqueuePlayer(t, rdb, human, 1000, time.Now().Add(-time.Minute))
	enqueuePlayer(t, rdb, bot, 1500, time.Now())
	enqueuePlayer(t, rdb, other, 1510, time.Now())
	if err := rdb.Set(ctx, keyBackfillPair+bot.String(), human.String(), backfillPairTTL).Err(); err != nil {
		t.Fatal(err)
	}

	svc.FindAndPropose(ctx)
	pairs := pendingPairs(t, svc)
	if len(pairs) != 1 || !samePair(pairs[0], human, bot) {
		t.Fatalf("pending pairs = %v, want the human with its reserved bot", pairs)
	}
}

// TestBackfill_SimulatedLoad_NoHumanReachesQueueLimit runs the tick on a
// simulated clock for 20 minutes with humans arriving at random MMRs and a
// pool of bots. bot-runner is simulated: an activation queues its bot at
// once, and a proposal ends at once with any bot back in bot:available.
// While bots are available, no human may wait anywhere near the queue limit.
func TestBackfill_SimulatedLoad_NoHumanReachesQueueLimit(t *testing.T) {
	botMMRs := map[string]float64{}
	var bots []uuid.UUID
	for _, mmr := range []float64{900, 1200, 1500, 1800, 2100, 2400} {
		id := uuid.New()
		bots = append(bots, id)
		botMMRs[id.String()] = mmr
	}
	const threshold = 15 * time.Second
	svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{mmrs: botMMRs}, testBackfillCfg(threshold, len(bots)))
	for _, b := range bots {
		registerBot(t, rdb, b)
	}
	ctx := context.Background()
	simNow := time.Now().Truncate(time.Second)
	svc.clock = func() time.Time { return simNow }

	rng := rand.New(rand.NewSource(11))
	joined := map[string]time.Time{}
	var maxWait time.Duration
	matchedHumans := 0
	for tick := 0; tick < 1200; tick++ {
		if rng.Intn(6) == 0 {
			h := uuid.New()
			enqueuePlayer(t, rdb, h, float64(800+rng.Intn(1800)), simNow)
			joined[h.String()] = simNow
		}

		svc.Tick(ctx)

		for botID := range drainActivations(t, svc) {
			id := uuid.MustParse(botID)
			enqueuePlayer(t, rdb, id, botMMRs[botID], simNow)
		}

		keys, err := rdb.Keys(ctx, keyPending+"*").Result()
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range keys {
			f, _ := rdb.HGetAll(ctx, k).Result()
			for _, p := range []string{f["player_a"], f["player_b"]} {
				if at, ok := joined[p]; ok {
					maxWait = max(maxWait, simNow.Sub(at))
					delete(joined, p)
					matchedHumans++
				}
				if _, isBot := botMMRs[p]; isBot {
					_ = rdb.SAdd(ctx, keyBotAvailable, p).Err()
				}
				_ = rdb.Del(ctx, playerMatchKey(uuid.MustParse(p))).Err()
			}
			matchID := strings.TrimPrefix(k, keyPending)
			_ = rdb.Del(ctx, k, keyShadow+matchID).Err()
		}

		simNow = simNow.Add(time.Second)
	}
	for _, at := range joined {
		maxWait = max(maxWait, simNow.Sub(at))
	}

	t.Logf("matched %d humans, longest wait %s", matchedHumans, maxWait)
	if matchedHumans < 100 {
		t.Fatalf("only %d humans matched, the simulation is not exercising the queue", matchedHumans)
	}
	// Threshold, one tick to activate, one to pair, plus slack for a human
	// held by a candidate who is matched with someone else first.
	if bound := threshold + 30*time.Second; maxWait > bound {
		t.Fatalf("a human waited %s, bound %s (queue limit %s)", maxWait, bound, QueueMetaTTL)
	}
}
