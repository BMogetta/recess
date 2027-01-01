package client_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	"github.com/recess/game-server/games"
	_ "github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/testutil"
	sharedmw "github.com/recess/shared/middleware"
)

// asPlayer stands in for the auth middleware: each request runs as the player
// in the X-Test-Player header, or as the bot.
func asPlayer(bot uuid.UUID, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := bot
		if h := r.Header.Get("X-Test-Player"); h != "" {
			id = uuid.MustParse(h)
		}
		next.ServeHTTP(w, r.WithContext(sharedmw.ContextWithPlayer(r.Context(), id, "p", sharedmw.RolePlayer)))
	})
}

// The bot-runner client against game-server's real router: every game-server
// path it calls exists, takes the body it sends and answers with the status
// it expects. The runner's fake API (runner/fakeapi_test.go) cannot catch a
// drift here; this test does.
func TestClient_MatchesGameServerRouter(t *testing.T) {
	st := testutil.NewFakeStore()
	reg := games.DefaultRegistry()
	router := api.NewRouter(lobby.New(st, reg), runtime.New(st, reg, nil, nil, nil), st, nil, nil, nil, nil, nil, nil)
	ctx := context.Background()
	botPlayer, _ := st.CreatePlayer(ctx, "bot")
	human, _ := st.CreatePlayer(ctx, "human")
	srv := httptest.NewServer(asPlayer(botPlayer.ID, router))
	t.Cleanup(srv.Close)

	// The human opens a room the bot joins, and starts the game.
	call := func(method, path string, player uuid.UUID, body any) *http.Response {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequestWithContext(ctx, method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Player", player.String())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: status %d", method, path, resp.StatusCode)
		}
		return resp
	}
	var room lobby.RoomView
	_ = json.NewDecoder(call(http.MethodPost, "/api/v1/rooms", human.ID, map[string]string{"game_id": "tictactoe"}).Body).Decode(&room)
	call(http.MethodPost, "/api/v1/rooms/join", botPlayer.ID, map[string]string{"code": room.Room.Code})
	var session struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(call(http.MethodPost, "/api/v1/rooms/"+room.Room.ID.String()+"/start", human.ID, map[string]string{}).Body).Decode(&session)
	call(http.MethodPost, "/api/v1/sessions/"+session.ID+"/ready", human.ID, map[string]string{})

	c, err := client.New(srv.URL, botPlayer.ID)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := c.MarkReady(ctx, session.ID)
	if err != nil {
		t.Fatalf("MarkReady: %v", err)
	}
	if !ready.Started() {
		t.Fatalf("ready answer %+v does not say the game started", ready)
	}

	players, err := c.GetRoomPlayers(ctx, room.Room.ID.String())
	if err != nil {
		t.Fatalf("GetRoomPlayers: %v", err)
	}
	if len(players) != 2 {
		t.Fatalf("room players %+v, want the human and the bot", players)
	}
	for _, p := range players {
		if p.ID != human.ID.String() && p.ID != botPlayer.ID.String() {
			t.Errorf("unknown room player %q", p.ID)
		}
	}

	raw, err := c.GetSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	var envelope struct {
		State struct {
			CurrentPlayerID uuid.UUID `json:"current_player_id"`
		} `json:"state"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.State.CurrentPlayerID != botPlayer.ID {
		// The human opens: play one cell for them.
		call(http.MethodPost, "/api/v1/sessions/"+session.ID+"/move", human.ID, map[string]any{"payload": map[string]any{"cell": 4}})
	}
	if err := c.Move(ctx, session.ID, map[string]any{"cell": 0}); err != nil {
		t.Fatalf("Move: %v", err)
	}
	// A move out of turn is refused, and not with a status the client
	// mistakes for success.
	if err := c.Move(ctx, session.ID, map[string]any{"cell": 1}); err == nil {
		t.Fatal("a second move in a row was accepted")
	}
}
