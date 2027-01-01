// Package runner drives one bot through N ranked games:
// authenticate → playerWS → queue → match → roomWS → game loop → repeat.
// A socket ws-gateway closes (token expiry, revoked session, restart) is
// redialed with a fresh login; see reconnect.go.
//
// The loop is single-threaded per bot. Each bot runs in its own goroutine
// from main, and each goroutine owns its Client and adapter. In backfill mode
// the activation task hands the game to one more goroutine so the task can
// complete; the busy flag still keeps the bot to one activation or game at a
// time.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	botpkg "github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/logsafe"
)

// Redis keys and Asynq routing mirrored from match-service/internal/queue/backfill.go.
// Duplicated here rather than importing the match-service package so bot-runner
// stays free of match-service dependencies.
const (
	keyBotKnown     = "bot:known"
	keyBotAvailable = "bot:available"
	keyRankedQueue  = "queue:ranked"

	// queueBotActivatePrefix prefixes each bot's own activation queue. An
	// Asynq server dequeues every task in the queues it serves, whatever the
	// type, so each bot must serve a queue nobody else serves; a shared queue
	// let one bot pick up and archive another bot's activation.
	queueBotActivatePrefix    = sharedevents.QueueBotActivatePrefix
	taskTypeBotActivatePrefix = sharedevents.TaskBotActivatePrefix

	// activationMaxAge drops an activation that waited this long before the
	// bot picked it up. The human it was meant for has either been paired or
	// given up; a task left pending while the runner was down would
	// otherwise be replayed long after the fact on restart.
	activationMaxAge = 30 * time.Second

	// turnAttempts is how many times the bot tries one turn before it gives
	// the turn up to the server's turn timer and keeps playing.
	turnAttempts = 3
)

var (
	// backfillJoinTimeout bounds how long a backfill bot waits for its match
	// (match_found, accept, match_ready) after joining the queue before it
	// withdraws. If a second human arrived between detection and the bot's
	// join, the matchmaker pairs both humans and our bot would otherwise sit
	// there forever. It does not bound the game itself, and it fits inside
	// the activation task's 2 minute timeout set by match-service. A variable
	// so tests can shorten it.
	backfillJoinTimeout = 45 * time.Second

	// releaseTimeout bounds the Redis and HTTP calls that return a bot to the
	// pool after its activation or game, which run on a fresh context
	// because the one they belong to may already be done.
	releaseTimeout = 5 * time.Second

	// turnRetryDelay is the pause between attempts at one turn.
	turnRetryDelay = time.Second

	// statePollInterval is how often a playing bot checks the session state
	// in case it missed an event.
	statePollInterval = 3 * time.Second
)

// errMatchWaitTimeout is returned when no match materialized within the
// wait passed to playOne.
var errMatchWaitTimeout = errors.New("match did not materialize in time")

// unblockOnDone makes every read on conn fail once ctx is done, so a blocked
// ReadJSON honours cancellation and deadlines. gorilla/websocket reads do not
// take a context. The returned stop detaches the watcher and clears the
// deadline if it had not fired yet.
func unblockOnDone(ctx context.Context, conn *websocket.Conn) (stop func()) {
	stopWatch := context.AfterFunc(ctx, func() { _ = conn.SetReadDeadline(time.Now()) })
	return func() {
		if stopWatch() {
			_ = conn.SetReadDeadline(time.Time{})
		}
	}
}

func botActivateTaskType(botID string) string {
	return taskTypeBotActivatePrefix + botID
}

// activateQueue is the Asynq queue match-service enqueues botID's
// activations on. Mirrors queue.BotActivateQueue.
func activateQueue(botID string) string {
	return queueBotActivatePrefix + botID
}

// newActivationServer builds the Asynq server and mux for one bot. The server
// serves only that bot's queue, so it never dequeues another bot's task.
func newActivationServer(opts asynq.RedisClientOpt, botID string, logger asynq.Logger, handle asynq.HandlerFunc) (*asynq.Server, *asynq.ServeMux) {
	mux := asynq.NewServeMux()
	mux.Handle(botActivateTaskType(botID), handle)

	srv := asynq.NewServer(opts, asynq.Config{
		Queues:      map[string]int{activateQueue(botID): 1},
		Concurrency: 1, // one match at a time per bot
		Logger:      logger,
	})
	return srv, mux
}

// activateMessage is the payload of a bot activation task, shared with
// match-service. HumanID and IssuedAt are empty on tasks enqueued before
// match-service started sending them.
type activateMessage = sharedevents.BotActivate

// staleReason explains why an activation should be dropped, or returns "" to
// play it. A Redis error is not a reason: better one wasted queue join than a
// lone human left waiting.
func staleReason(ctx context.Context, rdb *redis.Client, am activateMessage, now time.Time) string {
	if !am.IssuedAt.IsZero() && now.Sub(am.IssuedAt) > activationMaxAge {
		return "expired"
	}
	if am.HumanID != "" && rdb != nil {
		if _, err := rdb.ZScore(ctx, keyRankedQueue, am.HumanID).Result(); errors.Is(err, redis.Nil) {
			return "human no longer queued"
		}
	}
	return ""
}

