package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	"github.com/recess/game-server/games"
	_ "github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/domain/engine"
)

// fakeAPI stands in for Traefik + auth + match + game-server + ws-gateway for
// one ranked tictactoe game between the bot and a scripted human who plays
// the first empty cell after humanDelay.
type fakeAPI struct {
	t       *testing.T
	game    engine.Game
	botID   string
	humanID string

	// Behaviour knobs, set before the server starts.
	noMatch        bool          // never send match_found
	readyTimeout   bool          // answer the ready vote with game_over
	failFirstMoves int           // answer this many move submissions with 500
	humanDelay     time.Duration // pause before the human's reply

	mu        sync.Mutex
	state     engine.GameState
	over      bool
	player    *wsConn
	room      *wsConn
	leaves    int
	moveCalls int
	gameOver  chan struct{}
}

type wsConn struct {
	mu sync.Mutex
	c  *websocket.Conn
}

func (w *wsConn) send(typ string, payload any) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.c.WriteJSON(map[string]any{"type": typ, "payload": payload})
}

func newFakeAPI(t *testing.T) *fakeAPI {
	g, err := games.Get("tictactoe")
	if err != nil {
		t.Fatal(err)
	}
	return &fakeAPI{
		t: t, game: g, botID: uuid.NewString(), humanID: uuid.NewString(),
		gameOver: make(chan struct{}),
	}
}

