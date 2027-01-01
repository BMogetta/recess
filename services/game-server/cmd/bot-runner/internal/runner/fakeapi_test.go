package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	"github.com/recess/game-server/games"
	_ "github.com/recess/game-server/games/tictactoe"
	botpkg "github.com/recess/game-server/internal/bot"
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
	released       bool          // answer the queue join with queue_left (backfill_released)
	readyTimeout   bool          // answer the ready vote with game_over
	failFirstMoves int           // answer this many move submissions with 500
	humanDelay     time.Duration // pause before the human's reply
	botFirst       bool          // the bot opens the game
	// opponentIsBot: the room lists the opponent as a bot.
	opponentIsBot bool
	// readyRace: the human readied (and the server auto-confirmed the bot)
	// before the bot's room socket listened, so game_ready is never seen.
	readyRace bool
	// lateReady: the human readies after the bot, but the game_ready
	// broadcast is lost.
	lateReady bool
	// dropHumanMoves: this many human move_applied broadcasts are lost.
	dropHumanMoves int
	// closeRoomAfter: the server closes the room socket after this many
	// human moves (a gateway restart). Zero keeps it open.
	closeRoomAfter int
	// closeRoomCode, with closeRoomAfter, sends this close frame first, the
	// way ws-gateway ends a socket whose token expired (4001) or whose
	// session was revoked (4003).
	closeRoomCode int
	humanMoves    int
	// closePlayerOnFirstJoin: the first queue join closes the player socket
	// with this close code instead of sending match_found.
	closePlayerOnFirstJoin int
	queueJoins             int
	// trace records logins and socket handshakes in order ("login",
	// "player", "room").
	trace []string
	// lateRoomSubscribe: the room subscription lands this long after the
	// bot's room socket handshake, so game_ready and the first human move
	// are broadcast to nobody. Without it the fake holds those broadcasts
	// until the subscription exists, which keeps the other scenarios
	// deterministic on a loaded machine.
	lateRoomSubscribe time.Duration

	mu           sync.Mutex
	ready        []string
	state        engine.GameState
	over         bool
	player       *wsConn
	room         *wsConn
	roomJoined   chan struct{} // closed once room is set
	playerJoined chan struct{} // closed once player is set
	leaves       int
	moveCalls    int
	gameOver     chan struct{}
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
		gameOver: make(chan struct{}), roomJoined: make(chan struct{}), playerJoined: make(chan struct{}),
	}
}