// Event types we care about on the wire. Duplicated as untyped constants
// rather than imported from shared/ws so bot-runner stays free of the
// server-side ws package dependencies.
const (
	evtMatchFound  = "match_found"
	evtMatchReady  = "match_ready"
	evtMatchCancel = "match_cancelled"
	evtQueueLeft   = "queue_left"
	evtGameReady   = "game_ready"
	evtMoveApplied = "move_applied"
	evtGameOver    = "game_over"
	// evtSimultaneousCommit: a player committed in a simultaneous phase
	// that still waits for others.
	evtSimultaneousCommit = "simultaneous_commit"
)

// wsEvent is the envelope ws-gateway sends to clients. Matches
// shared/ws.Event on the wire.
type wsEvent struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// matchFoundPayload is the payload under a match_found event.
type matchFoundPayload struct {
	MatchID string `json:"match_id"`
}

// matchReadyPayload is the payload under a match_ready event.
type matchReadyPayload struct {
	RoomID    string `json:"room_id"`
	SessionID string `json:"session_id"`
}

// movePayload mirrors the subset of runtime.MoveResult that bot-runner needs.
// Duplicated locally so bot-runner does not depend on the server's store
// package (which brings in SQL drivers).
type movePayload struct {
	Session struct {
		ID     string `json:"id"`
		RoomID string `json:"room_id"`
	} `json:"session"`
	State  engine.GameState `json:"state"`
	IsOver bool             `json:"is_over"`
	Result *engine.Result   `json:"result,omitempty"`
	// Phase is set when the new state is a simultaneous phase.
	Phase *phaseStatus `json:"phase,omitempty"`
}

// Runner wraps a single bot and plays numGames ranked matches.
type Runner struct {
	log      *slog.Logger
	username string
	gameID   string
	client   *client.Client
	bot      *botpkg.BotPlayer

	// busy is true from the moment a backfill activation is taken until the
	// bot is back in bot:available: through the activation task and then
	// the game it hands off. The reconciler leaves a busy bot alone, and a
	// stray activation that arrives meanwhile is dropped.
	busy atomic.Bool

	// games tracks backfill games still running after their activation task
	// returned, so RunBackfill waits for them before deregistering the bot.
	games sync.WaitGroup

	// committedPhase is the last simultaneous phase the bot committed in
	// during the current game, or noCommit. A bot plays one game at a time
	// on one goroutine (playGame), which resets it.
	committedPhase int

	// pacing is how long the bot takes over a move when a human plays in
	// the game (botpkg.LoadPacing; the zero value turns it off).
	pacing botpkg.Pacing
	// humanAtTable is whether a human plays in the current game, read from
	// the room when the game starts (tableHasHuman).
	humanAtTable bool
	// turn is the last turn the bot played and when it first saw it, so a
	// turn played again after a failure keeps its pacing start.
	turn turnClock
	// sleep holds a paced move; sleepCtx outside tests.
	sleep func(ctx context.Context, d time.Duration) error
}

// turnClock is when the bot first saw a turn, identified by the session's
// move count and the last_move_at that started the turn's clock.
type turnClock struct {
	moveCount  int
	lastMoveAt time.Time
	seenAt     time.Time
}

// New builds a Runner.
// gameID selects which adapter to use ("rootaccess", "tictactoe").
// profileName is the name of a personality profile (easy / medium / hard / aggressive).
func New(
	log *slog.Logger,
	username string,
	playerID uuid.UUID,
	gameID string,
	profileName string,
	c *client.Client,
) (*Runner, error) {
	cfg, err := botpkg.ConfigFromProfile(profileName)
	if err != nil {
		return nil, fmt.Errorf("profile %q: %w", profileName, err)
	}
	adapter, err := botadapter.NewWithProfile(gameID, cfg.Personality)
	if err != nil {
		return nil, fmt.Errorf("adapter for %q: %w", gameID, err)
	}

	return &Runner{
		log:      log.With("bot", username, "profile", profileName),
		username: username,
		gameID:   gameID,
		client:   c,
		bot: &botpkg.BotPlayer{
			ID:      playerID,
			GameID:  gameID,
			Adapter: adapter,
			Config:  cfg,
			Search:  mcts.Search,
		},
		committedPhase: noCommit,
		pacing:         botpkg.LoadPacing(),
		sleep:          sleepCtx,
	}, nil
}

