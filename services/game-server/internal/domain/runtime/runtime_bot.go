package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/bot"
	botadapter "github.com/recess/game-server/internal/bot/adapter"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

// botTurnTimeout bounds one bot turn. Search has its own think limit; this
// covers a hung store call, which would otherwise hold the session's turn
// guard (botTurns) and silence the bot until a restart.
const botTurnTimeout = time.Minute

// A bot turn that fails on a transient error is played again after
// botTurnRetryDelay times the attempt number, at most botTurnMaxRetries
// times. A variable so tests can shorten it.
var botTurnRetryDelay = 2 * time.Second

const botTurnMaxRetries = 5

// botRegistry holds the in-memory map of active bot players keyed by their
// store.Player UUID. It is safe for concurrent use.
// It is a cache: a replica that never saw the add (a restart, or another
// replica handling the move) rebuilds the bot from its player row, see
// rebuildBot. A room's bots are dropped when the room finishes or closes
// (releaseRoom), so the map holds only bots of live rooms.
type botRegistry struct {
	mu   sync.RWMutex
	bots map[uuid.UUID]*bot.BotPlayer
	// byRoom lists the registered bots of each room, for releaseRoom.
	byRoom map[uuid.UUID]map[uuid.UUID]struct{}
	// roomOf is the room each registered bot was registered for.
	roomOf map[uuid.UUID]uuid.UUID
	// humans caches players whose row says they are not bots, so a human
	// move does not query the store to rule out a bot. is_bot is set when
	// the row is created (only the e2e seed tool flips it afterwards, before
	// the stack uses those accounts), so an entry does not go stale.
	humans map[uuid.UUID]struct{}
}

// maxCachedHumans bounds the humans cache; it is cleared when full.
const maxCachedHumans = 100_000

func newBotRegistry() *botRegistry {
	return &botRegistry{
		bots:   make(map[uuid.UUID]*bot.BotPlayer),
		byRoom: make(map[uuid.UUID]map[uuid.UUID]struct{}),
		roomOf: make(map[uuid.UUID]uuid.UUID),
		humans: make(map[uuid.UUID]struct{}),
	}
}

func (r *botRegistry) markHuman(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.humans) >= maxCachedHumans {
		clear(r.humans)
	}
	r.humans[id] = struct{}{}
}

func (r *botRegistry) knownHuman(id uuid.UUID) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.humans[id]
	return ok
}

// register adds bp, playing in roomID (uuid.Nil when no room is known).
func (r *botRegistry) register(bp *bot.BotPlayer, roomID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dropLocked(bp.ID)
	r.bots[bp.ID] = bp
	if roomID == uuid.Nil {
		return
	}
	r.roomOf[bp.ID] = roomID
	if r.byRoom[roomID] == nil {
		r.byRoom[roomID] = make(map[uuid.UUID]struct{})
	}
	r.byRoom[roomID][bp.ID] = struct{}{}
}

func (r *botRegistry) unregister(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dropLocked(id)
}

// releaseRoom drops every bot registered for roomID and reports how many.
func (r *botRegistry) releaseRoom(roomID uuid.UUID) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := r.byRoom[roomID]
	for id := range ids {
		delete(r.bots, id)
		delete(r.roomOf, id)
	}
	delete(r.byRoom, roomID)
	return len(ids)
}

func (r *botRegistry) dropLocked(id uuid.UUID) {
	delete(r.bots, id)
	room, ok := r.roomOf[id]
	if !ok {
		return
	}
	delete(r.roomOf, id)
	delete(r.byRoom[room], id)
	if len(r.byRoom[room]) == 0 {
		delete(r.byRoom, room)
	}
}

// size reports how many bots are registered.
func (r *botRegistry) size() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.bots)
}

func (r *botRegistry) get(id uuid.UUID) (*bot.BotPlayer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	bp, ok := r.bots[id]
	return bp, ok
}

// botTurns tracks the sessions with a bot turn in flight, so a session never
// has two think goroutines at once: a pause and resume inside a think window
// wakes the bot again, and a second think for the same turn would only end in
// a stale move. A wake that arrives while a turn is in flight is remembered
// and replayed when that turn ends, so it is never lost.
// The guard is per process: a wake handled by another replica is not seen.
// Across replicas, playBotTurn applies a move only on the turn it read, so
// the move that commits second is dropped.
type botTurns struct {
	mu sync.Mutex
	// inFlight maps a session to whether a wake arrived during its turn.
	inFlight map[uuid.UUID]bool
	// starts holds when this process first played the current bot turn of
	// each session, see start.
	starts map[uuid.UUID]botTurnStart
	// pacing is how long a bot takes over a move when a human plays in the
	// session (SetBotPacing).
	pacing bot.Pacing
}