func (f *fakeAPI) start() *httptest.Server {
	// The human moves first so the bot reacts to move_applied events.
	st, err := f.game.Init([]engine.Player{{ID: engine.PlayerID(f.humanID)}, {ID: engine.PlayerID(f.botID)}})
	if err != nil {
		f.t.Fatal(err)
	}
	f.state = st
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/bot-login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/queue", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if !f.noMatch {
			go f.playerConn().send(evtMatchFound, map[string]any{"match_id": "m1"})
		}
	})
	mux.HandleFunc("DELETE /api/v1/queue", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.leaves++
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/queue/accept", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go f.playerConn().send(evtMatchReady, map[string]any{"room_id": "r1", "session_id": "s1"})
	})
	mux.HandleFunc("POST /api/v1/sessions/s1/ready", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if f.readyTimeout {
			go f.roomConn().send(evtGameOver, map[string]any{"is_over": true, "ended_by": "ready_timeout"})
			return
		}
		go func() {
			f.roomConn().send(evtGameReady, map[string]any{"session_id": "s1"})
			f.humanMove()
		}()
	})
	mux.HandleFunc("GET /api/v1/sessions/s1", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"state": f.state})
	})
	mux.HandleFunc("POST /api/v1/sessions/s1/move", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Payload map[string]any `json:"payload"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		f.mu.Lock()
		f.moveCalls++
		if f.moveCalls <= f.failFirstMoves {
			f.mu.Unlock()
			http.Error(w, "upstream unavailable", http.StatusInternalServerError)
			return
		}
		f.mu.Unlock()
		if err := f.apply(f.botID, body.Payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		go f.humanMove()
	})
	mux.HandleFunc("/ws/players/", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.player = &wsConn{c: c}
		f.mu.Unlock()
		drain(c)
	})
	mux.HandleFunc("/ws/rooms/", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.room = &wsConn{c: c}
		f.mu.Unlock()
		drain(c)
	})
	srv := httptest.NewServer(mux)
	f.t.Cleanup(srv.Close)
	return srv
}

func drain(c *websocket.Conn) {
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

func (f *fakeAPI) playerConn() *wsConn { f.mu.Lock(); defer f.mu.Unlock(); return f.player }
func (f *fakeAPI) roomConn() *wsConn   { f.mu.Lock(); defer f.mu.Unlock(); return f.room }

// apply validates and applies a move, then broadcasts it like the runtime.
func (f *fakeAPI) apply(player string, payload map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.over {
		return errors.New("game over")
	}
	m := engine.Move{PlayerID: engine.PlayerID(player), Payload: payload}
	if err := f.game.ValidateMove(f.state, m); err != nil {
		return err
	}
	next, err := f.game.ApplyMove(f.state, m)
	if err != nil {
		return err
	}
	f.state = next
	over, res := f.game.IsOver(next)
	evt := evtMoveApplied
	body := map[string]any{"session": map[string]any{"id": "s1", "room_id": "r1"}, "state": next, "is_over": over}
	if over {
		f.over = true
		evt = evtGameOver
		body["result"] = res
		close(f.gameOver)
	}
	go f.room.send(evt, body)
	return nil
}

// humanMove plays the first empty cell after humanDelay.
func (f *fakeAPI) humanMove() {
	time.Sleep(f.humanDelay)
	f.mu.Lock()
	if f.over || string(f.state.CurrentPlayerID) != f.humanID {
		f.mu.Unlock()
		return
	}
	board, _ := json.Marshal(f.state.Data["board"])
	f.mu.Unlock()
	var cells []string
	_ = json.Unmarshal(board, &cells)
	for i, c := range cells {
		if c == "" {
			if err := f.apply(f.humanID, map[string]any{"cell": i}); err != nil {
				f.t.Errorf("human move: %v", err)
			}
			return
		}
	}
}

// newFakeRunner builds a runner for the fake API with pacing disabled.
func newFakeRunner(t *testing.T, f *fakeAPI, srv *httptest.Server) *Runner {
	t.Helper()
	c, err := client.New(srv.URL, uuid.MustParse(f.botID), client.Options{BotSecret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(slog.New(slog.NewTextHandler(io.Discard, nil)), "bot", uuid.MustParse(f.botID), "tictactoe", "easy", c)
	if err != nil {
		t.Fatal(err)
	}
	r.bot.Config.Personality.MinMoveDelay = 0
	return r
}

// runBackfillGame plays one backfill activation's game and returns its error,
// failing the test if it does not return within limit.
func runBackfillGame(t *testing.T, r *Runner, srv *httptest.Server, limit time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn, err := r.client.DialPlayerWS(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	done := make(chan error, 1)
	go func() { done <- r.playOneBackfill(ctx, conn, r.log) }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("backfill game still running after %v", limit)
		return nil
	}
}

func shortMatchWait(t *testing.T, d time.Duration) {
	old := backfillJoinTimeout
	backfillJoinTimeout = d
	t.Cleanup(func() { backfillJoinTimeout = old })
}

// The match wait bounds only the handshake. A game that runs longer than it
// must be played to the end, not abandoned mid-way.
func TestBackfill_GameOutlastsMatchWait(t *testing.T) {
	shortMatchWait(t, 300*time.Millisecond)
	f := newFakeAPI(t)
	f.humanDelay = 150 * time.Millisecond // 4+ human moves: the game takes > 600ms
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, srv, 20*time.Second); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
	if f.leaves != 0 {
		t.Errorf("bot left the queue %d times after its match started", f.leaves)
	}
}

// With no match_found the wait must end on time and withdraw from the queue,
// even though the player socket stays silent.
func TestBackfill_NoMatchWithdrawsOnTime(t *testing.T) {
	shortMatchWait(t, 200*time.Millisecond)
	f := newFakeAPI(t)
	f.noMatch = true
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	err := runBackfillGame(t, r, srv, 5*time.Second)
	if !errors.Is(err, errMatchWaitTimeout) {
		t.Fatalf("want errMatchWaitTimeout, got %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.leaves != 1 {
		t.Errorf("LeaveQueue called %d times, want 1", f.leaves)
	}
}

// The ready timeout ends the session with game_over and no game_ready; the
// bot must stop waiting instead of hanging until its task times out.
func TestBackfill_ReadyTimeoutEndsTheWait(t *testing.T) {
	f := newFakeAPI(t)
	f.readyTimeout = true
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, srv, 5*time.Second); err != nil {
		t.Fatalf("want a clean end, got %v", err)
	}
}

// A failed move submission is retried; one transient error must not make the
// bot abandon the game.
func TestBackfill_RetriesAFailedMove(t *testing.T) {
	old := turnRetryDelay
	turnRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() { turnRetryDelay = old })
	f := newFakeAPI(t)
	f.failFirstMoves = 1
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, srv, 20*time.Second); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}
