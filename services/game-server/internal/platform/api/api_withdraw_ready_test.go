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
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	sharedEvents "github.com/recess/shared/events"
	sharedws "github.com/recess/shared/ws"
	"github.com/redis/go-redis/v9"
)

// Seats bot, bot, H2 (not ready), H1 (ready), ranked, in the ready check.
// H2 surrenders, then H1, which leaves only bots: the session ends as a
// ready timeout and H1, although ready, is not the winner in any of the four
// places that name one: the stored result, game.session.finished, the
// game_over broadcast the surrender sends and the game_over session event.
func TestSurrenderBeforeStart_ReadyLeaverIsNeverTheWinner(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	hub := ws.NewHubWithRedis(rdb)
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &rootaccess.RootAccess{})
	ev := events.New(rdb, s)
	// The session events the finish persists.
	var persisted []store.CreateSessionEventParams
	s.OnBulkCreateSessionEvents = func(_ context.Context, params []store.CreateSessionEventParams) error {
		persisted = append(persisted, params...)
		return nil
	}
	router := api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, ev, rdb, nil), s, hub, nil, nil, nil, nil, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	gs, ids := seedRootAccessRoom(t, s, []bool{true, true, false, false})
	h2, h1 := ids[2], ids[3]
	gs.Mode = store.SessionModeRanked
	gs.ReadyPlayers = []string{ids[0].String(), ids[1].String(), h1.String()}
	s.Sessions[gs.ID] = gs

	sub := rdb.Subscribe(ctx, sharedws.RoomChannelKey(gs.RoomID))
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	path := "/api/v1/sessions/" + gs.ID.String() + "/surrender"
	requireStatus(t, postJSONAs(t, router, path, h2, "player", map[string]any{}), http.StatusOK, "H2 surrender")
	requireStatus(t, postJSONAs(t, router, path, h1, "player", map[string]any{}), http.StatusOK, "H1 surrender")

	// 1. The stored result.
	res := s.GameResults[gs.ID]
	if res.EndedBy != store.EndedByReadyTimeout || res.WinnerID == nil || *res.WinnerID == h1 {
		t.Errorf("stored result ended_by=%s winner=%v, want ready_timeout won by a bot", res.EndedBy, res.WinnerID)
	}
	for _, p := range s.GameResultPlayers[gs.ID] {
		if (p.PlayerID == h1 || p.PlayerID == h2) && p.Outcome != store.OutcomeForgeit {
			t.Errorf("stored outcome of leaver %s = %s, want forfeit", p.PlayerID, p.Outcome)
		}
	}

	// 2. game.session.finished.
	if len(s.Outbox) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(s.Outbox))
	}
	var evt sharedEvents.GameSessionFinished
	_ = json.Unmarshal(s.Outbox[0].Payload, &evt)
	if evt.WinnerID == h1.String() || evt.EndedBy != sharedEvents.EndedByReadyTimeout {
		t.Errorf("event winner=%s ended_by=%s", evt.WinnerID, evt.EndedBy)
	}
	for _, p := range evt.Players {
		if (p.PlayerID == h1.String() || p.PlayerID == h2.String()) && p.Outcome != sharedEvents.OutcomeForfeit {
			t.Errorf("event outcome of leaver %s = %s, want forfeit", p.PlayerID, p.Outcome)
		}
	}

	// 3. The game_over broadcast.
	for {
		msg, err := sub.ReceiveMessage(ctx)
		if err != nil {
			t.Fatalf("no game_over broadcast: %v", err)
		}
		var env sharedws.FilteredEnvelope
		_ = json.Unmarshal([]byte(msg.Payload), &env)
		raw := env.Data
		if len(raw) == 0 {
			raw = []byte(msg.Payload)
		}
		var event struct {
			Type    string `json:"type"`
			Payload struct {
				Result struct {
					WinnerID *string `json:"winner_id"`
					EndedBy  string  `json:"ended_by"`
				} `json:"result"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(raw, &event); err != nil || event.Type != string(ws.EventGameOver) {
			continue
		}
		if w := event.Payload.Result.WinnerID; w == nil || *w == h1.String() || event.Payload.Result.EndedBy != string(store.EndedByReadyTimeout) {
			t.Errorf("game_over broadcast result = %+v, want ready_timeout won by a bot", event.Payload.Result)
		}
		break
	}

	// 4. The game_over session event.
	found := false
	for _, e := range persisted {
		if e.SessionID != gs.ID || e.EventType != string(events.TypeGameOver) {
			continue
		}
		found = true
		var p struct {
			WinnerID *string `json:"winner_id"`
		}
		_ = json.Unmarshal(e.Payload, &p)
		if p.WinnerID == nil || *p.WinnerID == h1.String() {
			t.Errorf("game_over session event winner = %v, want a bot", p.WinnerID)
		}
	}
	if !found {
		t.Error("no game_over session event")
	}
}
