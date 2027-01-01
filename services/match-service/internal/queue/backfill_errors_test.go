package queue

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// A scan that cannot read the queue or the bot registry activates nobody.
func TestBackfillScan_UnreadableStateActivatesNobody(t *testing.T) {
	for _, broken := range []string{keyQueueSortedSet, keyBotKnown} {
		t.Run(broken, func(t *testing.T) {
			svc, rdb, mr := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(time.Second, 3))
			human, bot := uuid.New(), uuid.New()
			enqueuePlayer(t, rdb, human, 1000, time.Now().Add(-time.Hour))
			registerBot(t, rdb, bot)
			// A key of the wrong type makes its read fail.
			mr.Del(broken)
			if err := mr.Set(broken, "x"); err != nil {
				t.Fatal(err)
			}

			svc.BackfillScan(context.Background())

			if ok, _ := rdb.SIsMember(context.Background(), keyBotAvailable, bot.String()).Result(); !ok {
				t.Fatal("bot claimed although the scan could not read its state")
			}
		})
	}
}

// An activation that cannot be sent puts the bot back in bot:available.
func TestActivateBot_FailureReturnsBotToPool(t *testing.T) {
	cases := map[string]func(*Service){
		"no asynq client": func(s *Service) { s.asynqClient = nil },
		"broker down": func(s *Service) {
			c := asynq.NewClient(asynq.RedisClientOpt{Addr: "127.0.0.1:1", DialTimeout: 50 * time.Millisecond})
			t.Cleanup(func() { _ = c.Close() })
			s.asynqClient = c
		},
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			svc, rdb, _ := newBackfillTestService(t, &ratingByPlayer{}, testBackfillCfg(time.Second, 3))
			bot := uuid.New()
			registerBot(t, rdb, bot)
			breakIt(svc)

			if svc.activateBot(context.Background(), bot, backfillTarget{id: uuid.New(), mmr: 1000}) {
				t.Fatal("activateBot reported success")
			}
			if ok, _ := rdb.SIsMember(context.Background(), keyBotAvailable, bot.String()).Result(); !ok {
				t.Fatal("bot not returned to bot:available")
			}
			if n, _ := rdb.Exists(context.Background(), keyBackfillPair+bot.String()).Result(); n != 0 {
				t.Fatal("reservation left behind")
			}
		})
	}
}