func (f *fakeAPI) start() *httptest.Server {
	// The human moves first so the bot reacts to move_applied events.
	seats := []engine.Player{{ID: engine.PlayerID(f.humanID)}, {ID: engine.PlayerID(f.botID)}}
	if f.botFirst {
		seats[0], seats[1] = seats[1], seats[0]
	}
	st, err := f.game.Init(seats)
	if err != nil {
		f.t.Fatal(err)
	}
	f.state = st
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/bot-login", func(w http.ResponseWriter, r *http.Request) {
		f.record("login")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/queue", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		f.mu.Lock()
		f.queueJoins++
		join := f.queueJoins
		f.mu.Unlock()
		if f.closePlayerOnFirstJoin != 0 {
			if join == 1 {
				go func() {
					f.awaitPlayerDials(1)
					closeWithCode(f.playerConn(), f.closePlayerOnFirstJoin)
				}()
				return
			}
			// The next join comes from a new socket: wait until the fake
			// registered it, or match_found would go to the closed one.
			f.awaitPlayerDials(join)
		}
		switch {
		case f.released:
			go f.sendToPlayer(evtQueueLeft, map[string]any{"reason": "backfill_released"})
		case !f.noMatch:
			go f.sendToPlayer(evtMatchFound, map[string]any{"match_id": "m1"})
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
		go f.sendToPlayer(evtMatchReady, map[string]any{"room_id": "r1", "session_id": "s1"})
	})
	mux.HandleFunc("POST /api/v1/sessions/s1/ready", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case f.readyRace:
			f.setReady(f.botID, f.humanID)
			_ = json.NewEncoder(w).Encode(map[string]any{"ready_players": f.readyList(), "required": 2, "all_ready": false})
			go f.humanMove()
			return
		case f.lateReady:
			f.setReady(f.botID)
			_ = json.NewEncoder(w).Encode(map[string]any{"ready_players": f.readyList(), "required": 2, "all_ready": false})
			go func() {
				time.Sleep(300 * time.Millisecond)
				f.setReady(f.botID, f.humanID)
				f.humanMove()
			}()
			return
		}
		// The server auto-confirms the bot, so the session records its vote
		// right away; the human's follows below.
		f.setReady(f.botID)
		_ = json.NewEncoder(w).Encode(map[string]any{"ready_players": f.readyList(), "required": 2, "all_ready": false})
		if f.readyTimeout {
			go func() {
				f.awaitRoomSubscription()
				f.mu.Lock()
				f.over = true
				f.mu.Unlock()
				f.roomConn().send(evtGameOver, map[string]any{"is_over": true, "ended_by": "ready_timeout"})
			}()
			return
		}
		go func() {
			f.awaitRoomSubscription()
			f.setReady(f.botID, f.humanID)
			f.roomConn().send(evtGameReady, map[string]any{"session_id": "s1"})
			f.humanMove()
		}()
	})
	mux.HandleFunc("GET /api/v1/rooms/r1", func(w http.ResponseWriter, r *http.Request) {
		f.record("room_players")
		_ = json.NewEncoder(w).Encode(map[string]any{"players": []map[string]any{
			{"id": f.humanID, "is_bot": f.opponentIsBot},
			{"id": f.botID, "is_bot": true},
		}})
	})
	mux.HandleFunc("GET /api/v1/sessions/s1", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		body := map[string]any{"state": f.state, "session": map[string]any{"ready_players": f.ready}}
		if f.over {
			_, res := f.game.IsOver(f.state)
			body["result"] = res
		}
		_ = json.NewEncoder(w).Encode(body)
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
		f.trace = append(f.trace, "player")
		closeOnce(f.playerJoined)
		f.mu.Unlock()
		drain(c)
	})
	mux.HandleFunc("/ws/rooms/", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		// The handshake response is already on the wire, so the bot may
		// vote ready before this subscription exists, as with the real
		// gateway.
		time.Sleep(f.lateRoomSubscribe)
		f.mu.Lock()
		f.room = &wsConn{c: c}
		f.trace = append(f.trace, "room")
		closeOnce(f.roomJoined)
		f.mu.Unlock()
		drain(c)
	})
	srv := httptest.NewServer(mux)
	f.t.Cleanup(srv.Close)
	return srv
}

func closeOnce(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}

func (f *fakeAPI) record(step string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trace = append(f.trace, step)
}

func (f *fakeAPI) traceCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.trace...)
}

func (f *fakeAPI) count(step string) int {
	n := 0
	for _, s := range f.traceCopy() {
		if s == step {
			n++
		}
	}
	return n
}