// botTurnStart is when a turn, identified by its move count and the
// last_move_at that started its clock, was first played by a bot here.
type botTurnStart struct {
	moveCount  int
	lastMoveAt time.Time
	at         time.Time
}

// Turn starts are pruned once the map holds maxBotTurnStarts entries: those
// older than botTurnStartTTL go. A pruned turn still in play only starts its
// pacing again.
// defaultBotPacing is the pacing of a new Service. A variable so the
// package tests can play bots without it.
var defaultBotPacing = bot.DefaultPacing

const (
	maxBotTurnStarts = 1024
	botTurnStartTTL  = 15 * time.Minute
)

func newBotTurns() *botTurns {
	return &botTurns{
		inFlight: make(map[uuid.UUID]bool),
		starts:   make(map[uuid.UUID]botTurnStart),
		pacing:   defaultBotPacing,
	}
}

// start returns when session's current bot turn began: the first time this
// process played a bot in it, now if never. Keying the turn on move count and
// last_move_at gives the bots of one simultaneous phase (a commit changes
// neither) one shared start, keeps the start of a turn played again after a
// failure, and starts the turn over after a resume, which moves
// last_move_at.
func (t *botTurns) start(session store.GameSession, now time.Time) time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.starts[session.ID]; ok && s.moveCount == session.MoveCount && s.lastMoveAt.Equal(session.LastMoveAt) {
		return s.at
	}
	if len(t.starts) >= maxBotTurnStarts {
		for id, s := range t.starts {
			if now.Sub(s.at) > botTurnStartTTL {
				delete(t.starts, id)
			}
		}
	}
	t.starts[session.ID] = botTurnStart{moveCount: session.MoveCount, lastMoveAt: session.LastMoveAt, at: now}
	return now
}

func (t *botTurns) pace() bot.Pacing {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pacing
}

// claim marks a bot turn in flight for sessionID. It returns false, and
// records the wake for replay, when one already is.
func (t *botTurns) claim(sessionID uuid.UUID) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, busy := t.inFlight[sessionID]; busy {
		t.inFlight[sessionID] = true
		return false
	}
	t.inFlight[sessionID] = false
	return true
}

// release ends the turn in flight for sessionID and reports whether a wake
// arrived during it.
func (t *botTurns) release(sessionID uuid.UUID) (woken bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	woken = t.inFlight[sessionID]
	delete(t.inFlight, sessionID)
	return woken
}

// isBot returns true if the player is a bot. It checks the in-memory registry
// first and falls back to the store's is_bot column (survives server restarts).
func (svc *Service) isBot(ctx context.Context, playerID uuid.UUID) bool {
	if _, ok := svc.bots.get(playerID); ok {
		return true
	}
	_, ok := svc.botRow(ctx, playerID)
	return ok
}

// botRow loads playerID's row and reports whether it is a bot. A human is
// remembered so the next lookup skips the store; a failed lookup is not.
func (svc *Service) botRow(ctx context.Context, playerID uuid.UUID) (store.Player, bool) {
	if svc.bots.knownHuman(playerID) {
		return store.Player{}, false
	}
	p, err := svc.store.GetPlayer(ctx, playerID)
	if err != nil {
		return store.Player{}, false
	}
	if !p.IsBot {
		svc.bots.markHuman(playerID)
		return store.Player{}, false
	}
	return p, true
}

// SetBotPacing sets how long a bot takes over a move when a human plays in
// its session (bot.DefaultPacing until set). The zero Pacing turns pacing
// off.
func (svc *Service) SetBotPacing(p bot.Pacing) {
	svc.botTurns.mu.Lock()
	defer svc.botTurns.mu.Unlock()
	svc.botTurns.pacing = p
}

// humanSeated reports whether a human plays in roomID. A failed lookup counts
// as a human: pacing a game of bots costs seconds, while an unpaced bot is
// what a person at the table must not get.
func (svc *Service) humanSeated(ctx context.Context, roomID uuid.UUID) bool {
	players, err := svc.store.ListRoomPlayers(ctx, roomID)
	if err != nil {
		slog.WarnContext(ctx, "bot: list room players for pacing failed", "room_id", roomID, "error", err)
		return true
	}
	for _, p := range players {
		if !svc.isBot(ctx, p.PlayerID) {
			return true
		}
	}
	return false
}

