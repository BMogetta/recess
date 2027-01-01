package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	botpkg "github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/testutil/simgame"
)

// phaseAPI stands in for the public API and the room socket for one ranked
// simgame session between the bot and a scripted human: every round is a
// simultaneous phase, the phase id is the move count, and a phase reveals
// when both have committed, as the game-server runtime does.
type phaseAPI struct {
	t       *testing.T
	game    simgame.Game
	botID   string
	humanID string

	// Behaviour knobs, set before the server starts.
	humanDelay time.Duration // pause before the human commits in a phase
	// silent: no room broadcasts at all; the bot must find its phases by
	// polling.
	silent bool
	// loseCommitAnswer: the bot's first commit is recorded but answered
	// with a 502, as when the response is lost on the way back.
	loseCommitAnswer bool
	// staleGet: GET /sessions keeps reporting the bot as pending without
	// own_move after it committed (a lagging read), so only the 409 stops a
	// second submission.
	staleGet bool
	// holdHuman: the human never commits until release is closed.
	holdHuman bool
	release   chan struct{}
	// suspended: the game is paused; commits get a 409 and the session
	// reports suspended_at.
	suspended bool
	// revealBeforeBotCommit: the phase deadline reveals the first phase
	// (the human's pick and the bot's default) just before the bot's first
	// commit reaches the server, so that commit arrives for a closed phase.
	// The human is held until then.
	revealBeforeBotCommit bool
	revealOnce            sync.Once
	// startOnce starts the human once, however many ready votes arrive
	// (a reconnecting bot votes again).
	startOnce sync.Once

	mu        sync.Mutex
	state     engine.GameState
	moveCount int
	commits   map[string]map[string]any // player -> pick of the open phase
	over      bool
	room      *wsConn
	// botPosts counts the bot's commit submissions per phase id, refused
	// ones included; conflicts counts the 409s.
	botPosts  map[int]int
	conflicts int
	// namedPhases is the phase each bot submission named, -1 for none.
	namedPhases []int
	// revealed lists, per revealed phase, the players in apply order.
	revealed [][]string
	gameOver chan struct{}
}

func newPhaseAPI(t *testing.T) *phaseAPI {
	return &phaseAPI{
		t: t, game: simgame.Game{Rounds: 2},
		botID: uuid.NewString(), humanID: uuid.NewString(),
		commits: map[string]map[string]any{}, botPosts: map[int]int{},
		release: make(chan struct{}), gameOver: make(chan struct{}),
	}
}