// Run authenticates, then plays numGames ranked matches. numGames == 0 runs
// indefinitely until ctx is cancelled. A failed login aborts; per-game errors
// are logged and the loop continues.
//
// The player socket is dialed per game (with a fresh login and bounded
// backoff): ws-gateway closes a socket when its access token expires (4001)
// or its session is revoked (4003), so one socket cannot serve a resident
// bot for long. A game whose player socket drops before the match fails, and
// the next one starts from a new socket.
func (r *Runner) Run(ctx context.Context, numGames int) error {
	if err := r.client.Login(ctx); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	r.log.InfoContext(ctx, "authenticated")

	for i := 0; numGames == 0 || i < numGames; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		gameLog := r.log.With("game", i+1)
		if err := r.playOneOnFreshSocket(ctx, gameLog); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			gameLog.ErrorContext(ctx, "game failed", "error", err)
			// The bot may still be queued (the socket dropped while it
			// waited): leave, so the next join starts clean.
			leaveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
			if err := r.client.LeaveQueue(leaveCtx); err != nil {
				gameLog.WarnContext(leaveCtx, "leave queue after a failed game", "error", err)
			}
			cancel()
			// Small back-off so we do not spin on a server that is
			// rejecting everything.
			if err := sleepCtx(ctx, time.Second); err != nil {
				return err
			}
			continue
		}
	}
	return nil
}

// playOneOnFreshSocket dials the player socket and plays one game on it.
func (r *Runner) playOneOnFreshSocket(ctx context.Context, log *slog.Logger) error {
	playerWS, err := r.redial(ctx, r.client.DialPlayerWS)
	if err != nil {
		return fmt.Errorf("dial player ws: %w", err)
	}
	defer func() { _ = playerWS.Close() }()
	return r.playOne(ctx, playerWS, log)
}

// RunBackfill authenticates once, registers the bot in bot:known + bot:available,
// and runs an Asynq server that takes the bot into a match every time the
// match-service picks this bot for a human with no opponent in reach. Each game runs
// on ctx after its activation task completed.
//
// Between matches the bot sits idle in bot:available so the detector can pick
// a different bot for parallel activations. The bot never self-queues — if the
// activation signal never arrives, RunBackfill blocks until ctx is cancelled.
//
// The caller owns rdb; it should be a shared *redis.Client passed from main.
// asynqOpts wires the same Redis as a separate connection pool for Asynq.
func (r *Runner) RunBackfill(ctx context.Context, rdb *redis.Client, asynqOpts asynq.RedisClientOpt) error {
	if err := r.client.Login(ctx); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	r.log.InfoContext(ctx, "authenticated (backfill mode)")

	botID := r.bot.ID.String()

	// Register in the known + available sets atomically so the detector sees
	// a consistent view: a bot is never counted as "known but not available"
	// by virtue of the registration step itself.
	pipe := rdb.Pipeline()
	pipe.SAdd(ctx, keyBotKnown, botID)
	pipe.SAdd(ctx, keyBotAvailable, botID)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("register bot sets: %w", err)
	}

	// Deregister on exit using a fresh context — ctx is likely already
	// cancelled by the time we defer-run, and we still need the SREMs to
	// land so the detector stops considering us.
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := rdb.SRem(cleanupCtx, keyBotKnown, botID).Err(); err != nil {
			r.log.WarnContext(cleanupCtx, "srem bot:known on shutdown", "error", err)
		}
		if err := rdb.SRem(cleanupCtx, keyBotAvailable, botID).Err(); err != nil {
			r.log.WarnContext(cleanupCtx, "srem bot:available on shutdown", "error", err)
		}
	}()

	srv, mux := newActivationServer(asynqOpts, botID, asynqSlogAdapter{log: r.log},
		func(taskCtx context.Context, task *asynq.Task) error {
			return r.handleActivate(taskCtx, ctx, rdb, task)
		})

	insp := asynq.NewInspector(asynqOpts)
	defer func() { _ = insp.Close() }()
	reconciler := &availabilityReconciler{
		rdb:    rdb,
		botID:  botID,
		busy:   r.busy.Load,
		queued: func(context.Context) (int, error) { return pendingActivations(insp, activateQueue(botID)) },
		log:    r.log,
	}

	// Start, not Run: Run also waits for SIGTERM or SIGINT itself, so it would
	// never return on a context cancelled without a signal. main cancels ctx
	// on those signals.
	if err := srv.Start(mux); err != nil {
		return fmt.Errorf("start activation server: %w", err)
	}
	// Only once the server runs: after a failed start the reconciler would
	// re-add the bot to bot:available behind the deferred deregistration.
	go reconciler.run(ctx, reconcileInterval)

	r.log.InfoContext(ctx, "awaiting activation", "queue", activateQueue(botID), "task_type", botActivateTaskType(botID))

	<-ctx.Done()
	// Shutdown waits for a running activation handler. A game handed off by
	// an activation runs on ctx, so cancelling ctx ends it too; wait for it
	// before the deferred deregistration runs.
	srv.Shutdown()
	r.games.Wait()
	return ctx.Err()
}

