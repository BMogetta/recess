package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	sharedws "github.com/recess/shared/ws"
)

const testDealSecret = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff" // gitleaks:allow (test fixture, not a secret)

// keepAllFilterGame has a StateFilter that forgets to remove the deal
// secret: the runtime must remove it anyway.
type keepAllFilterGame struct{ stubGame }

func (keepAllFilterGame) FilterState(state engine.GameState, _ engine.PlayerID) engine.GameState {
	return state
}

// playersErrStore fails to list room players.
type playersErrStore struct{ *testutil.FakeStore }

func (playersErrStore) ListRoomPlayers(context.Context, uuid.UUID) ([]store.RoomPlayer, error) {
	return nil, errors.New("store down")
}

func secretState(p1 uuid.UUID) engine.GameState {
	return engine.GameState{
		CurrentPlayerID: engine.PlayerID(p1.String()),
		Data:            map[string]any{"hand": "secret-card", dealrand.StateKey: testDealSecret},
	}
}

// receiveAll broadcasts with send and returns the raw messages the room
// channel and p1's channel received.
func receiveAll(t *testing.T, rdb *redis.Client, roomID, p1 uuid.UUID, wantPlayer bool, send func(ctx context.Context)) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	subs := map[string]*redis.PubSub{"room": rdb.Subscribe(ctx, sharedws.RoomChannelKey(roomID))}
	if wantPlayer {
		subs["p1"] = rdb.Subscribe(ctx, sharedws.PlayerChannelKey(p1))
	}
	for _, s := range subs {
		defer s.Close()
		if _, err := s.Receive(ctx); err != nil {
			t.Fatalf("subscribe: %v", err)
		}
	}
	send(ctx)
	var out []string
	for name, s := range subs {
		msg, err := s.ReceiveMessage(ctx)
		if err != nil {
			t.Fatalf("%s: receive: %v", name, err)
		}
		out = append(out, msg.Payload)
	}
	return out
}

func assertNoDealSecret(t *testing.T, name string, msgs []string) {
	t.Helper()
	for _, m := range msgs {
		if strings.Contains(m, testDealSecret) || strings.Contains(m, dealrand.StateKey) {
			t.Errorf("%s: a broadcast carries the deal secret: %s", name, m)
		}
	}
}

func TestBroadcastMove_NeverSendsTheDealSecret(t *testing.T) {
	for name, tc := range map[string]struct {
		reg        engine.Registry
		wantPlayer bool
	}{
		"no state filter":     {reg: &fakeRegistry{game: &stubGame{}}},
		"filter keeps it":     {reg: &fakeRegistry{game: &keepAllFilterGame{}}, wantPlayer: true},
		"game not registered": {reg: missingRegistry{}},
	} {
		t.Run(name, func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			svc := runtime.New(testutil.NewFakeStore(), tc.reg, nil, rdb, nil)
			roomID, p1 := uuid.New(), uuid.New()
			state := secretState(p1)
			raw, _ := json.Marshal(state)
			result := runtime.MoveResult{
				Session: store.GameSession{ID: uuid.New(), RoomID: roomID, GameID: "stub", State: raw},
				State:   state,
			}
			players := []store.RoomPlayer{{RoomID: roomID, PlayerID: p1, Seat: 0}}
			msgs := receiveAll(t, rdb, roomID, p1, tc.wantPlayer, func(ctx context.Context) {
				svc.BroadcastMove(ctx, ws.NewHubWithRedis(rdb), result, ws.EventMoveApplied, players)
			})
			assertNoDealSecret(t, name, msgs)
			if name == "game not registered" && strings.Contains(msgs[0], "secret-card") {
				t.Errorf("an unknown game's state was sent: %s", msgs[0])
			}
		})
	}
}

func TestBroadcastSessionStarted_NeverSendsTheDealSecret(t *testing.T) {
	roomID, p1 := uuid.New(), uuid.New()
	withPlayers := func() *testutil.FakeStore {
		fs := testutil.NewFakeStore()
		fs.RoomPlayers[roomID] = []store.RoomPlayer{{RoomID: roomID, PlayerID: p1, Seat: 0}}
		return fs
	}
	raw, _ := json.Marshal(secretState(p1))
	for name, tc := range map[string]struct {
		st         store.Store
		reg        engine.Registry
		state      []byte
		wantPlayer bool
	}{
		"no state filter":       {st: withPlayers(), reg: &fakeRegistry{game: &stubGame{}}, state: raw, wantPlayer: true},
		"filter keeps it":       {st: withPlayers(), reg: &fakeRegistry{game: &keepAllFilterGame{}}, state: raw, wantPlayer: true},
		"game not registered":   {st: withPlayers(), reg: missingRegistry{}, state: raw},
		"players unavailable":   {st: playersErrStore{withPlayers()}, reg: &fakeRegistry{game: &keepAllFilterGame{}}, state: raw},
		"state does not decode": {st: withPlayers(), reg: &fakeRegistry{game: &keepAllFilterGame{}}, state: []byte(`{"data":` + testDealSecret)},
	} {
		t.Run(name, func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			svc := runtime.New(tc.st, tc.reg, nil, rdb, nil)
			session := store.GameSession{ID: uuid.New(), RoomID: roomID, GameID: "stub", State: tc.state}
			msgs := receiveAll(t, rdb, roomID, p1, tc.wantPlayer, func(ctx context.Context) {
				svc.BroadcastSessionStarted(ctx, ws.NewHubWithRedis(rdb), session)
			})
			assertNoDealSecret(t, name, msgs)
		})
	}
}