func (f *phaseAPI) start() *httptest.Server {
	st, err := f.game.Init([]engine.Player{{ID: engine.PlayerID(f.humanID)}, {ID: engine.PlayerID(f.botID)}})
	if err != nil {
		f.t.Fatal(err)
	}
	f.state = st
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/bot-login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/sessions/s1/ready", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ready_players": []string{f.humanID, f.botID}, "required": 2, "all_ready": true})
		f.startOnce.Do(func() { go f.humanCommit(0) })
	})
	mux.HandleFunc("GET /api/v1/sessions/s1", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		session := map[string]any{}
		if f.suspended {
			session["suspended_at"] = time.Now()
		}
		body := map[string]any{"state": f.state, "session": session}
		if f.over {
			_, res := f.game.IsOver(f.state)
			body["result"] = res
		} else if phase := f.phaseLocked(); phase != nil {
			if pick, ok := f.commits[f.botID]; ok && !f.staleGet {
				phase["own_move"] = pick
			}
			if f.staleGet {
				phase["committed"] = []string{}
				phase["pending"] = f.phasePlayers()
			}
			body["phase"] = phase
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	mux.HandleFunc("POST /api/v1/sessions/s1/move", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Payload map[string]any `json:"payload"`
			Phase   *int           `json:"phase"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		if f.revealBeforeBotCommit {
			f.revealOnce.Do(f.deadline)
		}
		f.mu.Lock()
		if f.suspended {
			f.mu.Unlock()
			http.Error(w, "game is suspended", http.StatusConflict)
			return
		}
		named := -1
		if body.Phase != nil {
			named = *body.Phase
		}
		f.namedPhases = append(f.namedPhases, named)
		f.botPosts[named]++
		first := f.botPosts[named] == 1
		// The server refuses a commit for a phase that is no longer open.
		if body.Phase != nil && *body.Phase != f.moveCount {
			f.conflicts++
			f.mu.Unlock()
			http.Error(w, "the turn changed before the move was applied", http.StatusConflict)
			return
		}
		f.mu.Unlock()
		status, err := f.commit(f.botID, body.Payload)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if first && f.loseCommitAnswer {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"committed": true})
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

func (f *phaseAPI) phasePlayers() []string {
	var out []string
	for _, p := range f.game.SimultaneousPlayers(f.state) {
		out = append(out, string(p))
	}
	return out
}

// phaseLocked is the phase status of the open phase, or nil. f.mu held.
func (f *phaseAPI) phaseLocked() map[string]any {
	players := f.phasePlayers()
	if len(players) == 0 || f.over {
		return nil
	}
	committed, pending := []string{}, []string{}
	for _, p := range players {
		if _, ok := f.commits[p]; ok {
			committed = append(committed, p)
		} else {
			pending = append(pending, p)
		}
	}
	return map[string]any{"phase_id": f.moveCount, "players": players, "committed": committed, "pending": pending}
}

// commit holds player's move for the open phase and reveals the phase once
// everyone is in. A second commit in the phase is a 409, as on the server.
func (f *phaseAPI) commit(player string, payload map[string]any) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.over {
		return http.StatusConflict, errors.New("game over")
	}
	if _, done := f.commits[player]; done {
		if player == f.botID {
			f.conflicts++
		}
		return http.StatusConflict, errors.New("already committed in this phase")
	}
	if err := f.game.ValidateMove(f.state, engine.Move{PlayerID: engine.PlayerID(player), Payload: payload}); err != nil {
		return http.StatusBadRequest, err
	}
	f.commits[player] = payload
	players := f.phasePlayers()
	if len(f.commits) < len(players) {
		if !f.silent {
			go f.room.send(evtSimultaneousCommit, map[string]any{"session_id": "s1", "player_id": player, "phase": f.phaseLocked()})
		}
		return http.StatusOK, nil
	}
	// Reveal: apply every commit in phase order from the JSON payload, the
	// way the runtime replays it.
	var order []string
	for _, p := range players {
		raw, _ := json.Marshal(f.commits[p])
		var decoded map[string]any
		_ = json.Unmarshal(raw, &decoded)
		next, err := f.game.ApplyMove(f.state, engine.Move{PlayerID: engine.PlayerID(p), Payload: decoded})
		if err != nil {
			f.t.Errorf("reveal: %v", err)
			return http.StatusInternalServerError, err
		}
		f.state = next
		f.moveCount++
		order = append(order, p)
	}
	f.revealed = append(f.revealed, order)
	f.commits = map[string]map[string]any{}
	over, res := f.game.IsOver(f.state)
	evt := evtMoveApplied
	body := map[string]any{"session": map[string]any{"id": "s1", "room_id": "r1"}, "state": f.state, "is_over": over}
	if over {
		f.over = true
		evt = evtGameOver
		body["result"] = res
		close(f.gameOver)
	} else {
		body["phase"] = f.phaseLocked()
		go f.humanCommit(f.moveCount)
	}
	if !f.silent {
		go f.room.send(evt, body)
	}
	return http.StatusOK, nil
}

// deadline reveals the open phase as the phase deadline does: the human's
// pick and the bot's default, then lets the human play on.
func (f *phaseAPI) deadline() {
	if _, err := f.commit(f.humanID, map[string]any{"pick": 3}); err != nil {
		f.t.Errorf("deadline: human commit: %v", err)
	}
	f.mu.Lock()
	def := f.game.SimultaneousTimeoutMove(f.state, engine.PlayerID(f.botID), "")
	f.mu.Unlock()
	if _, err := f.commit(f.botID, def); err != nil {
		f.t.Errorf("deadline: bot default: %v", err)
	}
	close(f.release)
}

// humanCommit commits the human's pick in the phase at phaseID.
func (f *phaseAPI) humanCommit(phaseID int) {
	if f.holdHuman {
		<-f.release
	}
	time.Sleep(f.humanDelay)
	f.mu.Lock()
	stale := f.over || f.moveCount != phaseID
	f.mu.Unlock()
	if stale {
		return
	}
	if _, err := f.commit(f.humanID, map[string]any{"pick": 3}); err != nil {
		f.t.Errorf("human commit: %v", err)
	}
}

func (f *phaseAPI) named() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.namedPhases)
}

func (f *phaseAPI) snapshot() (posts map[int]int, conflicts int, revealed [][]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	posts = map[int]int{}
	for k, v := range f.botPosts {
		posts[k] = v
	}
	return posts, f.conflicts, slices.Clone(f.revealed)
}

// newPhaseRunner builds a runner that plays simgame with its test adapter,
// pacing disabled.
func newPhaseRunner(t *testing.T, f *phaseAPI, srv *httptest.Server) *Runner {
	t.Helper()
	c, err := client.New(srv.URL, uuid.MustParse(f.botID), client.Options{BotSecret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(slog.New(slog.NewTextHandler(io.Discard, nil)), "bot", uuid.MustParse(f.botID), "tictactoe", "easy", c)
	if err != nil {
		t.Fatal(err)
	}
	r.gameID = simgame.ID
	r.bot.GameID = simgame.ID
	r.bot.Adapter = simgame.Adapter{Pick: 2}
	r.pacing = botpkg.Pacing{}
	return r
}

// playPhaseGame runs playGame against f until it returns or ctx ends.
func playPhaseGame(ctx context.Context, t *testing.T, r *Runner) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	roomWS, err := r.client.DialRoomWS(ctx, "r1")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer func() { _ = roomWS.Close() }()
		done <- r.playGame(ctx, roomWS, "r1", "s1", r.log)
	}()
	return done
}

func awaitGame(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("game failed: %v", err)
		}
	case <-time.After(backfillGameLimit):
		t.Fatal("game still running")
	}
}

// assertOnePerPhase checks that the bot submitted exactly once in each
// revealed phase and that each reveal had one move per player.
func assertOnePerPhase(t *testing.T, f *phaseAPI, wantPhases int) {
	t.Helper()
	posts, _, revealed := f.snapshot()
	if len(revealed) != wantPhases {
		t.Fatalf("%d phases revealed, want %d", len(revealed), wantPhases)
	}
	for i, order := range revealed {
		if want := []string{f.humanID, f.botID}; !slices.Equal(order, want) {
			t.Errorf("phase %d revealed %v, want %v", i, order, want)
		}
	}
	for phase, n := range posts {
		if n != 1 {
			t.Errorf("phase %d: bot submitted %d times, want 1", phase, n)
		}
	}
	for _, p := range f.named() {
		if p < 0 {
			t.Errorf("a bot commit named no phase: %v", f.named())
			break
		}
	}
}

// The bot commits once in every phase from the events: the opening phase
// from the session state, each next one from the move_applied that opens it.
func TestPhase_CommitsOncePerPhase(t *testing.T) {
	f := newPhaseAPI(t)
	f.humanDelay = 50 * time.Millisecond
	srv := f.start()
	r := newPhaseRunner(t, f, srv)

	awaitGame(t, playPhaseGame(context.Background(), t, r))
	assertOnePerPhase(t, f, 2)
	f.mu.Lock()
	st := f.state
	f.mu.Unlock()
	if got := simgame.Score(st, engine.PlayerID(f.botID)); got != 4 {
		t.Errorf("bot score = %v, want 4 (its own pick twice)", got)
	}
}

// The human commits first: the bot learns about the phase from the
// simultaneous_commit event and from the poll, and still commits once.
func TestPhase_HumanFirstStillOneCommit(t *testing.T) {
	shortPoll(t)
	f := newPhaseAPI(t)
	srv := f.start()
	r := newPhaseRunner(t, f, srv)

	awaitGame(t, playPhaseGame(context.Background(), t, r))
	assertOnePerPhase(t, f, 2)
}

// With every broadcast lost the poll alone finds each phase.
func TestPhase_PollFindsPhasesWithoutEvents(t *testing.T) {
	shortPoll(t)
	f := newPhaseAPI(t)
	f.silent = true
	f.humanDelay = 50 * time.Millisecond
	srv := f.start()
	r := newPhaseRunner(t, f, srv)

	awaitGame(t, playPhaseGame(context.Background(), t, r))
	assertOnePerPhase(t, f, 2)
}

// A bot that reconnects mid-phase (a new process, so no memory of its
// commit) reads own_move from the session and does not commit again.
func TestPhase_ReconnectMidPhaseDoesNotCommitTwice(t *testing.T) {
	shortPoll(t)
	f := newPhaseAPI(t)
	f.holdHuman = true
	srv := f.start()

	first := newPhaseRunner(t, f, srv)
	ctx, cancel := context.WithCancel(context.Background())
	done := playPhaseGame(ctx, t, first)
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.mu.Lock()
		_, committed := f.commits[f.botID]
		f.mu.Unlock()
		if committed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bot did not commit in the first phase")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	second := newPhaseRunner(t, f, srv)
	done = playPhaseGame(context.Background(), t, second)
	// Several polls go by with the bot still in the open phase.
	time.Sleep(5 * statePollInterval)
	if posts, conflicts, _ := f.snapshot(); posts[0] != 1 || conflicts != 0 {
		t.Fatalf("after the reconnect: %d submissions in phase 0, %d conflicts; want 1 and 0", posts[0], conflicts)
	}
	close(f.release)
	awaitGame(t, done)
	assertOnePerPhase(t, f, 2)
}

// A commit whose answer is lost is retried; when the server still lists the
// bot as pending, the retry gets a 409 and the bot stops there instead of
// spending its remaining attempts.
func TestPhase_ConflictEndsTheRetries(t *testing.T) {
	shortPoll(t)
	old := turnRetryDelay
	turnRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() { turnRetryDelay = old })
	f := newPhaseAPI(t)
	f.loseCommitAnswer = true
	f.staleGet = true
	f.holdHuman = true
	srv := f.start()
	r := newPhaseRunner(t, f, srv)

	done := playPhaseGame(context.Background(), t, r)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, conflicts, _ := f.snapshot(); conflicts == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the retried commit never got a 409")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Polls keep reporting the bot as pending; it must not submit again.
	time.Sleep(5 * statePollInterval)
	if posts, conflicts, _ := f.snapshot(); posts[0] != 2 || conflicts != 1 {
		t.Fatalf("phase 0: %d submissions, %d conflicts; want 2 (the lost one and the refused retry) and 1", posts[0], conflicts)
	}
	f.mu.Lock()
	f.staleGet = false
	f.loseCommitAnswer = false
	f.mu.Unlock()
	close(f.release)
	awaitGame(t, done)
}

func TestOwesMove(t *testing.T) {
	bot := engine.PlayerID("b")
	phase := func(id int, pending ...engine.PlayerID) *phaseStatus {
		return &phaseStatus{PhaseID: id, Pending: pending}
	}
	cases := []struct {
		name      string
		state     engine.GameState
		phase     *phaseStatus
		committed int
		want      bool
	}{
		{"turn-based, bot on the move", engine.GameState{CurrentPlayerID: bot}, nil, noCommit, true},
		{"turn-based, human on the move", engine.GameState{CurrentPlayerID: "h"}, nil, noCommit, false},
		{"phase, bot pending", engine.GameState{}, phase(4, "h", bot), noCommit, true},
		{"phase, bot already in", engine.GameState{}, phase(4, "h"), noCommit, false},
		{"phase, committed here (status lags)", engine.GameState{}, phase(4, bot), 4, false},
		{"phase, committed in an earlier phase", engine.GameState{}, phase(6, bot), 4, true},
		{"phase, own move on the server", engine.GameState{}, &phaseStatus{PhaseID: 4, Pending: []engine.PlayerID{bot}, OwnMove: map[string]any{"pick": 1}}, noCommit, false},
	}
	for _, c := range cases {
		if got := owesMove(bot, c.state, c.phase, c.committed); got != c.want {
			t.Errorf("%s: owesMove = %v, want %v", c.name, got, c.want)
		}
	}
}

// The deadline reveals the phase while the bot's commit is on its way: the
// commit names the closed phase, so it is refused instead of being taken for
// the next phase, and the bot commits again for the phase it then reads.
func TestPhase_CommitForARevealedPhaseIsRefused(t *testing.T) {
	shortPoll(t)
	f := newPhaseAPI(t)
	f.revealBeforeBotCommit = true
	f.holdHuman = true
	srv := f.start()
	r := newPhaseRunner(t, f, srv)

	awaitGame(t, playPhaseGame(context.Background(), t, r))
	if got, want := f.named(), []int{0, 2}; !slices.Equal(got, want) {
		t.Fatalf("bot commits named phases %v, want %v (the late one for 0, then 2)", got, want)
	}
	if _, conflicts, revealed := f.snapshot(); conflicts != 1 || len(revealed) != 2 {
		t.Fatalf("conflicts %d, revealed %d phases; want 1 and 2", conflicts, len(revealed))
	}
	f.mu.Lock()
	st := f.state
	f.mu.Unlock()
	// The default 1 in the first phase, the bot's own 2 in the second.
	if got := simgame.Score(st, engine.PlayerID(f.botID)); got != 3 {
		t.Errorf("bot score = %v, want 3", got)
	}
}

// A paused game answers a commit with a 409 too, but the phase is still open:
// after the resume the bot commits in it.
func TestPhase_PauseDoesNotSkipThePhase(t *testing.T) {
	shortPoll(t)
	f := newPhaseAPI(t)
	f.suspended = true
	srv := f.start()
	r := newPhaseRunner(t, f, srv)

	done := playPhaseGame(context.Background(), t, r)
	time.Sleep(3 * statePollInterval)
	f.mu.Lock()
	f.suspended = false
	f.mu.Unlock()
	awaitGame(t, done)
	assertOnePerPhase(t, f, 2)
}
