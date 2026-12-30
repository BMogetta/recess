package queue

import (
	"context"
	"math/rand/v2"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/domain/matchmaking"
	gamev1 "github.com/recess/shared/proto/game/v1"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
	"github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

// syncLobby and syncGame are concurrency-safe fakes that record which
// players each started session seated.
type syncLobby struct {
	lobbyv1.LobbyServiceClient
	mu    sync.Mutex
	rooms map[string][2]string
}

func (l *syncLobby) CreateRankedRoom(_ context.Context, req *lobbyv1.CreateRankedRoomRequest, _ ...grpc.CallOption) (*lobbyv1.CreateRankedRoomResponse, error) {
	id := uuid.NewString()
	l.mu.Lock()
	l.rooms[id] = [2]string{req.PlayerAId, req.PlayerBId}
	l.mu.Unlock()
	return &lobbyv1.CreateRankedRoomResponse{RoomId: id}, nil
}

type syncGame struct {
	gamev1.GameServiceClient
	started atomic.Int64
}

func (g *syncGame) StartSession(_ context.Context, _ *gamev1.StartSessionRequest, _ ...grpc.CallOption) (*gamev1.StartSessionResponse, error) {
	g.started.Add(1)
	return &gamev1.StartSessionResponse{SessionId: uuid.NewString()}, nil
}

// Two instances tick while every player queues, accepts or declines what it
// is offered, and finishes its games, and the expiry task fires on random
// proposals at any time. Against real Redis, no player may be queued while
// confirming a match, queued without metadata, or left with proposal state
// once everything has resolved.
func TestQueue_ConcurrentLifecycle_NoStuckOrDoubleBookedPlayers(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	rdb := testutil.NewTestRedisContainer(t)
	ctx := context.Background()

	lobby := &syncLobby{rooms: map[string][2]string{}}
	game := &syncGame{}
	newSvc := func() *Service {
		return &Service{
			rdb:          rdb,
			ratingClient: &stubRatingClient{},
			lobbyClient:  lobby,
			gameClient:   game,
			rankedGameID: DefaultRankedGameID,
			queueCfg:     matchmaking.DefaultQueueConfig(),
		}
	}
	instances := []*Service{newSvc(), newSvc()}

	players := make([]uuid.UUID, 16)
	for i := range players {
		players[i] = uuid.New()
	}

	// Reads the guard pair in one step so a hit is a real state.
	badState := redis.NewScript(`
local queued = redis.call('ZSCORE', KEYS[1], ARGV[1])
if queued and redis.call('EXISTS', KEYS[2]) == 1 then return 1 end
if queued and redis.call('EXISTS', KEYS[3]) == 0 then return 2 end
return 0`)

	stop := make(chan struct{})
	var bg sync.WaitGroup
	loop := func(f func()) {
		bg.Add(1)
		go func() {
			defer bg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					f()
				}
			}
		}()
	}
	for _, svc := range instances {
		loop(func() {
			svc.Tick(ctx)
			_ = rdb.Del(ctx, keyMatchmakeLock).Err()
		})
	}
	loop(func() {
		keys, _ := rdb.Keys(ctx, keyShadow+"*").Result()
		for _, k := range keys {
			if rand.IntN(4) == 0 {
				if id, err := uuid.Parse(strings.TrimPrefix(k, keyShadow)); err == nil {
					// Racing a concurrent accept/decline may legitimately error; the
					// invariants are checked on Redis state below.
					_ = instances[rand.IntN(2)].handleMatchExpiry(ctx, id)
				}
			}
		}
	})
	var violations atomic.Int64
	var firstViolation atomic.Value
	loop(func() {
		for _, p := range players {
			n, err := badState.Run(ctx, rdb,
				[]string{keyQueueSortedSet, playerMatchKey(p), metaKey(p)}, p.String()).Int()
			if err == nil && n != 0 {
				violations.Add(1)
				firstViolation.CompareAndSwap(nil, map[int]string{1: "queued while confirming", 2: "queued without metadata"}[n])
			}
		}
	})

	var clients sync.WaitGroup
	for i, p := range players {
		clients.Add(1)
		go func(i int, p uuid.UUID) {
			defer clients.Done()
			for j := 0; j < 200; j++ {
				svc := instances[(i+j)%2]
				_, _ = svc.Enqueue(ctx, p)
				if matchID, err := rdb.Get(ctx, playerMatchKey(p)).Result(); err == nil {
					id, _ := uuid.Parse(matchID)
					if rand.IntN(4) == 0 {
						_ = svc.Decline(ctx, p, id)
					} else {
						_ = svc.Accept(ctx, p, id)
					}
				}
				if sess, err := rdb.Get(ctx, inSessionKey(p)).Result(); err == nil {
					_ = svc.ClearSession(ctx, sess, []uuid.UUID{p})
				}
				if j%7 == 6 {
					_, _ = svc.Dequeue(ctx, p)
				}
			}
		}(i, p)
	}
	clients.Wait()
	close(stop)
	bg.Wait()

	if n := violations.Load(); n > 0 {
		t.Errorf("%d bad states observed, first: %v", n, firstViolation.Load())
	}
	if game.started.Load() == 0 {
		t.Fatal("no match started; the test did not exercise the accept path")
	}

	// Resolve whatever is still pending, as the expiry tasks would.
	shadows, _ := rdb.Keys(ctx, keyShadow+"*").Result()
	for _, k := range shadows {
		id, _ := uuid.Parse(strings.TrimPrefix(k, keyShadow))
		if err := instances[0].handleMatchExpiry(ctx, id); err != nil {
			t.Fatalf("final expiry sweep: %v", err)
		}
	}

	for _, pattern := range []string{keyPending + "*", keyShadow + "*", keyPlayerMatch + "*"} {
		if keys, _ := rdb.Keys(ctx, pattern).Result(); len(keys) != 0 {
			t.Errorf("%d %s keys left after every proposal resolved", len(keys), pattern)
		}
	}
	for _, pattern := range []string{keyQueueMeta + "*", keyInSession + "*", keyDeclines + "*", keyBan + "*"} {
		keys, _ := rdb.Keys(ctx, pattern).Result()
		for _, k := range keys {
			if ttl, _ := rdb.TTL(ctx, k).Result(); ttl < 0 {
				t.Errorf("key %s has no TTL", k)
			}
		}
	}
	for _, p := range players {
		n, _ := badState.Run(ctx, rdb, []string{keyQueueSortedSet, playerMatchKey(p), metaKey(p)}, p.String()).Int()
		if n != 0 {
			t.Errorf("player %s in bad final state %d", p, n)
		}
	}
}