// botMoveWait is how long the bot on the move in session holds a move it
// decided now: the rest of a random pacing delay counted from the turn's
// start when a human plays in the session, nothing otherwise. The move still
// lands bot.PacingDeadlineMargin before the turn deadline, so pacing never
// costs the bot its turn.
func (svc *Service) botMoveWait(ctx context.Context, session store.GameSession, turnStart time.Time) time.Duration {
	pacing := svc.botTurns.pace()
	if pacing.Max <= 0 {
		return 0
	}
	delay := pacing.Delay(svc.humanSeated(ctx, session.RoomID))
	if delay <= 0 {
		return 0
	}
	return bot.PaceWait(turnStart, delay, turnDeadline(session), time.Now())
}

// turnDeadline is when session's turn timer runs out, the zero time when it
// has none. The timer handler measures it the same way (isStaleTurnTimeout).
func turnDeadline(session store.GameSession) time.Time {
	if session.TurnTimeoutSecs == nil || *session.TurnTimeoutSecs <= 0 {
		return time.Time{}
	}
	return session.LastMoveAt.Add(time.Duration(*session.TurnTimeoutSecs) * time.Second)
}

// sleepCtx blocks for d or until ctx is done and returns ctx.Err() in the
// second case.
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

// RegisterBot adds a BotPlayer to the runtime registry without a room, so
// only UnregisterBot drops it. Room bots use RegisterRoomBot.
func (svc *Service) RegisterBot(bp *bot.BotPlayer) {
	svc.bots.register(bp, uuid.Nil)
}

// RegisterRoomBot adds a BotPlayer seated in roomID to the runtime registry.
// Call this after creating the bot's store.Player row. It is dropped when
// the bot is removed (UnregisterBot) or the room finishes or closes
// (ReleaseRoomBots).
func (svc *Service) RegisterRoomBot(bp *bot.BotPlayer, roomID uuid.UUID) {
	svc.bots.register(bp, roomID)
}

// UnregisterBot removes a BotPlayer from the runtime registry.
// Call this when the bot leaves the room.
func (svc *Service) UnregisterBot(playerID uuid.UUID) {
	svc.bots.unregister(playerID)
}

// BotLoaded reports whether playerID is held in the in-memory bot registry.
func (svc *Service) BotLoaded(playerID uuid.UUID) bool {
	_, ok := svc.bots.get(playerID)
	return ok
}

// ReleaseRoomBots drops the bots of roomID from the registry. Call it when
// the room finishes or closes. A rematch in the same room rebuilds them
// from their player rows on their first turn (rebuildBot).
func (svc *Service) ReleaseRoomBots(roomID uuid.UUID) {
	if svc == nil {
		return
	}
	if n := svc.bots.releaseRoom(roomID); n > 0 {
		svc.log.Debug("released room bots", "room_id", roomID, "bots", n)
	}
}

// WakeBot fires the bot whose turn it is in sessionID, if any. Call it after
// anything that lets a stalled session move again, such as a resume: a bot
// whose turn was interrupted by a pause has nothing else to wake it.
func (svc *Service) WakeBot(ctx context.Context, hub *ws.Hub, sessionID uuid.UUID) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil || session.FinishedAt != nil || session.SuspendedAt != nil {
		return
	}
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		return
	}
	svc.fireBots(ctx, hub, session, state)
}

// ResumeBotTurns wakes the bots on the move in every casual session that has
// any: the bot on the move in a turn-based state, or every bot of a
// simultaneous phase that has not committed yet. Call it on startup: a bot
// turn lives in a goroutine, so a restart in the middle of one loses it, and
// nothing else wakes a bot that is on the move. Sessions still in the ready
// check are left alone; the last ready vote starts them. A bot that another
// replica is already playing gets a second turn computed, but playBotTurn
// applies a move only on the turn it read (and a phase commit only once per
// bot), so at most one of them lands.
func (svc *Service) ResumeBotTurns(ctx context.Context, hub *ws.Hub) {
	sessions, err := svc.store.ListSessionsWithBots(ctx)
	if err != nil {
		svc.log.ErrorContext(ctx, "resume bot turns: list sessions", "error", err)
		return
	}
	woken := 0
	for _, s := range sessions {
		var state engine.GameState
		if err := json.Unmarshal(s.State, &state); err != nil {
			continue
		}
		if !svc.botsOnMove(ctx, s, state) || !svc.sessionStarted(ctx, s) {
			continue
		}
		svc.fireBots(ctx, hub, s, state)
		woken++
	}
	svc.log.InfoContext(ctx, "resume bot turns complete", "woken", woken)
}