// handleActivate is the per-bot Asynq handler. It covers only the
// activation: log in, join the queue, accept the proposal and join the room.
// Once the bot is in its game it hands the game to a goroutine on lifeCtx
// (the bot's lifetime, not the task's) and returns, so the task completes
// within the short timeout match-service gives it however long the game
// lasts. Any activation that does not reach a game returns the bot to
// bot:available before returning.
//
// The queue is unique to this bot, so receiving the task is itself the
// signal; we still verify the payload's player_id as defense in depth in
// case routing ever drifts.
//
// It always acknowledges (returns nil) once the payload parses: the task is
// enqueued with no retries, and a retry would put a second copy of the bot in
// the queue or replay an activation that already reached its game.
func (r *Runner) handleActivate(taskCtx, lifeCtx context.Context, rdb *redis.Client, task *asynq.Task) error {
	botID := r.bot.ID.String()

	var am activateMessage
	if err := json.Unmarshal(task.Payload(), &am); err != nil {
		return fmt.Errorf("unmarshal activate: %w", err)
	}
	if am.PlayerID != botID {
		r.log.WarnContext(taskCtx, "activate task targeted at different bot, ignoring",
			"task_player_id", am.PlayerID, "bot_id", botID)
		return nil
	}
	if !r.busy.CompareAndSwap(false, true) {
		// Still playing a previous activation's game. match-service only
		// activates bots in bot:available, which this one is not, so this
		// is a leftover task; the running game re-adds the bot when done.
		r.log.WarnContext(taskCtx, "activation while busy, ignoring", "human_id", am.HumanID)
		return nil
	}
	// Count the activation as a running game from here, so a shutdown that
	// reaches games.Wait while this handler still runs waits for it too.
	r.games.Add(1)
	handedOff := false
	defer func() {
		if !handedOff {
			r.release(taskCtx, rdb)
			r.games.Done()
		}
	}()

	if reason := staleReason(taskCtx, rdb, am, time.Now()); reason != "" {
		r.log.InfoContext(taskCtx, "dropping stale activation", "reason", reason, "human_id", am.HumanID, "issued_at", am.IssuedAt)
		return nil
	}

	r.log.InfoContext(taskCtx, "activated — joining queue")
	gameLog := r.log.With("trigger", "backfill")

	// Log in again for every activation: the access token lives 15 minutes
	// and a resident bot may have idled far longer since the last one.
	if err := r.client.Login(taskCtx); err != nil {
		gameLog.ErrorContext(taskCtx, "login before backfill game failed", "error", err)
		return nil
	}

	// Dial the player WS per activation: kept open between activations,
	// intermediaries close it on idle, which then surfaces as
	// match_found: unexpected EOF right after join. The game itself only
	// needs the room socket, so it is closed once the match started.
	mr, roomWS, err := func() (matchReadyPayload, *websocket.Conn, error) {
		playerWS, err := r.client.DialPlayerWS(taskCtx)
		if err != nil {
			return matchReadyPayload{}, nil, fmt.Errorf("dial player ws: %w", err)
		}
		defer func() { _ = playerWS.Close() }()
		return r.enterBackfillMatch(taskCtx, playerWS, gameLog)
	}()
	if err != nil {
		gameLog.ErrorContext(taskCtx, "backfill activation failed", "error", err)
		return nil
	}

	handedOff = true
	go r.playBackfillGame(lifeCtx, rdb, mr, roomWS, gameLog)
	return nil
}

// playBackfillGame plays a game handed off by handleActivate, then returns
// the bot to bot:available whatever the outcome: a failed game should not
// evict the bot permanently, and the detector's SREM-on-claim already keeps
// it from being picked while it plays.
func (r *Runner) playBackfillGame(ctx context.Context, rdb *redis.Client, mr matchReadyPayload, roomWS *websocket.Conn, log *slog.Logger) {
	defer r.games.Done()
	defer r.release(ctx, rdb)
	defer func() { _ = roomWS.Close() }()
	if err := r.playGame(ctx, roomWS, mr.RoomID, mr.SessionID, log); err != nil && ctx.Err() == nil {
		log.ErrorContext(ctx, "backfill game failed", "error", err)
	}
}

// release marks the bot idle and puts it back in bot:available. Idle comes
// first: once the bot is in the set the detector may activate it at once, and
// a still-busy bot would drop that activation. It drops ctx's cancellation:
// the task or lifetime context may already be done, and the re-add must
// still land.
func (r *Runner) release(ctx context.Context, rdb *redis.Client) {
	r.busy.Store(false)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := rdb.SAdd(ctx, keyBotAvailable, r.bot.ID.String()).Err(); err != nil {
		r.log.ErrorContext(ctx, "re-add bot:available", "error", err)
	}
}

// asynqSlogAdapter bridges Asynq's Logger interface to slog.
type asynqSlogAdapter struct{ log *slog.Logger }

