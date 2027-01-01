package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
)

// When the rematch claim frees the seat of an owner who withdrew, the room
// learns its new owner through owner_changed, as on a leave, so clients sent
// back to the room do not keep the old owner.
func TestRematchAfterOwnerWithdrew_BroadcastsOwnerChanged(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	hub := ws.NewHubWithRedis(rdb)
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &rootaccess.RootAccess{})
	router := api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, hub, nil, nil, nil, nil, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	gs, ids := seedRootAccessRoom(t, s, []bool{false, false, false})

	requireStatus(t, postJSONAs(t, router, "/api/v1/sessions/"+gs.ID.String()+"/surrender", ids[0], "player", map[string]any{}), http.StatusOK, "surrender")
	_ = s.FinishSession(ctx, gs.ID)
	_ = s.UpdateRoomStatus(ctx, gs.RoomID, store.RoomStatusFinished)
	if _, err := s.CreateGameResult(ctx, store.CreateGameResultParams{SessionID: gs.ID, GameID: "rootaccess", WinnerID: &ids[1]}); err != nil {
		t.Fatal(err)
	}

	sub := rdb.Subscribe(ctx, sharedws.RoomChannelKey(gs.RoomID))
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	path := "/api/v1/sessions/" + gs.ID.String() + "/rematch"
	requireStatus(t, postJSONAs(t, router, path, ids[1], "player", map[string]any{}), http.StatusOK, "first vote")
	requireStatus(t, postJSONAs(t, router, path, ids[2], "player", map[string]any{}), http.StatusOK, "last vote")

	for {
		msg, err := sub.ReceiveMessage(ctx)
		if err != nil {
			t.Fatalf("no owner_changed event: %v", err)
		}
		var env sharedws.FilteredEnvelope
		_ = json.Unmarshal([]byte(msg.Payload), &env)
		raw := env.Data
		if len(raw) == 0 {
			raw = []byte(msg.Payload)
		}
		var event struct {
			Type    string         `json:"type"`
			Payload map[string]any `json:"payload"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatalf("event: %v", err)
		}
		if event.Type != string(ws.EventOwnerChanged) {
			continue
		}
		if got := event.Payload["owner_id"]; got != ids[1].String() {
			t.Errorf("owner_changed owner_id = %v, want %s", got, ids[1])
		}
		return
	}
}