// botsOnMove reports whether state, session's state, may have a bot to wake:
// it is a simultaneous phase (fireBots then fires only its uncommitted bots),
// or the player on the move is a bot.
func (svc *Service) botsOnMove(ctx context.Context, session store.GameSession, state engine.GameState) bool {
	if game, err := svc.registry.Get(session.GameID); err == nil && len(engine.SimultaneousPlayers(game, state)) > 0 {
		return true
	}
	current, err := uuid.Parse(string(state.CurrentPlayerID))
	return err == nil && svc.isBot(ctx, current)
}

// sessionStarted reports whether session passed its ready check, by the rule
// the store's VoteReady starts a game with: every human seat is in
// ready_players, which is kept after the game starts. A lookup failure counts
// as not started, so recovery never moves a game early.
func (svc *Service) sessionStarted(ctx context.Context, session store.GameSession) bool {
	players, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		svc.log.ErrorContext(ctx, "list room players", "session_id", session.ID, "error", err)
		return false
	}
	for _, p := range players {
		if !slices.Contains(session.ReadyPlayers, p.PlayerID.String()) && !svc.isBot(ctx, p.PlayerID) {
			return false
		}
	}
	return true
}

// MaybeFireBot checks whether currentPlayerID is a bot and, if so,
// launches a goroutine to decide and apply its move.
//
// This is a no-op if currentPlayerID is not a bot this server plays (see
// rebuildBot).
// Must only be called when the game is not yet over.
// The goroutine re-checks session state before acting to handle races with
// surrender, timeout, and other concurrent operations. Only one bot turn
// runs per session at a time; a call made while one is in flight is replayed
// once it ends (see botTurns). A turn that fails on a transient error (a
// store call, a failed move) is tried again after a short delay, up to
// botTurnMaxRetries times.
func (svc *Service) MaybeFireBot(ctx context.Context, hub *ws.Hub, sessionID uuid.UUID, currentPlayerID uuid.UUID) {
	svc.fireBot(ctx, hub, sessionID, currentPlayerID, 0)
}

// fireBot is MaybeFireBot for the attempt-th retry of the same turn.
func (svc *Service) fireBot(ctx context.Context, hub *ws.Hub, sessionID, currentPlayerID uuid.UUID, attempt int) {
	bp, ok := svc.bots.get(currentPlayerID)
	var botRow store.Player
	if !ok {
		if botRow, ok = svc.botRow(ctx, currentPlayerID); !ok {
			return
		}
	}

	if !svc.botTurns.claim(sessionID) {
		return
	}

	go func() { //nolint:gosec,contextcheck // G118: the turn drops only cancellation; the follow-up wake and retries start a fresh root on purpose
		// Drop the caller's cancellation: the HTTP request context that
		// triggered the human move may already be cancelled by the time
		// the bot finishes thinking.
		turnCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), botTurnTimeout)
		next, fireNext, wake, retry := svc.playBotTurn(turnCtx, hub, sessionID, currentPlayerID, bp, botRow)
		cancel()
		// The follow-up wake runs even when the turn timed out. It starts a
		// fresh context so each bot turn gets its own trace instead of one
		// trace (and one pinned request context) for the whole game.
		botCtx := context.Background()

		// A wake during the turn is replayed from the session's current
		// state, which also covers the next player being a bot. A move in a
		// simultaneous phase asks for the same: the phase's other bots, or
		// the bots of whatever followed the reveal, come from that state.
		if svc.botTurns.release(sessionID) || wake {
			svc.WakeBot(botCtx, hub, sessionID) //nolint:contextcheck // fresh root per bot turn, see botCtx
			return
		}
		// Nothing else wakes a bot whose turn failed: the human is waiting
		// for it. The retry re-reads the session, so a turn that ended in
		// the meantime makes it a no-op.
		if retry {
			if attempt >= botTurnMaxRetries {
				slog.ErrorContext(turnCtx, "bot: turn failed, giving up", "session_id", sessionID, "player_id", currentPlayerID, "attempts", attempt+1)
				return
			}
			time.AfterFunc(botTurnRetryDelay*time.Duration(attempt+1), func() {
				svc.fireBot(botCtx, hub, sessionID, currentPlayerID, attempt+1) //nolint:contextcheck // fresh root per bot turn, see botCtx
			})
			return
		}
		// Re-fire if the new current player is also a bot. In rootaccess,
		// `resolveRound` sets the previous round's winner as the starter of
		// the next round; if the bot just won, `state.CurrentPlayerID` is the
		// bot again and nothing else will wake it (no HTTP /move call happens
		// until the human plays, which they can't because it's not their
		// turn). playBotTurn re-reads state and no-ops if the situation has
		// changed, so redundant calls are safe. Every other "after a move,
		// wake the next bot" path goes through FireBots.
		if fireNext {
			svc.MaybeFireBot(botCtx, hub, sessionID, next) //nolint:contextcheck // fresh root per bot turn, see botCtx
		}
	}()
}

