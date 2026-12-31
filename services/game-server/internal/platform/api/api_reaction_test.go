package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	sharedmw "github.com/recess/shared/middleware"
	sharedws "github.com/recess/shared/ws"
)

type reactionFixture struct {
	router    http.Handler
	fs        *fakeStore
	rdb       *redis.Client
	roomID    uuid.UUID
	sessionID uuid.UUID
	seated    uuid.UUID
	other     uuid.UUID
}

func newReactionFixture(t *testing.T) reactionFixture {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	hub := ws.NewHubWithRedis(rdb)

	fs := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	rt := runtime.New(fs, reg, nil, rdb, nil)
	router := api.NewRouter(lobby.New(fs, reg), rt, fs, hub, nil, nil, nil, nil, nil, nil)

	f := reactionFixture{
		router: router, fs: fs, rdb: rdb,
		roomID: uuid.New(), sessionID: uuid.New(), seated: uuid.New(), other: uuid.New(),
	}
	fs.Rooms[f.roomID] = store.Room{
		ID: f.roomID, GameID: "stub", OwnerID: f.seated,
		Status: store.RoomStatusInProgress, MaxPlayers: 2,
	}
	fs.RoomPlayers[f.roomID] = []store.RoomPlayer{
		{RoomID: f.roomID, PlayerID: f.seated, Seat: 0},
		{RoomID: f.roomID, PlayerID: f.other, Seat: 1},
	}
	fs.Sessions[f.sessionID] = store.GameSession{
		ID: f.sessionID, RoomID: f.roomID, GameID: "stub",
		State:      []byte(`{"current_player_id":"","data":{}}`),
		LastMoveAt: time.Now(), StartedAt: time.Now(),
	}
	return f
}

func (f reactionFixture) send(playerID uuid.UUID, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/"+f.sessionID.String()+"/reactions", strings.NewReader(body))
	req = req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "u", "player"))
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

func TestSendReaction_BroadcastsToRoom(t *testing.T) {
	f := newReactionFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sub := f.rdb.Subscribe(ctx, sharedws.RoomChannelKey(f.roomID))
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	w := f.send(f.seated, `{"reaction":"good_game"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("send: got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response: %v", err)
	}
	if resp["reaction"] != "good_game" || resp["player_id"] != f.seated.String() || resp["session_id"] != f.sessionID.String() {
		t.Errorf("response = %v", resp)
	}
	if _, ok := resp["room_id"]; ok {
		t.Errorf("response carries room_id: %v", resp)
	}

	msg, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	env, err := sharedws.DecodeRoomMessage([]byte(msg.Payload))
	if err != nil {
		t.Fatalf("envelope: %v", err)
	}
	if env.Spectators || env.Participants {
		t.Errorf("reaction must reach the whole room, got spectators=%v participants=%v", env.Spectators, env.Participants)
	}
	var event struct {
		Type    string         `json:"type"`
		Payload map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(env.Data, &event); err != nil {
		t.Fatalf("event: %v", err)
	}
	if event.Type != string(sharedws.EventQuickReaction) {
		t.Fatalf("event type = %q, want %q", event.Type, sharedws.EventQuickReaction)
	}
	if event.Payload["reaction_id"] != resp["reaction_id"] || event.Payload["reaction"] != "good_game" {
		t.Errorf("event payload = %v, response = %v", event.Payload, resp)
	}
}

func TestSendReaction_Refusals(t *testing.T) {
	tests := []struct {
		name   string
		player func(f reactionFixture) uuid.UUID
		body   string
		setup  func(f reactionFixture)
		want   int
	}{
		{
			name:   "spectator or stranger",
			player: func(reactionFixture) uuid.UUID { return uuid.New() },
			body:   `{"reaction":"wow"}`,
			want:   http.StatusForbidden,
		},
		{
			name:   "surrendered out of the session",
			player: func(f reactionFixture) uuid.UUID { return f.other },
			body:   `{"reaction":"wow"}`,
			setup: func(f reactionFixture) {
				f.fs.Withdrawals = map[uuid.UUID][]uuid.UUID{f.sessionID: {f.other}}
			},
			want: http.StatusForbidden,
		},
		{
			name:   "free text",
			player: func(f reactionFixture) uuid.UUID { return f.seated },
			body:   `{"reaction":"you are bad"}`,
			want:   http.StatusBadRequest,
		},
		{
			name:   "missing reaction",
			player: func(f reactionFixture) uuid.UUID { return f.seated },
			body:   `{}`,
			want:   http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReactionFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			if w := f.send(tt.player(f), tt.body); w.Code != tt.want {
				t.Errorf("got %d, want %d: %s", w.Code, tt.want, w.Body.String())
			}
		})
	}
}

func TestSendReaction_UnknownSession(t *testing.T) {
	f := newReactionFixture(t)
	f.sessionID = uuid.New()
	if w := f.send(f.seated, `{"reaction":"hello"}`); w.Code != http.StatusNotFound {
		t.Errorf("got %d, want 404: %s", w.Code, w.Body.String())
	}
}

func TestSendReaction_FinishedSessionStillTakesReactions(t *testing.T) {
	f := newReactionFixture(t)
	sess := f.fs.Sessions[f.sessionID]
	finished := time.Now()
	sess.FinishedAt = &finished
	f.fs.Sessions[f.sessionID] = sess
	if w := f.send(f.other, `{"reaction":"good_game"}`); w.Code != http.StatusCreated {
		t.Errorf("got %d, want 201: %s", w.Code, w.Body.String())
	}
}