// awaitPlayerDials waits until the bot opened n player sockets.
func (f *fakeAPI) awaitPlayerDials(n int) {
	deadline := time.Now().Add(5 * time.Second)
	for f.count("player") < n {
		if time.Now().After(deadline) {
			f.t.Errorf("the bot opened %d player sockets, want %d", f.count("player"), n)
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// closeWithCode ends a socket with a close frame, like ws-gateway does.
func closeWithCode(w *wsConn, code int) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(time.Second))
	_ = w.c.Close()
}

func drain(c *websocket.Conn) {
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

func (f *fakeAPI) setReady(ids ...string) { f.mu.Lock(); f.ready = ids; f.mu.Unlock() }
func (f *fakeAPI) readyList() []string    { f.mu.Lock(); defer f.mu.Unlock(); return f.ready }

// awaitRoomSubscription blocks until the bot's room socket is subscribed,
// unless the scenario wants the broadcasts that precede it lost.
func (f *fakeAPI) awaitRoomSubscription() {
	if f.lateRoomSubscribe > 0 {
		return
	}
	select {
	case <-f.roomJoined:
	case <-time.After(5 * time.Second):
		f.t.Error("the bot never opened its room socket")
	}
}

// sendToPlayer waits for the bot's player socket to be registered: the
// handshake response reaches the bot before the handler stores the conn, so
// an immediate enqueue could otherwise send match_found to no socket.
func (f *fakeAPI) sendToPlayer(event string, payload map[string]any) {
	select {
	case <-f.playerJoined:
	case <-time.After(5 * time.Second):
		f.t.Error("the bot never opened its player socket")
		return
	}
	f.playerConn().send(event, payload)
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
	if player == f.humanID {
		f.humanMoves++
		if f.closeRoomAfter > 0 && f.humanMoves == f.closeRoomAfter && f.room != nil {
			if f.closeRoomCode != 0 {
				go closeWithCode(f.room, f.closeRoomCode)
			} else {
				_ = f.room.c.Close()
			}
			return nil
		}
	}
	if player == f.humanID && f.dropHumanMoves > 0 && !over {
		f.dropHumanMoves--
		return nil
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
	r.pacing = botpkg.Pacing{}
	return r
}

// backfillGameLimit bounds one fake backfill game. A game takes well under a
// second; the bound only has to catch a hang, so it is generous for loaded CI
// runners.
const backfillGameLimit = 30 * time.Second

// runBackfillGame enters one backfill match and plays its game, returning the
// first error.
// If the game does not return within backfillGameLimit it fails the test with
// the fake's state and every goroutine's stack, so a hang can be diagnosed
// from the log alone.
func runBackfillGame(t *testing.T, r *Runner, f *fakeAPI) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn, err := r.client.DialPlayerWS(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	done := make(chan error, 1)
	go func() {
		mr, roomWS, err := r.enterBackfillMatch(ctx, conn, r.log)
		if err != nil {
			done <- err
			return
		}
		defer func() { _ = roomWS.Close() }()
		done <- r.playGame(ctx, roomWS, mr.RoomID, mr.SessionID, r.log)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(backfillGameLimit):
		f.mu.Lock()
		snapshot := fmt.Sprintf("ready=%v over=%v human_moves=%d move_calls=%d room_subscribed=%v turn=%s",
			f.ready, f.over, f.humanMoves, f.moveCalls, f.room != nil, f.state.CurrentPlayerID)
		f.mu.Unlock()
		buf := make([]byte, 1<<20)
		buf = buf[:runtime.Stack(buf, true)]
		t.Fatalf("backfill game still running after %v\nfake: %s\n\n%s", backfillGameLimit, snapshot, buf)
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
	shortMatchWait(t, time.Second)
	f := newFakeAPI(t)
	f.humanDelay = 400 * time.Millisecond // 4+ human moves: the game takes > 1.6s
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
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

	err := runBackfillGame(t, r, f)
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

	if err := runBackfillGame(t, r, f); err != nil {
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

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}

func shortPoll(t *testing.T) {
	old := statePollInterval
	statePollInterval = 100 * time.Millisecond
	t.Cleanup(func() { statePollInterval = old })
}

// The server auto-confirms bots, so a human who readies first starts the
// game before the bot's room socket listens and game_ready is lost. The bot
// must still open the game instead of losing it to the turn timer.
func TestBackfill_OpensTheGameWhenGameReadyWasMissed(t *testing.T) {
	shortPoll(t)
	f := newFakeAPI(t)
	f.botFirst = true
	f.readyRace = true
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}

// A human who readies after the bot with the game_ready broadcast lost: the
// poll must notice the game started.
func TestBackfill_NoticesALateStartWithoutGameReady(t *testing.T) {
	shortPoll(t)
	f := newFakeAPI(t)
	f.botFirst = true
	f.lateReady = true
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}

// A lost move_applied must not leave the bot waiting for an event that never
// comes while its turn clock runs.
func TestBackfill_PlaysOnAfterAMissedMoveEvent(t *testing.T) {
	shortPoll(t)
	f := newFakeAPI(t)
	f.dropHumanMoves = 2
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}

// A dropped room socket (gateway restart, idle proxy) must not make the bot
// abandon the game: it plays on by polling.
func TestBackfill_PlaysOnAfterTheRoomSocketDrops(t *testing.T) {
	shortPoll(t)
	f := newFakeAPI(t)
	f.closeRoomAfter = 1
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}

// The room subscription can land after the bot votes ready, so game_ready
// and the human's first move go to nobody. The bot must notice the start and
// its turn from the session state instead of waiting for events that were
// never delivered.
func TestBackfill_PlaysOnWhenTheRoomSubscriptionIsLate(t *testing.T) {
	shortPoll(t)
	f := newFakeAPI(t)
	f.lateRoomSubscribe = 300 * time.Millisecond
	srv := f.start()
	r := newFakeRunner(t, f, srv)

	if err := runBackfillGame(t, r, f); err != nil {
		t.Fatalf("backfill game failed: %v", err)
	}
	select {
	case <-f.gameOver:
	default:
		t.Fatal("the game did not reach game_over")
	}
}