// playBotTurn decides and applies the bot's move for one turn. It returns the
// player to move next and whether that player should be fired, which is true
// only when a move was applied and the game goes on. wake is true instead
// when the move went to a simultaneous phase: the caller then wakes the
// session's bots from its current state (WakeBot). retry is true when the
// turn failed on an error that may pass (a store call, a failed move): the
// caller plays the turn again after a delay.
func (svc *Service) playBotTurn(botCtx context.Context, hub *ws.Hub, sessionID, currentPlayerID uuid.UUID, bp *bot.BotPlayer, botRow store.Player) (next uuid.UUID, fireNext, wake, retry bool) {
	// Re-fetch session to guard against races (surrender, timeout, etc.)
	session, err := svc.store.GetGameSession(botCtx, sessionID)
	if err != nil {
		if isNotFound(err) {
			return uuid.Nil, false, false, false
		}
		slog.ErrorContext(botCtx, "bot: get session failed", "session_id", sessionID, "error", err)
		return uuid.Nil, false, false, true
	}
	if session.FinishedAt != nil || session.SuspendedAt != nil {
		return uuid.Nil, false, false, false
	}

	if bp == nil {
		if bp = svc.rebuildBot(session, botRow); bp == nil {
			return uuid.Nil, false, false, false
		}
		svc.bots.register(bp, session.RoomID)
	}

	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		slog.ErrorContext(botCtx, "bot: decode state failed", "session_id", sessionID, "error", err)
		return uuid.Nil, false, false, false
	}

	// Guard: only act when it is actually this bot's turn: it is the player
	// on the move, or in a simultaneous phase it owes a move it has not
	// committed yet. This prevents spurious moves when the bot is
	// registered but not on the move (e.g. when fired from handleAddBot on
	// an already-active session where the human is still to move).
	me := engine.PlayerID(currentPlayerID.String())
	var order []engine.PlayerID
	if game, err := svc.registry.Get(session.GameID); err == nil {
		order = engine.SimultaneousPlayers(game, state)
	}
	inPhase := len(order) > 0
	if inPhase {
		if !slices.Contains(order, me) {
			return uuid.Nil, false, false, false
		}
		commits, err := svc.store.ListSimultaneousCommits(botCtx, sessionID, session.MoveCount)
		if err != nil {
			slog.ErrorContext(botCtx, "bot: list phase commits failed", "session_id", sessionID, "error", err)
			return uuid.Nil, false, false, true
		}
		if hasCommit(commits, me) {
			return uuid.Nil, false, false, false
		}
	} else if state.CurrentPlayerID != me {
		return uuid.Nil, false, false, false
	}

	// Guard: don't call DecideMove on a terminal state.
	if bp.Adapter.IsTerminal(bot.NewBotState(state)) {
		return uuid.Nil, false, false, false
	}

	// The turn the move is computed for. The move is applied only if the
	// session is still on it, so a turn that ended while the bot thought (a
	// timeout, another replica's bot turn) never receives this move, even
	// when the turn has come back to the bot.
	thinkTurn := session.MoveCount
	turnStart := svc.botTurns.start(session, time.Now())

	// A room bot plays every rematch of its room: tilt starts calm in each.
	bp.BindSession(sessionID.String())
	payload, err := bp.DecideMove(botCtx, state)
	if err != nil {
		if errors.Is(err, bot.ErrNoMoves) {
			return uuid.Nil, false, false, false
		}
		slog.ErrorContext(botCtx, "bot: decide move failed", "session_id", sessionID, "player_id", bp.ID, "error", err)
		return uuid.Nil, false, false, true
	}

	// With a human at the table the move waits out its pacing delay, in the
	// bot's own turn. The wait holds no lock, only this session's botTurns
	// entry, so other sessions' bots go on. The search time counts inside it.
	if wait := svc.botMoveWait(botCtx, session, turnStart); wait > 0 {
		if err := sleepCtx(botCtx, wait); err != nil {
			slog.WarnContext(botCtx, "bot: turn timed out while pacing", "session_id", sessionID, "player_id", bp.ID)
			return uuid.Nil, false, false, true
		}
	}

	result, err := svc.applyMove(botCtx, sessionID, bp.ID, payload, applyOpts{expectedMoveCount: &thinkTurn})
	if errors.Is(err, errStaleTurn) {
		slog.InfoContext(botCtx, "bot: turn ended while thinking, move dropped", "session_id", sessionID, "player_id", bp.ID, "think_move_count", thinkTurn)
		return uuid.Nil, false, false, false
	}
	if errors.Is(err, ErrGameOver) || errors.Is(err, ErrSuspended) || errors.Is(err, ErrSessionNotFound) || errors.Is(err, store.ErrSessionFinished) {
		// The game ended or paused while the bot thought or paced: a normal
		// race, not a failure. A resume wakes the bot again.
		slog.InfoContext(botCtx, "bot: session ended or paused before the move, move dropped", "session_id", sessionID, "player_id", bp.ID, "error", err)
		return uuid.Nil, false, false, false
	}
	if errors.Is(err, ErrAlreadyCommitted) {
		// Another replica's turn for this bot committed first.
		return uuid.Nil, false, false, false
	}
	if err != nil {
		// A refused move is retried too: the bot decides again, and the
		// retries are bounded.
		slog.ErrorContext(botCtx, "bot: apply move failed", "session_id", sessionID, "player_id", bp.ID, "error", err)
		retryable := retryableMoveError(err) || errors.Is(err, ErrInvalidMove)
		return uuid.Nil, false, false, retryable
	}

	eventType := ws.EventMoveApplied
	if result.IsOver {
		eventType = ws.EventGameOver
	}

	players, _ := svc.store.ListRoomPlayers(botCtx, result.Session.RoomID)
	svc.BroadcastMove(botCtx, hub, result, eventType, players)

	if result.IsOver {
		return uuid.Nil, false, false, false
	}
	// A phase move, or a move that opened a phase: a phase has no single
	// player on the move. Phase is always nil for games without phases.
	if inPhase || result.Phase != nil {
		return uuid.Nil, false, true, false
	}
	next, err = uuid.Parse(string(result.State.CurrentPlayerID))
	if err != nil {
		return uuid.Nil, false, false, false
	}
	return next, true, false, false
}