func (a asynqSlogAdapter) Debug(args ...any) { a.log.Debug(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Info(args ...any)  { a.log.Info(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Warn(args ...any)  { a.log.Warn(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Error(args ...any) { a.log.Error(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Fatal(args ...any) { a.log.Error(fmt.Sprint(args...)) }

// enterBackfillMatch joins the queue, waits at most backfillJoinTimeout for
// the match to start and opens the room socket. If the bot does not get into
// a game it leaves the queue, so it never sits there after its activation:
// a second human may have paired with the first before the bot's POST
// /queue landed, or the activation ran out of time.
func (r *Runner) enterBackfillMatch(ctx context.Context, playerWS *websocket.Conn, log *slog.Logger) (matchReadyPayload, *websocket.Conn, error) {
	defer unblockOnDone(ctx, playerWS)()
	mr, err := r.enterMatch(ctx, playerWS, log, backfillJoinTimeout)
	if err != nil {
		if errors.Is(err, errMatchWaitTimeout) {
			log.WarnContext(ctx, "match did not materialize in time, withdrawing")
		}
		leaveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
		defer cancel()
		if leaveErr := r.client.LeaveQueue(leaveCtx); leaveErr != nil {
			log.WarnContext(leaveCtx, "leave queue after a failed activation", "error", leaveErr)
		}
		return mr, nil, err
	}
	roomWS, err := r.dialRoom(ctx, mr.RoomID)
	if err != nil {
		return mr, nil, fmt.Errorf("dial room ws: %w", err)
	}
	return mr, roomWS, nil
}

// enterMatch joins the queue and waits for the match to start. matchWait,
// when positive, bounds the wait from joining the queue to match_ready.
func (r *Runner) enterMatch(ctx context.Context, playerWS *websocket.Conn, log *slog.Logger, matchWait time.Duration) (matchReadyPayload, error) {
	if err := r.client.JoinQueue(ctx); err != nil {
		return matchReadyPayload{}, fmt.Errorf("join queue: %w", err)
	}
	log.InfoContext(ctx, "joined queue")

	mr, err := r.awaitMatch(ctx, playerWS, log, matchWait)
	if err != nil {
		return mr, err
	}
	log.InfoContext(ctx, "match ready", "room_id", logsafe.Value(mr.RoomID), "session_id", logsafe.Value(mr.SessionID))
	return mr, nil
}

// playOne runs one full queue → match → game → result cycle (autonomous
// mode, no bound on the match wait).
func (r *Runner) playOne(ctx context.Context, playerWS *websocket.Conn, log *slog.Logger) error {
	mr, err := r.enterMatch(ctx, playerWS, log, 0)
	if err != nil {
		return err
	}

	roomWS, err := r.dialRoom(ctx, mr.RoomID)
	if err != nil {
		return fmt.Errorf("dial room ws: %w", err)
	}
	defer func() { _ = roomWS.Close() }()

	return r.playGame(ctx, roomWS, mr.RoomID, mr.SessionID, log)
}

// dialRoom opens the room socket with bounded backoff.
func (r *Runner) dialRoom(ctx context.Context, roomID string) (*websocket.Conn, error) {
	return r.redial(ctx, func(ctx context.Context) (*websocket.Conn, error) {
		return r.client.DialRoomWS(ctx, roomID)
	})
}

// awaitMatch waits for the proposal, accepts it and waits for the room to be
// started. A positive wait bounds the whole handshake; running out of it
// returns errMatchWaitTimeout.
func (r *Runner) awaitMatch(ctx context.Context, playerWS *websocket.Conn, log *slog.Logger, wait time.Duration) (matchReadyPayload, error) {
	var mr matchReadyPayload
	waitCtx := ctx
	if wait > 0 {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(ctx, wait)
		defer cancel()
	}
	stop := unblockOnDone(waitCtx, playerWS)
	defer stop()

	// fail maps an error caused by the wait running out to the sentinel.
	fail := func(step string, err error) (matchReadyPayload, error) {
		if wait > 0 && ctx.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return mr, fmt.Errorf("%s: %w", step, errMatchWaitTimeout)
		}
		if ctx.Err() != nil {
			return mr, fmt.Errorf("%s: %w", step, ctx.Err())
		}
		return mr, fmt.Errorf("%s: %w", step, err)
	}

	// queue_left means the bot is out of the queue: match-service released
	// it (its human was matched with someone else) or it timed out. No
	// match_found will follow.
	var mf matchFoundPayload
	if err := readEventPayloadUnless(playerWS, evtMatchFound, evtQueueLeft, &mf); err != nil {
		return fail("match_found", err)
	}
	log.InfoContext(waitCtx, "match found", "match_id", logsafe.Value(mf.MatchID))

	if err := r.client.AcceptMatch(waitCtx, mf.MatchID); err != nil {
		return fail("accept match", err)
	}

	// Wait for the room to be started (opponent accepted too).
	// match_cancelled means the match could not be started; match-service
	// does not re-queue bots, so give up and let the caller recycle us.
	if err := readEventPayloadUnless(playerWS, evtMatchReady, evtMatchCancel, &mr); err != nil {
		return fail("match_ready", err)
	}
	return mr, nil
}

// playGame drives one session from the ready vote through game_over.
//
// Ranked flow: after match_ready each player dials the room WS, votes ready,
// and waits for game_ready. The initial state is fetched via GET /sessions —
// game_ready's payload does not include it. If the bot is the first to act,
// it must take its turn proactively (no server event will wake it otherwise);
// subsequent turns are triggered by move_applied events from the opponent.
//
// Events can be missed: the server auto-confirms bots, so a human who readies
// before the bot's room socket is subscribed starts the game with nobody
// listening for the bot. The ready vote's answer and a periodic state poll
// cover that, so a lost event never leaves the bot waiting out a turn timer.
//
// The room socket is redialed whenever it closes (see roomLink); the game
// goes on by polling until the new socket is up.
//
// In a simultaneous phase (the `phase` field of the session and of move
// events) the bot commits once per phase while it is pending; owesMove
// decides from the phase status and the last phase the bot committed in.
func (r *Runner) playGame(ctx context.Context, roomWS *websocket.Conn, roomID, sessionID string, log *slog.Logger) error {
	botID := engine.PlayerID(r.bot.ID.String())
	r.committedPhase = noCommit
	gameCtx, cancel := context.WithCancel(ctx)
	link := r.newRoomLink(gameCtx, roomWS, roomID, log)
	defer func() {
		cancel()
		link.close()
	}()

	ready, err := r.client.MarkReady(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("mark ready: %w", err)
	}
	if !ready.Started() {
		ended, err := r.awaitGameReady(ctx, link, sessionID, ready.Required)
		if err != nil {
			return fmt.Errorf("await game_ready: %w", err)
		}
		if ended {
			// The ready timeout ends a session nobody readied up for with
			// game_over and no game_ready ever follows.
			log.InfoContext(gameCtx, "session ended before it started")
			return nil
		}
	}

	// The seats do not change during a ranked game: read them once.
	r.humanAtTable = r.tableHasHuman(ctx, roomID, log)

	// Initial state — needed because game_ready payload omits state, and if
	// the bot is on turn right now nothing else will nudge us to act.
	// A bot that joins or reconnects mid-phase sees its own_move here and
	// does not commit again.
	view, err := r.fetchState(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("fetch initial state: %w", err)
	}
	if view.Result != nil {
		log.InfoContext(gameCtx, "game already over on join", "outcome", outcomeFromResult(view.Result, botID))
		return nil
	}
	if r.owesMove(view.State, view.Phase) {
		if err := r.playTurn(ctx, sessionID, view.State, log); err != nil {
			return fmt.Errorf("take initial turn: %w", err)
		}
	}

	// Main loop: react to opponent moves and terminal events, and poll the
	// state now and then in case an event was missed.
	poll := time.NewTicker(statePollInterval)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case err := <-link.readErr:
			// A dropped socket (token expiry, revoked session, gateway
			// restart) must not end the game: the link reconnects and the
			// poll plays on meanwhile.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			link.lost(err)

		case conn, ok := <-link.redialed:
			link.reconnected(conn, ok)

		case <-poll.C:
			view, err := r.fetchState(ctx, sessionID)
			if err != nil {
				log.WarnContext(gameCtx, "state poll failed", "error", err)
				continue
			}
			if view.Result != nil {
				log.InfoContext(gameCtx, "game over", "outcome", outcomeFromResult(view.Result, botID))
				return nil
			}
			if r.owesMove(view.State, view.Phase) {
				if err := r.playTurn(ctx, sessionID, view.State, log); err != nil {
					return fmt.Errorf("take turn: %w", err)
				}
			}

		case evt := <-link.events:
			switch evt.Type {
			case evtMoveApplied:
				var mp movePayload
				if err := json.Unmarshal(evt.Payload, &mp); err != nil {
					continue
				}
				if !r.owesMove(mp.State, mp.Phase) {
					continue
				}
				if err := r.playTurn(ctx, sessionID, mp.State, log); err != nil {
					return fmt.Errorf("take turn: %w", err)
				}

			case evtSimultaneousCommit:
				// Someone else committed. The bot acts on it only if it is
				// still pending, which covers a missed move_applied that
				// opened the phase.
				var ce commitEventPayload
				if err := json.Unmarshal(evt.Payload, &ce); err != nil || ce.SessionID != sessionID {
					continue
				}
				if !r.owesMove(engine.GameState{}, &ce.Phase) {
					continue
				}
				if err := r.playTurn(ctx, sessionID, engine.GameState{}, log); err != nil {
					return fmt.Errorf("take turn: %w", err)
				}

			case evtGameOver:
				var mp movePayload
				_ = json.Unmarshal(evt.Payload, &mp)
				log.InfoContext(gameCtx, "game over", "outcome", outcomeFromResult(mp.Result, botID))
				return nil

			default:
				// Ignore chat, presence, and other noise on the room channel.
			}
		}
	}
}

// awaitGameReady waits for game_ready, polling the session in case the event
// was missed. ended is true when the session finished before it started.
func (r *Runner) awaitGameReady(ctx context.Context, link *roomLink, sessionID string, required int) (ended bool, err error) {
	poll := time.NewTicker(statePollInterval)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case err := <-link.readErr:
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			// Reconnect and keep polling; see playGame.
			link.lost(err)
		case conn, ok := <-link.redialed:
			link.reconnected(conn, ok)
		case evt := <-link.events:
			switch evt.Type {
			case evtGameReady:
				return false, nil
			case evtGameOver:
				return true, nil
			}
		case <-poll.C:
			raw, err := r.client.GetSession(ctx, sessionID)
			if err != nil {
				continue
			}
			var s struct {
				Session struct {
					ReadyPlayers []string `json:"ready_players"`
				} `json:"session"`
				Result *engine.Result `json:"result"`
			}
			if json.Unmarshal(raw, &s) != nil {
				continue
			}
			if s.Result != nil {
				return true, nil
			}
			if required > 0 && len(s.Session.ReadyPlayers) >= required {
				return false, nil
			}
		}
	}
}

// fetchState returns the session's current state, result and phase status.
func (r *Runner) fetchState(ctx context.Context, sessionID string) (sessionView, error) {
	raw, err := r.client.GetSession(ctx, sessionID)
	if err != nil {
		return sessionView{}, err
	}
	var s sessionView
	if err := json.Unmarshal(raw, &s); err != nil {
		return sessionView{}, fmt.Errorf("decode session: %w", err)
	}
	return s, nil
}

// owesMove reports whether the bot should act on state and phase in the
// current game.
func (r *Runner) owesMove(state engine.GameState, phase *phaseStatus) bool {
	return owesMove(engine.PlayerID(r.bot.ID.String()), state, phase, r.committedPhase)
}

// pumpEvents reads conn on its own goroutine so callers can select on events,
// polls and cancellation together. A read error (including the one
// unblockOnDone forces on cancellation) or closing stop ends the pump.
func pumpEvents(conn *websocket.Conn, stop <-chan struct{}) (<-chan wsEvent, <-chan error) {
	events := make(chan wsEvent, 16)
	readErr := make(chan error, 1)
	go func() {
		for {
			var evt wsEvent
			if err := conn.ReadJSON(&evt); err != nil {
				readErr <- err
				return
			}
			select {
			case events <- evt:
			case <-stop:
				return
			}
		}
	}()
	return events, readErr
}

func outcomeFromResult(result *engine.Result, bot engine.PlayerID) string {
	if result != nil && result.Team != nil {
		return "team_" + string(result.Team.Outcome)
	}
	if result == nil || result.WinnerID == nil {
		return "draw"
	}
	if *result.WinnerID == bot {
		return "win"
	}
	return "loss"
}

// playTurn takes one turn, retrying a failed attempt (a network error, a
// server restart) up to turnAttempts times. If every attempt fails the turn is
// left to the server's turn timer and the game goes on: abandoning it would
// hand the human a forfeit and leave the bot out of bot:available until the
// session ends. Only cancellation of ctx is returned.
func (r *Runner) playTurn(ctx context.Context, sessionID string, hintState engine.GameState, log *slog.Logger) error {
	for attempt := 1; ; attempt++ {
		err := r.takeTurn(ctx, sessionID, hintState, log)
		if err == nil || ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt == turnAttempts {
			log.ErrorContext(ctx, "turn failed, leaving it to the turn timer", "attempts", attempt, "error", logsafe.Err(err))
			return nil
		}
		log.WarnContext(ctx, "turn failed, retrying", "attempt", attempt, "error", logsafe.Err(err))
		if err := sleepCtx(ctx, turnRetryDelay); err != nil {
			return err
		}
	}
}

// takeTurn runs MCTS on the current state and submits the resulting move.
// In a simultaneous phase the move is the bot's one commit for the phase.
// Errors returned from DecideMove are logged but not fatal — a game should
// continue even if a single turn fails to pick a move (shouldn't happen
// under normal conditions, but do not kill the whole runner).
//
// Before submitting, re-fetches authoritative state from the server. The
// WS payload can lag the server when the opponent's reaction to our own
// move races our event read — using it to decide what move to send risks
// a "not your turn" 400 because the server already advanced.
func (r *Runner) takeTurn(ctx context.Context, sessionID string, hintState engine.GameState, log *slog.Logger) error {
	seenAt := time.Now()
	fresh, err := r.fetchState(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("refresh state: %w", err)
	}
	if fresh.Result != nil {
		return nil
	}
	if fresh.Phase != nil && fresh.Phase.OwnMove != nil {
		// Committed earlier: by this bot before a reconnect, or by a
		// submission whose answer was lost.
		r.committedPhase = fresh.Phase.PhaseID
	}
	if !r.owesMove(fresh.State, fresh.Phase) {
		log.DebugContext(ctx, "skipped take turn: server says not our turn",
			"server_turn", fresh.State.CurrentPlayerID,
			"hint_turn", hintState.CurrentPlayerID,
			"in_phase", fresh.Phase != nil)
		return nil
	}

	turnStart := r.turnStart(fresh, seenAt)

	searchCtx, cancel := context.WithTimeout(ctx, r.bot.Config.MaxThinkTime+2*time.Second)
	defer cancel()

	// The runner plays many matches with one bot: tilt starts calm in each.
	r.bot.BindSession(sessionID)
	payload, err := r.bot.DecideMove(searchCtx, fresh.State)
	if err != nil {
		if errors.Is(err, botpkg.ErrNoMoves) {
			log.WarnContext(searchCtx, "no moves available, skipping turn")
			return nil
		}
		return fmt.Errorf("decide move: %w", err)
	}

	// Against a human the move waits out its pacing delay, search time
	// included; against bots it goes at once.
	if wait := r.moveWait(fresh, turnStart, time.Now()); wait > 0 {
		if err := r.sleep(ctx, wait); err != nil {
			return err
		}
	}

	if fresh.Phase != nil {
		err = r.client.Commit(ctx, sessionID, fresh.Phase.PhaseID, payload)
	} else {
		err = r.client.Move(ctx, sessionID, payload)
	}
	if fresh.Phase != nil && err == nil {
		r.committedPhase = fresh.Phase.PhaseID
		return nil
	}
	if fresh.Phase != nil && client.IsConflict(err) {
		// A 409 on a commit means the bot already committed in this phase
		// (a retry after a lost answer), the phase was revealed first, or
		// the game ended: the phase is done for the bot and retrying cannot
		// help. A paused game also answers 409, but the phase is still open
		// for the bot after the resume, so it is not marked done then.
		log.InfoContext(searchCtx, "commit refused", "phase_id", fresh.Phase.PhaseID, "error", err)
		if after, rerr := r.fetchState(ctx, sessionID); rerr != nil || after.Session.SuspendedAt == nil {
			r.committedPhase = fresh.Phase.PhaseID
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("submit move: %w", err)
	}
	return nil
}

// tableHasHuman reports whether a human plays in roomID. It asks only when
// pacing is on. A failed lookup counts as a human: pacing a game of bots
// costs seconds, while an unpaced bot is what a person must not get.
func (r *Runner) tableHasHuman(ctx context.Context, roomID string, log *slog.Logger) bool {
	if r.pacing.Max <= 0 {
		return false
	}
	players, err := r.client.GetRoomPlayers(ctx, roomID)
	if err != nil {
		log.WarnContext(ctx, "room players lookup failed, pacing as against a human", "error", logsafe.Err(err))
		return true
	}
	for _, p := range players {
		if !p.IsBot {
			return true
		}
	}
	return false
}

// turnStart returns when the bot first saw the turn of view, seenAt if this
// is the first time.
func (r *Runner) turnStart(view sessionView, seenAt time.Time) time.Time {
	s := view.Session
	if r.turn.moveCount == s.MoveCount && r.turn.lastMoveAt.Equal(s.LastMoveAt) && !r.turn.seenAt.IsZero() {
		return r.turn.seenAt
	}
	r.turn = turnClock{moveCount: s.MoveCount, lastMoveAt: s.LastMoveAt, seenAt: seenAt}
	return seenAt
}

// moveWait is how long to hold a move decided at now in the turn of view
// that started at turnStart: the rest of a random pacing delay when a human
// plays, capped so the move lands botpkg.PacingDeadlineMargin before the
// turn deadline; zero against bots.
func (r *Runner) moveWait(view sessionView, turnStart, now time.Time) time.Duration {
	delay := r.pacing.Delay(r.humanAtTable)
	if delay <= 0 {
		return 0
	}
	var deadline time.Time
	if t := view.Session.TurnTimeoutSecs; t != nil && *t > 0 {
		deadline = view.Session.LastMoveAt.Add(time.Duration(*t) * time.Second)
	}
	return botpkg.PaceWait(turnStart, delay, deadline, now)
}

// sleepCtx blocks for d or until ctx is cancelled, whichever comes first.
// Returns ctx.Err() on cancellation so the caller stops the game loop.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// --- wire helpers -----------------------------------------------------------

// errEventAborted is returned when the abort event arrives first.
var errEventAborted = errors.New("aborted by server event")

// readEventPayloadUnless reads events from conn until one of type wantType
// arrives and decodes its payload into out, or stops with errEventAborted if
// abortType arrives first. Other events are dropped: the player channel also
// carries presence and notification traffic. A nil out skips decoding.
func readEventPayloadUnless(conn *websocket.Conn, wantType, abortType string, out any) error {
	for {
		var evt wsEvent
		if err := conn.ReadJSON(&evt); err != nil {
			return err
		}
		switch evt.Type {
		case wantType:
			if out == nil {
				return nil
			}
			return json.Unmarshal(evt.Payload, out)
		case abortType:
			return fmt.Errorf("%w: %s", errEventAborted, abortType)
		}
	}
}
