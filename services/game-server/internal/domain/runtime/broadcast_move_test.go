package runtime_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/game-server/internal/testutil"
	sharedws "github.com/recess/shared/ws"
)

// BroadcastMove must not send the raw session state (every hand) inside
// payload.session: only the per-viewer filtered payload.state.
func TestBroadcastMove_DoesNotLeakRawSessionState(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	hub := ws.NewHubWithRedis(rdb)
	fs := testutil.NewFakeStore()
	svc := runtime.New(fs, &fakeRegistry{game: &filterGame{}}, nil, rdb, nil)

	roomID, p1, p2 := uuid.New(), uuid.New(), uuid.New()
	players := []store.RoomPlayer{{RoomID: roomID, PlayerID: p1, Seat: 0}, {RoomID: roomID, PlayerID: p2, Seat: 1}}
	state, _ := (&filterGame{}).Init([]engine.Player{{ID: engine.PlayerID(p1.String())}, {ID: engine.PlayerID(p2.String())}})
	raw, _ := json.Marshal(state)
	result := runtime.MoveResult{
		Session: store.GameSession{ID: uuid.New(), RoomID: roomID, GameID: "filter-game", State: raw},
		State:   state,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p1Sub := rdb.Subscribe(ctx, sharedws.PlayerChannelKey(p1))
	defer p1Sub.Close()
	roomSub := rdb.Subscribe(ctx, sharedws.RoomChannelKey(roomID))
	defer roomSub.Close()
	for _, s := range []*redis.PubSub{p1Sub, roomSub} {
		if _, err := s.Receive(ctx); err != nil {
			t.Fatalf("subscribe: %v", err)
		}
	}

	svc.BroadcastMove(ctx, hub, result, ws.EventMoveApplied, players)

	for name, sub := range map[string]*redis.PubSub{"p1": p1Sub, "room": roomSub} {
		msg, err := sub.ReceiveMessage(ctx)
		if err != nil {
			t.Fatalf("%s: receive: %v", name, err)
		}
		payload := msg.Payload
		if name == "room" {
			var env sharedws.FilteredEnvelope
			if err := json.Unmarshal([]byte(payload), &env); err != nil {
				t.Fatalf("envelope: %v", err)
			}
			payload = string(env.Data)
		}
		var event struct {
			Payload struct {
				Session store.GameSession `json:"session"`
			} `json:"payload"`
		}
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			t.Fatalf("%s: unmarshal: %v", name, err)
		}
		if len(event.Payload.Session.State) != 0 && string(event.Payload.Session.State) != "null" {
			t.Errorf("%s: payload.session.state leaked: %s", name, event.Payload.Session.State)
		}
		if strings.Contains(payload, "secret-"+p2.String()) {
			t.Errorf("%s: p2's hand reached the payload", name)
		}
	}
}