// rebuildBot recreates the BotPlayer of a room bot that is not in this
// replica's registry: the server restarted since the bot was added, or
// another replica handled the add. Returns nil for bots this server does not
// play: ranked sessions belong to bot-runner, whose bots are API clients.
// The profile comes from bot_profile, then from the "bot:<profile>:" username
// of bots added before the column was written, then defaults to medium like
// add-bot does.
func (svc *Service) rebuildBot(session store.GameSession, p store.Player) *bot.BotPlayer {
	if session.Mode != store.SessionModeCasual {
		return nil
	}
	profile := "medium"
	if p.BotProfile != nil {
		profile = *p.BotProfile
	} else if parts := strings.SplitN(p.Username, ":", 3); len(parts) == 3 && parts[0] == "bot" {
		profile = parts[1]
	}
	cfg, err := bot.ConfigFromProfile(profile)
	if err != nil {
		cfg, _ = bot.ConfigFromProfile("medium")
	}
	adapter, err := botadapter.NewWithProfile(session.GameID, cfg.Personality)
	if err != nil {
		slog.Error("bot: rebuild failed", "player_id", p.ID, "game_id", session.GameID, "error", err)
		return nil
	}
	return &bot.BotPlayer{ID: p.ID, GameID: session.GameID, Adapter: adapter, Config: cfg, Search: mcts.Search}
}
