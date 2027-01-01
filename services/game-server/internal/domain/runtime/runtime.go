package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/shared/audit"
	sharedEvents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/taskoutbox"
	"github.com/redis/go-redis/v9"
)

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrGameNotFound    = errors.New("game not found")
	ErrNotYourTurn     = errors.New("it is not your turn")
	ErrGameOver        = errors.New("game is already over")
	ErrInvalidMove     = errors.New("invalid move")
	ErrSuspended       = errors.New("game is suspended")
	// ErrMoveConflict means another move or a timeout ended the turn while
	// this move was being applied. The client should refresh and retry.
	ErrMoveConflict = errors.New("the turn changed before the move was applied")

	// errStaleTurn is returned when a turn-timer or bot move targets a turn
	// that already ended.
	errStaleTurn = errors.New("turn already ended")
)

// applyOpts carries internal-only knobs for applyMove.
type applyOpts struct {
	// expectedMoveCount, when set, rejects the move with errStaleTurn unless
	// the session is still on that turn.
	expectedMoveCount *int
	// fromTurnTimer marks a move applied by the turn timer's own handler. The
	// expiring timer task is still active in asynq and cannot be cancelled.
	fromTurnTimer bool
	// endedBy overrides the engine-derived ended_by when the move ends the
	// game, so the stored result and the published event agree.
	endedBy store.EndedBy
	// timedOutPlayer, when set, records a turn_timeout session event ahead of
	// the move. It must be appended before a game-over Persist flushes the
	// stream, or it would recreate the stream after the session ended.
	timedOutPlayer *uuid.UUID
	// withdraw applies a surrender through engine.Withdrawer instead of a
	// player move: no turn check, recorded as a move and a withdrawal.
	withdraw bool
	// phaseID, when set, is the simultaneous phase the client made its move
	// for. The move is refused with ErrMoveConflict unless that phase is
	// still the open one, so a commit that loses the race with the reveal is
	// never taken for the next phase or turn.
	phaseID *int
}

// MoveResult is returned after a move is successfully applied.
type MoveResult struct {
	Session store.GameSession `json:"session"`
	State   engine.GameState  `json:"state"`
	IsOver  bool              `json:"is_over"`
	Result  *engine.Result    `json:"result,omitempty"`
	// BeforeStart is set when a withdrawal happened during the ready check:
	// the game has not started, so the caller fires no bot (the last ready
	// vote does, through OnAllReady).
	BeforeStart bool `json:"-"`
	// Phase is the simultaneous phase the session is in after the call
	// (engine.SimultaneousGame), nil outside one. It lists who owes a move
	// and who committed one, never what they committed.
	Phase *PhaseStatus `json:"phase,omitempty"`
	// CommittedBy is set when the call committed a move to a simultaneous
	// phase that still waits for other players: nothing was applied, State
	// is the unchanged phase state, and BroadcastMove sends a
	// simultaneous_commit event instead of the move.
	CommittedBy *uuid.UUID `json:"-"`
}

// Service processes moves for active game sessions.
type Service struct {
	store    store.Store
	registry engine.Registry
	timer    Timer
	events   *events.Store
	producer *streams.Producer
	tasks    *taskoutbox.Relay
	bots     *botRegistry
	botTurns *botTurns
	log      *slog.Logger
}

// New creates a new runtime Service. rdb is optional — pass nil in tests
// that don't exercise event publishing. When non-nil, a Streams Producer
// is wired so the outbox relay can XADD game.session.finished.
func New(st store.Store, registry engine.Registry, ev *events.Store, rdb *redis.Client, log *slog.Logger) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	var prod *streams.Producer
	if rdb != nil {
		prod = streams.NewProducer(rdb)
	}
	return &Service{
		store:    st,
		registry: registry,
		events:   ev,
		producer: prod,
		bots:     newBotRegistry(),
		botTurns: newBotTurns(),
		log:      log,
	}
}

// SetTimer attaches a Timer to the service.
// Call this after constructing both Service and Timer to avoid a circular dep.
func (svc *Service) SetTimer(t Timer) {
	svc.timer = t
}

// SetTaskRelay installs the relay for task_outbox rows (audit:record). Without
// one (tests) committed tasks wait for a relay loop.
func (svc *Service) SetTaskRelay(r *taskoutbox.Relay) {
	svc.tasks = r
}

// DefaultReadyTimeout is the time players have to confirm asset loading.
// Inject a shorter duration in tests to avoid waiting 60 seconds.
const DefaultReadyTimeout = 60 * time.Second

// StartSession initiates the ready handshake for a newly created session.
func (svc *Service) StartSession(ctx context.Context, session store.GameSession, hub *ws.Hub, readyTimeout time.Duration) {
	players, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err == nil {
		hasHuman := false
		for _, p := range players {
			if svc.isBot(ctx, p.PlayerID) {
				_, _ = svc.store.VoteReady(ctx, session.ID, p.PlayerID)
			} else {
				hasHuman = true
			}
		}
		// If no humans, all bots are ready — start immediately.
		// If there are humans, let their VoteReady call trigger consensus.
		// Evaluating here would let bot auto-confirms satisfy the threshold
		// before any human has confirmed.
		if !hasHuman {
			svc.OnAllReady(ctx, session, hub)
			goto appendEvent
		}
	}

	if svc.timer != nil {
		svc.timer.ScheduleReady(session.ID, readyTimeout)
	}

appendEvent:

	if svc.events != nil {
		svc.events.Append(ctx, session.ID, events.TypeGameStarted, nil, map[string]any{
			"game_id":           session.GameID,
			"turn_timeout_secs": session.TurnTimeoutSecs,
		})
	}
}

// BroadcastMove fans out a MoveResult to all clients in the room.
func (svc *Service) BroadcastMove(
	ctx context.Context,
	hub *ws.Hub,
	result MoveResult,
	eventType ws.EventType,
	players []store.RoomPlayer,
) {
	// A commit to a simultaneous phase applied nothing: the room learns who
	// committed, never the move.
	if result.CommittedBy != nil {
		svc.broadcastCommit(ctx, hub, result)
		return
	}
	// Session.State is the raw server state (every hand, the deal secret).
	// Clients get the state through result.State, filtered per viewer below.
	result.Session = publicSession(result.Session)
	game, err := svc.registry.Get(result.Session.GameID)
	if err != nil {
		// No game filters the state, so it is not sent: clients reload the
		// session, which goes through the filter.
		result.State = engine.GameState{CurrentPlayerID: result.State.CurrentPlayerID}
		hub.Broadcast(ctx, result.Session.RoomID, ws.Event{Type: eventType, Payload: result})
		return
	}

	sf, ok := game.(engine.StateFilter)
	if !ok {
		result.State = dealrand.Strip(result.State)
		hub.Broadcast(ctx, result.Session.RoomID, ws.Event{Type: eventType, Payload: result})
		return
	}

	// Players who surrendered and left are no longer in this game: they may
	// be playing another one, and its screen must not get this game's moves.
	withdrawn, err := svc.store.ListWithdrawals(ctx, result.Session.ID)
	if err != nil {
		svc.log.ErrorContext(ctx, "BroadcastMove: list withdrawals", "session_id", result.Session.ID, "error", err)
	}
	playerIDs := make([]uuid.UUID, 0, len(players))
	for _, p := range players {
		if !slices.Contains(withdrawn, p.PlayerID) {
			playerIDs = append(playerIDs, p.PlayerID)
		}
	}

	spectatorResult := result
	spectatorResult.State = dealrand.Strip(sf.FilterState(result.State, engine.PlayerID("")))

	hub.BroadcastToRoom(ctx,
		result.Session.RoomID,
		playerIDs,
		func(playerID uuid.UUID) ws.Event {
			filtered := result
			filtered.State = dealrand.Strip(sf.FilterState(result.State, engine.PlayerID(playerID.String())))
			return ws.Event{Type: eventType, Payload: filtered}
		},
		ws.Event{Type: eventType, Payload: spectatorResult},
	)
}

// BroadcastSessionStarted fans out an EventGameStarted event with per-player
// filtered state. For games that implement engine.StateFilter, each player
// receives only their own view; the room-channel (spectator) copy has private
// information stripped (playerID == "").
//
// A game without StateFilter sends every viewer the same state, without the
// deal secret. When a prerequisite is missing (room players unavailable, game
// not registered, or state cannot be unmarshaled) the room gets the session
// without any state: clients load it through the filtered session endpoint.
func (svc *Service) BroadcastSessionStarted(ctx context.Context, hub *ws.Hub, session store.GameSession) {
	stateless := ws.Event{Type: ws.EventGameStarted, Payload: map[string]any{"session": publicSession(session)}}

	players, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		hub.Broadcast(ctx, session.RoomID, stateless)
		return
	}

	game, err := svc.registry.Get(session.GameID)
	if err != nil {
		hub.Broadcast(ctx, session.RoomID, stateless)
		return
	}

	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		hub.Broadcast(ctx, session.RoomID, stateless)
		return
	}

	view := func(engine.PlayerID) engine.GameState { return dealrand.Strip(state) }
	if sf, ok := game.(engine.StateFilter); ok {
		view = func(pid engine.PlayerID) engine.GameState { return dealrand.Strip(sf.FilterState(state, pid)) }
	}

	projectSession := func(pid engine.PlayerID) store.GameSession {
		raw, err := json.Marshal(view(pid))
		if err != nil {
			return publicSession(session)
		}
		cp := session
		cp.State = raw
		return cp
	}

	playerIDs := make([]uuid.UUID, len(players))
	for i, p := range players {
		playerIDs[i] = p.PlayerID
	}

	spectatorSession := projectSession(engine.PlayerID(""))

	hub.BroadcastToRoom(ctx,
		session.RoomID,
		playerIDs,
		func(playerID uuid.UUID) ws.Event {
			return ws.Event{
				Type:    ws.EventGameStarted,
				Payload: map[string]any{"session": projectSession(engine.PlayerID(playerID.String()))},
			}
		},
		ws.Event{Type: ws.EventGameStarted, Payload: map[string]any{"session": spectatorSession}},
	)
}

// ApplyMove validates and applies a player move to the given session.
func (svc *Service) ApplyMove(ctx context.Context, sessionID, playerID uuid.UUID, payload map[string]any) (MoveResult, error) {
	return svc.applyMove(ctx, sessionID, playerID, payload, applyOpts{})
}

// ApplyPhaseMove is ApplyMove for a commit the client made for the
// simultaneous phase phaseID. It fails with ErrMoveConflict when that phase
// is no longer open (revealed, or the session left the phase), instead of
// taking the move for whatever turn or phase the session is in now.
func (svc *Service) ApplyPhaseMove(ctx context.Context, sessionID, playerID uuid.UUID, payload map[string]any, phaseID int) (MoveResult, error) {
	return svc.applyMove(ctx, sessionID, playerID, payload, applyOpts{phaseID: &phaseID})
}

func (svc *Service) applyMove(ctx context.Context, sessionID, playerID uuid.UUID, payload map[string]any, opts applyOpts) (MoveResult, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, ErrSessionNotFound
	}
	if session.FinishedAt != nil {
		return MoveResult{}, ErrGameOver
	}
	// A player may always surrender, paused or not.
	if session.SuspendedAt != nil && !opts.withdraw {
		return MoveResult{}, ErrSuspended
	}
	if opts.expectedMoveCount != nil && session.MoveCount != *opts.expectedMoveCount {
		return MoveResult{}, errStaleTurn
	}
	// The turn that this move ends; its timer is disarmed after commit.
	endedTurn := session

	// A withdrawal during the ready check: no turn timer runs yet, so none is
	// cancelled or armed. The leaver stays not ready, so if the others are
	// waiting on nobody else, the ready timeout aborts the session.
	beforeStart := false
	// The humans seated at the table, for the check that a withdrawal left
	// only bots. Seats do not change while a session runs.
	var humans []uuid.UUID
	if opts.withdraw {
		roomPlayers, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
		if err != nil {
			return MoveResult{}, fmt.Errorf("ApplyMove: list players: %w", err)
		}
		beforeStart = len(readyTimeoutOutcome(roomPlayers, session.ReadyPlayers).notReady) > 0
		humans = svc.humanPlayers(ctx, roomPlayers)
	}

	game, err := svc.registry.Get(session.GameID)
	if err != nil {
		return MoveResult{}, ErrGameNotFound
	}

	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: deserialize state: %w", err)
	}

	move := engine.Move{
		PlayerID:      engine.PlayerID(playerID.String()),
		Payload:       payload,
		Timestamp:     time.Now(),
		FromTurnTimer: opts.fromTurnTimer,
	}

	// A simultaneous phase takes commits instead of moves. Games without
	// phases never get here, so their path below is unchanged.
	order := engine.SimultaneousPlayers(game, state)
	// A move made for a phase that is not the open one. The check is
	// repeated under the session lock in applyInPhase, which catches a
	// reveal that lands between this read and the commit.
	if opts.phaseID != nil && (len(order) == 0 || *opts.phaseID != session.MoveCount) {
		return MoveResult{}, ErrMoveConflict
	}
	if len(order) > 0 {
		return svc.applyInPhase(ctx, phaseCall{
			session:     session,
			game:        game,
			state:       state,
			order:       order,
			move:        move,
			playerID:    playerID,
			opts:        opts,
			beforeStart: beforeStart,
			humans:      humans,
		})
	}

	var newState engine.GameState
	if opts.withdraw {
		w, ok := game.(engine.Withdrawer)
		if !ok {
			return MoveResult{}, fmt.Errorf("ApplyMove: %s does not support withdrawal", session.GameID)
		}
		if newState, err = w.Withdraw(state, move.PlayerID); err != nil {
			return MoveResult{}, fmt.Errorf("%w: %s", ErrInvalidMove, err.Error())
		}
	} else {
		if _, reserved := payload[withdrawPayloadKey]; reserved {
			return MoveResult{}, fmt.Errorf("%w: %s is reserved", ErrInvalidMove, withdrawPayloadKey)
		}
		// Turn enforcement at the runtime level: plugins no longer need to
		// check this themselves, though they may keep the check for defense
		// in depth.
		if move.PlayerID != state.CurrentPlayerID {
			return MoveResult{}, ErrNotYourTurn
		}
		if err := game.ValidateMove(state, move); err != nil {
			return MoveResult{}, fmt.Errorf("%w: %s", ErrInvalidMove, err.Error())
		}
		if newState, err = game.ApplyMove(state, move); err != nil {
			return MoveResult{}, fmt.Errorf("ApplyMove: apply: %w", err)
		}
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: marshal payload: %w", err)
	}
	stateJSON, err := json.Marshal(newState)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: marshal state: %w", err)
	}

	moveNumber := session.MoveCount + 1
	// A bystander's withdrawal leaves the player on the move with the time
	// they had left.
	keepTurnClock := opts.withdraw && newState.CurrentPlayerID == state.CurrentPlayerID
	over, result := game.IsOver(newState)
	if over {
		result = normalizeTeamResult(game, session, newState, result, svc.log)
		result.EndedBy = string(store.EndedByNormal)
		if result.Status == engine.ResultDraw {
			result.EndedBy = string(store.EndedByDraw)
		}
		if opts.endedBy != "" {
			result.EndedBy = string(opts.endedBy)
		}
	}

	// Persist all DB writes atomically: move recording, state update,
	// and (if game over) session finish + game result. The room status is
	// updated after commit, see below.
	var outboxID uuid.UUID
	ended, final := over, result
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		ended, final = over, result
		// First, and conditional on the turn this move was validated against:
		// it takes the session row lock, so a move racing another move, a
		// timeout, a surrender or a finish loses here with a clean error
		// instead of a unique violation on moves(session_id, move_number).
		if err := tx.UpdateSessionState(ctx, sessionID, stateJSON, session.MoveCount); err != nil {
			return fmt.Errorf("update state: %w", err)
		}
		if _, err := tx.RecordMove(ctx, store.RecordMoveParams{
			SessionID:  sessionID,
			PlayerID:   playerID,
			Payload:    payloadJSON,
			StateAfter: stateJSON,
			MoveNumber: moveNumber,
		}); err != nil {
			return fmt.Errorf("record move: %w", err)
		}
		if !keepTurnClock {
			if err := tx.TouchLastMoveAt(ctx, sessionID); err != nil {
				return fmt.Errorf("touch last_move_at: %w", err)
			}
		}
		if opts.withdraw {
			if err := tx.RecordWithdrawal(ctx, sessionID, playerID, moveNumber); err != nil {
				return fmt.Errorf("record withdrawal: %w", err)
			}
			finish, err := svc.finishAfterWithdrawal(ctx, tx, session, humans, moveNumber, beforeStart, ended)
			if err != nil {
				return err
			}
			if finish.done {
				ended, final, outboxID = true, finish.result, finish.outboxID
				return nil
			}
		}

		if ended {
			id, err := finishInTx(ctx, tx, session, &final, moveNumber, opts.withdraw)
			if err != nil {
				return err
			}
			outboxID = id
		}
		return nil
	}); err != nil {
		if errors.Is(err, store.ErrSessionFinished) {
			return MoveResult{}, ErrGameOver
		}
		if errors.Is(err, store.ErrStaleMoveCount) {
			if opts.expectedMoveCount != nil {
				return MoveResult{}, errStaleTurn
			}
			return MoveResult{}, ErrMoveConflict
		}
		return MoveResult{}, fmt.Errorf("ApplyMove: %w", err)
	}
	over, result = ended, final

	// Outside the transaction, as in Surrender and ForceClose: a failed
	// statement aborts a Postgres transaction, and a stale room status must
	// not undo the move or the finish. The move is committed, so a client
	// that disconnected must not leave the room stale.
	if over {
		if err := svc.store.UpdateRoomStatus(context.WithoutCancel(ctx), session.RoomID, store.RoomStatusFinished); err != nil {
			svc.log.ErrorContext(ctx, "ApplyMove: finish room", "room_id", session.RoomID, "error", err)
		}
		svc.ReleaseRoomBots(session.RoomID)
	}

	// Reload session after commit to get updated state/move_count/finished_at.
	session, err = svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: reload session: %w", err)
	}

	if svc.timer != nil && !opts.fromTurnTimer && !beforeStart {
		svc.timer.Cancel(endedTurn)
	}
	// A withdrawal that ends the session during the ready check: the ready
	// timeout has nothing left to decide.
	if svc.timer != nil && over && beforeStart {
		svc.timer.CancelReady(sessionID)
	}

	if svc.events != nil && opts.timedOutPlayer != nil {
		svc.events.Append(ctx, sessionID, events.TypeTurnTimeout, opts.timedOutPlayer, map[string]any{
			"timed_out_player": opts.timedOutPlayer.String(),
			"penalty":          "engine_timeout",
		})
	}

	if over {
		svc.relayOutboxEvent(ctx, outboxID)

		if svc.events != nil {
			svc.appendMoveEvent(ctx, sessionID, playerID, moveNumber, payload, opts.withdraw)
			gameOver := map[string]any{
				"winner_id": result.WinnerID,
				"status":    result.Status,
				"ended_by":  result.EndedBy,
			}
			if result.Team != nil {
				gameOver["team"] = result.Team
			}
			if result.LoserID != nil {
				gameOver["loser_id"] = result.LoserID
			}
			svc.events.Append(ctx, sessionID, events.TypeGameOver, nil, gameOver)
			svc.events.Persist(ctx, sessionID)
		}

		return MoveResult{
			Session: session,
			State:   newState,
			IsOver:  true,
			Result:  &result,
		}, nil
	}

	if svc.events != nil {
		svc.appendMoveEvent(ctx, sessionID, playerID, moveNumber, payload, opts.withdraw)
	}

	// A paused session gets its timer back on resume, and before the ready
	// check completes there is no turn to time.
	switch {
	case svc.timer == nil || session.SuspendedAt != nil || beforeStart:
	case keepTurnClock && endedTurn.TurnTimeoutSecs != nil:
		left := time.Until(endedTurn.LastMoveAt.Add(time.Duration(*endedTurn.TurnTimeoutSecs) * time.Second))
		svc.timer.ScheduleIn(session, max(left, 0))
	default:
		svc.timer.Schedule(session)
	}

	return MoveResult{
		Session:     session,
		State:       newState,
		IsOver:      false,
		BeforeStart: beforeStart,
		Phase:       newPhaseStatus(game, newState, session.MoveCount),
	}, nil
}

// finishInTx finishes the session inside tx with result, which a move ended
// at moveNumber: the finish, the game result and game.session.finished in
// the outbox. It may rewrite result.EndedBy. withdraw is set when the move
// was a surrender applied through engine.Withdrawer.
func finishInTx(ctx context.Context, tx store.Store, session store.GameSession, result *engine.Result, moveNumber int, withdraw bool) (uuid.UUID, error) {
	if err := tx.FinishSession(ctx, session.ID); err != nil {
		return uuid.Nil, fmt.Errorf("finish session: %w", err)
	}
	players, err := tx.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("list room players: %w", err)
	}
	// Earlier surrenders, and this one when it ends the game.
	withdrawn, err := tx.ListWithdrawals(ctx, session.ID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("list withdrawals: %w", err)
	}
	// A withdrawal ends the session by forfeit only when it leaves
	// one player; one that ends it by the game's own rule (the
	// last round going to the remaining player) keeps that end.
	if withdraw && len(players)-len(withdrawn) <= 1 {
		result.EndedBy = string(store.EndedByForfeit)
	}
	resultParams := buildGameResultParams(session, *result, players)
	resultParams.EndedBy = store.EndedBy(result.EndedBy)
	markForfeits(resultParams.Players, withdrawn)
	gameResult, err := tx.CreateGameResult(ctx, resultParams)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create game result: %w", err)
	}
	// Publish for every mode. Subscribers filter on their own
	// concerns: rating-service skips non-ranked, achievements count all.
	finished := session
	finished.MoveCount = moveNumber
	return enqueueGameFinished(ctx, tx, finished, players, gameResult, resultParams.Players, withdrawn)
}

// humanPlayers returns the ids of the players who are not bots. A player
// whose row cannot be read counts as human, so a failed lookup never ends a
// session early.
func (svc *Service) humanPlayers(ctx context.Context, players []store.RoomPlayer) []uuid.UUID {
	humans := make([]uuid.UUID, 0, len(players))
	for _, p := range players {
		if !svc.isBot(ctx, p.PlayerID) {
			humans = append(humans, p.PlayerID)
		}
	}
	return humans
}

// onlyBotsLeft reports whether every human in humans has withdrawn from the
// session, so only bots play on. It reads the withdrawals inside tx, after
// the session row lock: two humans withdrawing at once are serialized
// there, and the second one sees the first.
func onlyBotsLeft(ctx context.Context, tx store.Store, sessionID uuid.UUID, humans []uuid.UUID) (bool, error) {
	withdrawn, err := tx.ListWithdrawals(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("list withdrawals: %w", err)
	}
	for _, h := range humans {
		if !slices.Contains(withdrawn, h) {
			return false, nil
		}
	}
	return true, nil
}

// botsOnlyResult is the result of a session whose last human withdrew: the
// game stops there, the bots still playing share the result as a draw, and
// every withdrawn player keeps the forfeit (markForfeits).
func botsOnlyResult() engine.Result {
	return engine.Result{Status: engine.ResultDraw, EndedBy: string(store.EndedByForfeit)}
}

// withdrawalFinish is how finishAfterWithdrawal finished a session; done is
// false when it left the session to the caller.
type withdrawalFinish struct {
	done     bool
	result   engine.Result
	outboxID uuid.UUID
}

// finishAfterWithdrawal decides, inside tx and after the withdrawal at
// moveNumber was recorded, whether the withdrawal ends the session in a way
// the game's own end (over, from IsOver) does not cover:
//
//   - before the ready check completed (beforeStart) the game never
//     started: a withdrawal that ends the game or leaves only bots ends the
//     session as the ready timeout would have (ended_by ready_timeout, never
//     rated, a no-show for a ranked leaver in match-service), whatever
//     IsOver says;
//   - after it, a withdrawal that leaves only bots ends the game by forfeit
//     (botsOnlyResult); an end by the game's own rule is the caller's.
func (svc *Service) finishAfterWithdrawal(ctx context.Context, tx store.Store, session store.GameSession, humans []uuid.UUID, moveNumber int, beforeStart, over bool) (withdrawalFinish, error) {
	if over && !beforeStart {
		return withdrawalFinish{}, nil
	}
	botsOnly, err := onlyBotsLeft(ctx, tx, session.ID, humans)
	if err != nil {
		return withdrawalFinish{}, err
	}
	switch {
	case beforeStart && (over || botsOnly):
		res, id, err := svc.finishBeforeStartInTx(ctx, tx, session, moveNumber)
		return withdrawalFinish{done: true, result: res, outboxID: id}, err
	case botsOnly:
		res := botsOnlyResult()
		id, err := finishInTx(ctx, tx, session, &res, moveNumber, true)
		return withdrawalFinish{done: true, result: res, outboxID: id}, err
	}
	return withdrawalFinish{}, nil
}

// finishBeforeStartInTx ends, inside tx, a session a withdrawal ended before
// the ready check completed, scored like a ready timeout.
func (svc *Service) finishBeforeStartInTx(ctx context.Context, tx store.Store, session store.GameSession, moveNumber int) (engine.Result, uuid.UUID, error) {
	if err := tx.FinishSession(ctx, session.ID); err != nil {
		return engine.Result{}, uuid.Nil, fmt.Errorf("finish session: %w", err)
	}
	players, err := tx.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return engine.Result{}, uuid.Nil, fmt.Errorf("list room players: %w", err)
	}
	fresh, err := tx.GetGameSession(ctx, session.ID)
	if err != nil {
		return engine.Result{}, uuid.Nil, fmt.Errorf("reload session: %w", err)
	}
	finished := session
	finished.MoveCount = moveNumber
	out, id, err := recordReadyTimeoutInTx(ctx, tx, svc.registry, finished, players, fresh.ReadyPlayers)
	if err != nil {
		return engine.Result{}, uuid.Nil, err
	}
	res := engine.Result{Status: engine.ResultWin, EndedBy: string(store.EndedByReadyTimeout), Team: out.team}
	switch {
	case out.team != nil:
		res.Status = engine.ResultCooperative
	case out.isDraw:
		res.Status = engine.ResultDraw
	}
	if out.winnerID != nil {
		w := engine.PlayerID(out.winnerID.String())
		res.WinnerID = &w
	}
	return res, id, nil
}

// FilterState applies the game's StateFilter (if any) to produce a view of the
// state safe to send to the given player. Games without StateFilter return the
// state unchanged, and an unknown game returns no data. The deal secret
// (dealrand.StateKey) is removed in every case. This should be called before
// writing state to HTTP responses.
func (svc *Service) FilterState(gameID string, state engine.GameState, playerID uuid.UUID) engine.GameState {
	game, err := svc.registry.Get(gameID)
	if err != nil {
		return engine.GameState{CurrentPlayerID: state.CurrentPlayerID}
	}
	sf, ok := game.(engine.StateFilter)
	if !ok {
		return dealrand.Strip(state)
	}
	return dealrand.Strip(sf.FilterState(state, engine.PlayerID(playerID.String())))
}

// FilterMovePayload applies the game's MovePayloadFilter (if any) to a move
// payload for the given viewer. Games without one return the payload unchanged.
func (svc *Service) FilterMovePayload(gameID string, payload map[string]any, mover, viewer uuid.UUID) map[string]any {
	game, err := svc.registry.Get(gameID)
	if err != nil {
		return payload
	}
	pf, ok := game.(engine.MovePayloadFilter)
	if !ok {
		return payload
	}
	return pf.FilterMovePayload(payload, engine.PlayerID(mover.String()), engine.PlayerID(viewer.String()))
}

// finishedRedactor returns the game's FinishedRedactor, or nil when the game
// is unknown or keeps no secrets after the game ends.
func (svc *Service) finishedRedactor(gameID string) engine.FinishedRedactor {
	game, err := svc.registry.Get(gameID)
	if err != nil {
		return nil
	}
	fr, _ := game.(engine.FinishedRedactor)
	return fr
}

// RedactFinishedState applies the game's FinishedRedactor (if any) to a state
// served from a finished session and removes the deal secret
// (dealrand.StateKey). Games without one otherwise return state unchanged.
func (svc *Service) RedactFinishedState(gameID string, state engine.GameState) engine.GameState {
	fr := svc.finishedRedactor(gameID)
	if fr == nil {
		return dealrand.Strip(state)
	}
	return dealrand.Strip(fr.RedactFinishedState(state))
}

// RedactFinishedMovePayload applies the game's FinishedRedactor (if any) to a
// move payload served from a finished session. Games without one return
// payload unchanged.
func (svc *Service) RedactFinishedMovePayload(gameID string, payload map[string]any) map[string]any {
	fr := svc.finishedRedactor(gameID)
	if fr == nil {
		return payload
	}
	return fr.RedactFinishedMovePayload(payload)
}

// GetSessionAndState returns the session, its deserialized state, and optionally
// the game result if the session is finished.
func (svc *Service) GetSessionAndState(ctx context.Context, sessionID uuid.UUID) (store.GameSession, engine.GameState, *store.GameResult, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return store.GameSession{}, engine.GameState{}, nil, ErrSessionNotFound
	}

	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		return store.GameSession{}, engine.GameState{}, nil, fmt.Errorf("GetSessionAndState: %w", err)
	}

	var result *store.GameResult
	if session.FinishedAt != nil {
		r, err := svc.store.GetGameResult(ctx, sessionID)
		if err == nil {
			result = &r
		}
	}

	return session, state, result, nil
}

// GetStateAt returns the game state after a specific move number
// by replaying all moves from the beginning up to moveNumber.
func (svc *Service) GetStateAt(ctx context.Context, sessionID uuid.UUID, moveNumber int) (engine.GameState, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return engine.GameState{}, fmt.Errorf("GetStateAt: %w", err)
	}

	eng, err := svc.registry.Get(session.GameID)
	if err != nil {
		return engine.GameState{}, fmt.Errorf("GetStateAt: game not found: %w", err)
	}

	roomPlayers, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return engine.GameState{}, fmt.Errorf("GetStateAt: list room players: %w", err)
	}
	players := make([]engine.Player, len(roomPlayers))
	for i, rp := range roomPlayers {
		players[i] = engine.Player{ID: engine.PlayerID(rp.PlayerID.String())}
	}

	state, err := eng.Init(players)
	if err != nil {
		return engine.GameState{}, fmt.Errorf("GetStateAt: init: %w", err)
	}

	moves, err := svc.store.ListSessionMoves(ctx, sessionID, 200, 0)
	if err != nil {
		return engine.GameState{}, fmt.Errorf("GetStateAt: list moves: %w", err)
	}

	for _, m := range moves {
		if m.MoveNumber > moveNumber {
			break
		}
		var p map[string]any
		if err := json.Unmarshal(m.Payload, &p); err != nil {
			return engine.GameState{}, fmt.Errorf("GetStateAt: unmarshal move %d: %w", m.MoveNumber, err)
		}
		if w, ok := eng.(engine.Withdrawer); ok && isWithdrawPayload(p) {
			state, err = w.Withdraw(state, engine.PlayerID(m.PlayerID.String()))
		} else {
			state, err = eng.ApplyMove(state, engine.Move{
				PlayerID: engine.PlayerID(m.PlayerID.String()),
				Payload:  p,
			})
		}
		if err != nil {
			return engine.GameState{}, fmt.Errorf("GetStateAt: apply move %d: %w", m.MoveNumber, err)
		}
	}

	return state, nil
}

// ErrNotParticipant is returned when the player is not part of the session.
var ErrNotParticipant = errors.New("player is not a participant in this session")

// withdrawPayloadKey marks the move a surrender is recorded as when the game
// goes on without the player. Player moves may not carry it, so a recorded
// move is a withdrawal exactly when it has it.
const withdrawPayloadKey = "surrender"

// withdrawAttempts bounds the retries of a surrender that lost the session
// row to a concurrent move: a surrender is never refused for that.
const withdrawAttempts = 3

func isWithdrawPayload(p map[string]any) bool {
	v, ok := p[withdrawPayloadKey].(bool)
	return ok && v
}

// Surrender forfeits the session on behalf of playerID. In a competitive
// game that implements engine.Withdrawer (every one of three or more
// players) the player leaves and the others play on: see withdraw.
// Otherwise the session ends now: the opponent wins, or for a cooperative
// game or a solo session the team is defeated. A solo session never
// withdraws, whatever the game implements.
func (svc *Service) Surrender(ctx context.Context, sessionID, playerID uuid.UUID) (MoveResult, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, ErrSessionNotFound
	}
	if session.FinishedAt != nil {
		return MoveResult{}, ErrGameOver
	}
	// Surrender is allowed even when the session is paused — a player should
	// always be able to forfeit and leave.

	players, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return MoveResult{}, fmt.Errorf("Surrender: list players: %w", err)
	}

	var opponentID *uuid.UUID
	callerFound := false
	for _, p := range players {
		if p.PlayerID == playerID {
			callerFound = true
		} else {
			id := p.PlayerID
			opponentID = &id
		}
	}
	if !callerFound {
		return MoveResult{}, ErrNotParticipant
	}

	if game, err := svc.registry.Get(session.GameID); err == nil && !session.Solo {
		if _, ok := game.(engine.Withdrawer); ok && !engine.IsCooperative(game) {
			return svc.withdraw(ctx, sessionID, playerID)
		}
	}

	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		return MoveResult{}, fmt.Errorf("Surrender: deserialize state: %w", err)
	}

	// A cooperative team has no opponent to hand the win to: one player
	// leaving abandons the session for everyone, as a team defeat. A solo
	// run is abandoned the same way.
	var team *engine.TeamResult
	if game, err := svc.registry.Get(session.GameID); err == nil {
		if session.Solo {
			t := soloAbandonedResult(game, state)
			team = &t
			opponentID = nil
		} else if cg, ok := game.(engine.CooperativeGame); ok {
			t := cg.AbandonedResult(state)
			team = &t
			opponentID = nil
		}
	}

	resultPlayers := make([]store.GameResultPlayer, len(players))
	for i, p := range players {
		outcome := store.OutcomeLoss
		switch {
		case team != nil && p.PlayerID == playerID:
			outcome = store.OutcomeForgeit
		case team != nil:
			outcome = store.OutcomeCooperative
		case opponentID != nil && p.PlayerID == *opponentID:
			outcome = store.OutcomeWin
		case p.PlayerID == playerID:
			outcome = store.OutcomeForgeit
		}
		resultPlayers[i] = store.GameResultPlayer{
			PlayerID: p.PlayerID,
			Seat:     p.Seat,
			Outcome:  outcome,
		}
	}

	// Finish and result commit together, so the session is never finished
	// without a result and a concurrent finish path cannot add a second one.
	var outboxID uuid.UUID
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		if err := tx.FinishSession(ctx, sessionID); err != nil {
			return fmt.Errorf("finish session: %w", err)
		}
		gameResult, err := tx.CreateGameResult(ctx, store.CreateGameResultParams{
			SessionID: session.ID,
			GameID:    session.GameID,
			WinnerID:  opponentID,
			IsDraw:    false,
			EndedBy:   store.EndedByForfeit,
			Players:   resultPlayers,
			Team:      storeTeam(team),
		})
		if err != nil {
			return fmt.Errorf("create game result: %w", err)
		}
		// See ApplyMove: publish for every mode and let consumers filter.
		outboxID, err = enqueueGameFinished(ctx, tx, session, players, gameResult, resultPlayers, []uuid.UUID{playerID})
		return err
	}); err != nil {
		if errors.Is(err, store.ErrSessionFinished) {
			return MoveResult{}, ErrGameOver
		}
		return MoveResult{}, fmt.Errorf("Surrender: %w", err)
	}
	session.FinishedAt = timePtr(time.Now())

	// Outside the transaction: a failed statement aborts a Postgres
	// transaction, and a stale room status must not undo the finish.
	if err := svc.store.UpdateRoomStatus(context.WithoutCancel(ctx), session.RoomID, store.RoomStatusFinished); err != nil {
		svc.log.ErrorContext(ctx, "Surrender: finish room", "room_id", session.RoomID, "error", err)
	}
	svc.ReleaseRoomBots(session.RoomID)

	if svc.timer != nil {
		svc.timer.Cancel(session)
	}

	svc.relayOutboxEvent(ctx, outboxID)

	if svc.events != nil {
		svc.events.Append(ctx, sessionID, events.TypePlayerSurrendered, &playerID, map[string]any{
			"player_id":   playerID.String(),
			"opponent_id": opponentID,
		})
		gameOver := map[string]any{
			"winner_id": opponentID,
			"status":    store.OutcomeWin,
			"ended_by":  store.EndedByForfeit,
		}
		if team != nil {
			gameOver["status"] = engine.ResultCooperative
			gameOver["team"] = team
		}
		svc.events.Append(ctx, sessionID, events.TypeGameOver, nil, gameOver)
		svc.events.Persist(ctx, sessionID)
	}

	if team != nil {
		return MoveResult{
			Session: session,
			State:   state,
			IsOver:  true,
			Result: &engine.Result{
				Status:  engine.ResultCooperative,
				EndedBy: string(store.EndedByForfeit),
				Team:    team,
			},
		}, nil
	}

	var winnerEngineID *engine.PlayerID
	if opponentID != nil {
		id := engine.PlayerID(opponentID.String())
		winnerEngineID = &id
	}

	return MoveResult{
		Session: session,
		State:   state,
		IsOver:  true,
		Result: &engine.Result{
			Status:   engine.ResultWin,
			WinnerID: winnerEngineID,
			EndedBy:  string(store.EndedByForfeit),
		},
	}, nil
}

// withdraw applies a surrender as a recorded move through
// engine.Withdrawer: the player leaves the game, the others play on, and the
// game ends by its own rule. The session finishes now only when the
// withdrawal ends the game (ended_by forfeit). The player is recorded as
// withdrawn, so they no longer see the session as active and the final
// result places them below everyone still playing.
func (svc *Service) withdraw(ctx context.Context, sessionID, playerID uuid.UUID) (MoveResult, error) {
	for attempt := 1; ; attempt++ {
		// Checked on every attempt: a concurrent surrender by the same
		// player (a double click) may be the move this one lost to.
		withdrawn, err := svc.store.ListWithdrawals(ctx, sessionID)
		if err != nil {
			return MoveResult{}, fmt.Errorf("Surrender: list withdrawals: %w", err)
		}
		if slices.Contains(withdrawn, playerID) {
			return MoveResult{}, ErrNotParticipant
		}
		res, err := svc.applyMove(ctx, sessionID, playerID, map[string]any{withdrawPayloadKey: true}, applyOpts{withdraw: true})
		if errors.Is(err, ErrMoveConflict) && attempt < withdrawAttempts {
			continue
		}
		return res, err
	}
}

// appendMoveEvent records the session event for an applied move, or for a
// surrender applied as a withdrawal.
func (svc *Service) appendMoveEvent(ctx context.Context, sessionID, playerID uuid.UUID, moveNumber int, payload map[string]any, withdraw bool) {
	if withdraw {
		svc.events.Append(ctx, sessionID, events.TypePlayerSurrendered, &playerID, map[string]any{
			"player_id":   playerID.String(),
			"move_number": moveNumber,
		})
		return
	}
	svc.events.Append(ctx, sessionID, events.TypeMoveApplied, &playerID, map[string]any{
		"move_number": moveNumber,
		"payload":     payload,
	})
}

// ErrForceCloseNotApplied wraps a ForceClose failure that happened before any
// write (loading the room's players, building the audit task): nothing
// changed, so the caller may treat the attempt as not made.
var ErrForceCloseNotApplied = errors.New("force close not applied")

// ForceCloseParams identifies who force-closes a session and why.
type ForceCloseParams struct {
	ActorID uuid.UUID
	Reason  string
}

// ForceClose ends an unfinished session as an administrative abort.
// Manager-only; callers gate access and validate the reason. The session is
// finished with a game_results row (ended_by admin, every player aborted,
// no winner), and game.session.finished and the audit:record task (actor,
// reason) go through the outboxes in the same transaction, so the close is
// never committed without its audit row on the way: rating-service and user-service skip it as aborted, and
// match-service clears its in-session guard. The room is finished like on
// any other end, so its players can create or join another room. Returns
// ErrGameOver when the session already finished.
func (svc *Service) ForceClose(ctx context.Context, sessionID uuid.UUID, p ForceCloseParams) (store.GameSession, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return store.GameSession{}, ErrSessionNotFound
	}
	if session.FinishedAt != nil {
		return store.GameSession{}, ErrGameOver
	}
	players, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return store.GameSession{}, fmt.Errorf("ForceClose: list players: %w: %w", ErrForceCloseNotApplied, err)
	}
	resultPlayers := make([]store.GameResultPlayer, len(players))
	for i, rp := range players {
		resultPlayers[i] = store.GameResultPlayer{PlayerID: rp.PlayerID, Seat: rp.Seat, Outcome: store.OutcomeAborted}
	}
	auditTask, err := audit.NewTask(audit.Entry{
		Service:    store.TaskProducer,
		ActorID:    p.ActorID,
		Action:     audit.ActionSessionForceClosed,
		TargetType: "session",
		TargetID:   session.ID.String(),
		Reason:     p.Reason,
		Details: map[string]any{
			// Also in details for one release: a user-service that predates
			// the reason field would drop it.
			"reason":  p.Reason,
			"room_id": session.RoomID.String(),
			"game_id": session.GameID,
			"mode":    string(session.Mode),
		},
	})
	if err != nil {
		return store.GameSession{}, fmt.Errorf("ForceClose: %w: %w", ErrForceCloseNotApplied, err)
	}

	var outboxID uuid.UUID
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		if err := tx.ForceCloseSession(ctx, sessionID); err != nil {
			return err
		}
		result, err := tx.CreateGameResult(ctx, store.CreateGameResultParams{
			SessionID: session.ID,
			GameID:    session.GameID,
			EndedBy:   store.EndedByAdmin,
			Players:   resultPlayers,
		})
		if err != nil {
			return fmt.Errorf("create game result: %w", err)
		}
		withdrawn, err := tx.ListWithdrawals(ctx, sessionID)
		if err != nil {
			return fmt.Errorf("list withdrawals: %w", err)
		}
		outboxID, err = enqueueGameFinished(ctx, tx, session, players, result, resultPlayers, withdrawn)
		if err != nil {
			return err
		}
		return tx.InsertOutboxTask(ctx, auditTask)
	}); err != nil {
		if errors.Is(err, store.ErrSessionFinished) {
			return store.GameSession{}, ErrGameOver
		}
		return store.GameSession{}, fmt.Errorf("ForceClose: %w", err)
	}
	session.FinishedAt = timePtr(time.Now())

	// Outside the transaction: a failed statement aborts a Postgres
	// transaction, and a stale room status must not undo the finish.
	if err := svc.store.UpdateRoomStatus(context.WithoutCancel(ctx), session.RoomID, store.RoomStatusFinished); err != nil {
		svc.log.ErrorContext(ctx, "ForceClose: finish room", "room_id", session.RoomID, "error", err)
	}
	svc.ReleaseRoomBots(session.RoomID)
	if svc.timer != nil {
		svc.timer.Cancel(session)
		svc.timer.CancelReady(sessionID)
	}
	svc.relayOutboxEvent(ctx, outboxID)
	svc.tasks.Relay(ctx, auditTask.EventID)
	if svc.events != nil {
		// The replay shows that an admin closed the game, not which one:
		// the actor and the reason go to the audit trail only.
		svc.events.Append(ctx, sessionID, events.TypeGameOver, nil, map[string]any{
			"winner_id": nil,
			"status":    store.OutcomeAborted,
			"ended_by":  store.EndedByAdmin,
		})
		svc.events.Persist(ctx, sessionID)
	}
	return session, nil
}

// LoadState replaces the persisted GameState of an active session with the
// provided raw bytes. Dev-only — callers gate access (e.g. behind
// ALLOW_DEBUG_SCENARIOS). The state is parsed once to validate it is
// syntactically a GameState; field-level semantics (per-game schema) are
// trusted to the caller. Active turn timers are cancelled so the loaded
// state's current player has a fresh turn window.
func (svc *Service) LoadState(ctx context.Context, sessionID uuid.UUID, rawState []byte) (MoveResult, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, ErrSessionNotFound
	}
	if session.FinishedAt != nil {
		return MoveResult{}, ErrGameOver
	}

	var state engine.GameState
	if err := json.Unmarshal(rawState, &state); err != nil {
		return MoveResult{}, fmt.Errorf("LoadState: parse state: %w", err)
	}

	if svc.timer != nil {
		svc.timer.Cancel(session)
	}

	if err := svc.store.UpdateSessionState(ctx, sessionID, rawState, session.MoveCount); err != nil {
		if errors.Is(err, store.ErrStaleMoveCount) {
			return MoveResult{}, ErrMoveConflict
		}
		if errors.Is(err, store.ErrSessionFinished) {
			return MoveResult{}, ErrGameOver
		}
		return MoveResult{}, fmt.Errorf("LoadState: persist state: %w", err)
	}
	// UpdateSessionState bumps move_count; reload so the new timer is armed
	// for the turn the session is actually on.
	session, err = svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, fmt.Errorf("LoadState: reload session: %w", err)
	}

	if svc.timer != nil {
		svc.timer.Schedule(session)
	}

	result := MoveResult{
		Session: session,
		State:   state,
		IsOver:  false,
	}
	if game, err := svc.registry.Get(session.GameID); err == nil {
		result.Phase = newPhaseStatus(game, state, session.MoveCount)
	}
	return result, nil
}

func (svc *Service) OnAllReady(ctx context.Context, session store.GameSession, hub *ws.Hub) {
	// The first turn starts now, not when the session row was created.
	// ReschedulePending computes the time left from last_move_at.
	if err := svc.store.TouchLastMoveAt(ctx, session.ID); err != nil {
		svc.log.ErrorContext(ctx, "OnAllReady: touch last_move_at", "session_id", session.ID, "error", err)
	}
	if svc.timer != nil {
		svc.timer.CancelReady(session.ID)
		svc.timer.Schedule(session)
	}
	// ready_players is deliberately not cleared here. A ready timeout that is
	// already running when the game starts re-reads it under the session row
	// lock; an emptied set would read as "nobody showed up" and end the
	// started game as a ready_timeout draw.
	if hub != nil {
		hub.Broadcast(ctx, session.RoomID, ws.Event{
			Type:    ws.EventGameReady,
			Payload: map[string]any{"session_id": session.ID},
		})
	}

	// If the first player to move is a bot, fire now — NOT from handleStartGame.
	// Firing earlier would execute the bot's move during the ready phase, when
	// the frontend is still on the ready screen and ignores move events; the
	// human would then see a stale "bot's turn" board and time out on what
	// the server already records as their own turn.
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		svc.log.ErrorContext(ctx, "OnAllReady: unmarshal state", "session_id", session.ID, "error", err)
		return
	}
	svc.fireBots(ctx, hub, session, state)
}

// ErrNotFinished is returned when a rematch is requested on a session that is
// still active, or whose finish is committed but whose room has not been
// marked finished yet. Both clear on their own, so the vote can be retried.
var ErrNotFinished = errors.New("game is not finished yet")

// ErrRematchClosed is returned when a rematch vote arrives after the room
// moved on: a rematch already started a new session.
var ErrRematchClosed = errors.New("rematch already decided")

// ErrRematchNotAllowedRanked is returned when a player tries to rematch a
// finished ranked session. Ranked matches must go back through matchmaking so
// MMR pairs are recomputed — a same-room rematch would bypass seeding.
var ErrRematchNotAllowedRanked = errors.New("rematch not allowed in ranked matches")

// VoteRematch registers a rematch vote for playerID on the given session.
// Returns the session's Mode alongside the vote state so the caller can start
// the next session in the same mode — protects against silent ranked→casual
// downgrades if the ranked guard is ever relaxed.
func (svc *Service) VoteRematch(ctx context.Context, sessionID, playerID uuid.UUID) ([]store.RematchVote, int, uuid.UUID, bool, store.SessionMode, error) {
	v, err := svc.CastRematchVote(ctx, sessionID, playerID)
	return v.Votes, v.TotalPlayers, v.RoomID, v.Claimed, v.Mode, err
}

// RematchVote is the state of a session's rematch after one vote.
type RematchVote struct {
	Votes        []store.RematchVote
	TotalPlayers int
	RoomID       uuid.UUID
	// Claimed is set for the vote that completed the set and won the claim:
	// the room is waiting again and the caller starts the rematch.
	Claimed bool
	// Mode is the finished session's mode, for the next session.
	Mode store.SessionMode
	// NewOwnerID is set when the claim freed the seat of an owner who
	// withdrew and handed the room to another player.
	NewOwnerID *uuid.UUID
}

// CastRematchVote registers a rematch vote for playerID like VoteRematch,
// and also reports the room's new owner when the claim changed it.
func (svc *Service) CastRematchVote(ctx context.Context, sessionID, playerID uuid.UUID) (RematchVote, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return RematchVote{}, ErrSessionNotFound
	}
	refused := RematchVote{Mode: session.Mode}
	if session.FinishedAt == nil {
		return refused, ErrNotFinished
	}
	if session.Mode == store.SessionModeRanked {
		return refused, ErrRematchNotAllowedRanked
	}

	seated, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return refused, fmt.Errorf("VoteRematch: list players: %w", err)
	}
	// A player who withdrew from this session left the table: they take no
	// part in the rematch, and the claim below frees their seat.
	withdrawn, err := svc.store.ListWithdrawals(ctx, sessionID)
	if err != nil {
		return refused, fmt.Errorf("VoteRematch: list withdrawals: %w", err)
	}
	players := make([]store.RoomPlayer, 0, len(seated))
	for _, p := range seated {
		if !slices.Contains(withdrawn, p.PlayerID) {
			players = append(players, p)
		}
	}

	callerFound := false
	for _, p := range players {
		if p.PlayerID == playerID {
			callerFound = true
			break
		}
	}
	if !callerFound {
		return refused, ErrNotParticipant
	}
	if err := svc.rematchOpen(ctx, session); err != nil {
		return refused, err
	}

	if err := svc.store.UpsertRematchVote(ctx, sessionID, playerID); err != nil {
		return refused, fmt.Errorf("VoteRematch: upsert vote: %w", err)
	}

	for _, p := range players {
		if svc.isBot(ctx, p.PlayerID) {
			_ = svc.store.UpsertRematchVote(ctx, sessionID, p.PlayerID)
		}
	}

	if svc.events != nil {
		svc.events.Append(ctx, sessionID, events.TypeRematchVoted, &playerID, map[string]any{
			"player_id": playerID.String(),
		})
	}

	votes, err := svc.store.ListRematchVotes(ctx, sessionID)
	if err != nil {
		return refused, fmt.Errorf("VoteRematch: list votes: %w", err)
	}
	votes = seatedVotes(votes, players)
	out := RematchVote{Votes: votes, TotalPlayers: len(players), RoomID: session.RoomID, Mode: session.Mode}

	if len(votes) < len(players) {
		return out, nil
	}

	// Two votes that land together can both count every vote. Deleting them
	// is the claim: only the call that removed rows resets the room and
	// starts the rematch; the other answers like a normal vote.
	removed, err := svc.store.DeleteRematchVotes(ctx, sessionID)
	if err != nil {
		return refused, fmt.Errorf("VoteRematch: delete votes: %w", err)
	}
	if removed == 0 {
		return out, nil
	}

	if svc.timer != nil {
		svc.timer.Cancel(session)
	}

	newOwner, err := svc.reopenForRematch(ctx, session, players, len(withdrawn) > 0)
	if err != nil {
		return refused, fmt.Errorf("VoteRematch: %w", err)
	}
	out.Claimed = true
	out.NewOwnerID = newOwner
	return out, nil
}

// reopenForRematch puts the room of a finished session back to waiting for
// its rematch. When players withdrew from the session, their seats are
// freed first, in the same transaction, so the room never waits with a
// player who left it (and may sit in another room by now); if the owner was
// one of them, the first remaining human by seat becomes the owner, and is
// returned. remaining are the players still seated who did not withdraw.
func (svc *Service) reopenForRematch(ctx context.Context, session store.GameSession, remaining []store.RoomPlayer, anyWithdrawn bool) (*uuid.UUID, error) {
	if !anyWithdrawn {
		if err := svc.store.UpdateRoomStatus(ctx, session.RoomID, store.RoomStatusWaiting); err != nil {
			return nil, fmt.Errorf("reset room status: %w", err)
		}
		return nil, nil
	}
	room, err := svc.store.GetRoom(ctx, session.RoomID)
	if err != nil {
		return nil, fmt.Errorf("get room: %w", err)
	}
	var heir *uuid.UUID
	for _, p := range remaining {
		if !svc.isBot(ctx, p.PlayerID) {
			id := p.PlayerID
			heir = &id
			break
		}
	}
	var newOwner *uuid.UUID
	err = svc.store.WithTx(ctx, func(tx store.Store) error {
		newOwner = nil
		freed, err := tx.RemoveWithdrawnSeats(ctx, session.RoomID, session.ID)
		if err != nil {
			return err
		}
		if slices.Contains(freed, room.OwnerID) && heir != nil {
			if err := tx.UpdateRoomOwner(ctx, session.RoomID, *heir); err != nil {
				return err
			}
			newOwner = heir
		}
		if err := tx.UpdateRoomStatus(ctx, session.RoomID, store.RoomStatusWaiting); err != nil {
			return fmt.Errorf("reset room status: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return newOwner, nil
}

// seatedVotes keeps the votes of players still seated in the room. The claim
// starts the next game with no owner check, so a vote left by a player who
// has since left (or one that landed after an earlier claim) must not stand
// in for a seated player's.
func seatedVotes(votes []store.RematchVote, players []store.RoomPlayer) []store.RematchVote {
	seated := make(map[uuid.UUID]bool, len(players))
	for _, p := range players {
		seated[p.PlayerID] = true
	}
	kept := make([]store.RematchVote, 0, len(votes))
	for _, v := range votes {
		if seated[v.PlayerID] {
			kept = append(kept, v)
		}
	}
	return kept
}

// rematchFinishGrace bounds how long after finished_at a room still in
// progress counts as finishing. Past it, the room status update was lost (a
// logged failure or a crash between the commit and the update) and the vote
// goes through, so the rematch resets the stranded room as it always did.
const rematchFinishGrace = 5 * time.Second

// rematchOpen reports whether the room of a finished session can take a
// rematch vote. The finish commits before the room is marked finished (see
// ApplyMove), so a vote in between sees the room still in progress: it gets
// ErrNotFinished to retry, because resetting the room to waiting now would
// be overwritten by the pending finished status and strand the room. A room
// in progress with another active session already started its rematch.
func (svc *Service) rematchOpen(ctx context.Context, session store.GameSession) error {
	room, err := svc.store.GetRoom(ctx, session.RoomID)
	if err != nil {
		return fmt.Errorf("VoteRematch: get room: %w", err)
	}
	if room.Status != store.RoomStatusInProgress {
		return nil
	}
	if active, err := svc.store.GetActiveSessionByRoom(ctx, session.RoomID); err == nil && active.ID != session.ID {
		return ErrRematchClosed
	}
	if session.FinishedAt != nil && time.Since(*session.FinishedAt) > rematchFinishGrace {
		return nil
	}
	return ErrNotFinished
}

// --- Rating ------------------------------------------------------------------

const streamGameSessionFinished = sharedEvents.StreamGameSessionFinished

// outboxPublishTimeout bounds the post-commit publish of one outbox event.
const outboxPublishTimeout = 5 * time.Second

// gameFinishedEvent builds the game.session.finished payload consumed by the
// rating-service and user-service consumer groups.
//
// resultPlayers are the persisted per-player outcomes. A cooperative result
// publishes them as they are ("cooperative", or "forfeit" for a player who
// surrendered); a competitive one derives each outcome with outcomeFor.
func gameFinishedEvent(session store.GameSession, players []store.RoomPlayer, result store.GameResult, resultPlayers []store.GameResultPlayer, surrendered []uuid.UUID) sharedEvents.GameSessionFinished {
	persisted := make(map[uuid.UUID]store.Outcome, len(resultPlayers))
	for _, rp := range resultPlayers {
		persisted[rp.PlayerID] = rp.Outcome
	}
	sessionPlayers := make([]sharedEvents.SessionPlayer, len(players))
	for i, rp := range players {
		outcome := outcomeFor(rp.PlayerID, result)
		// A result with one loser and no single winner stores no winner id:
		// the persisted outcome is the only record of who won.
		if persisted[rp.PlayerID] == store.OutcomeWin {
			outcome = string(store.OutcomeWin)
		}
		if slices.Contains(surrendered, rp.PlayerID) {
			outcome = string(store.OutcomeForgeit)
		}
		if result.EndedBy == store.EndedByAdmin {
			outcome = string(store.OutcomeAborted)
		}
		if result.Team != nil {
			outcome = string(store.OutcomeCooperative)
			if o, ok := persisted[rp.PlayerID]; ok {
				outcome = string(o)
			}
		}
		sessionPlayers[i] = sharedEvents.SessionPlayer{
			PlayerID: rp.PlayerID.String(),
			Seat:     rp.Seat,
			Outcome:  outcome,
		}
	}
	var surrenderedIDs []string
	for _, id := range surrendered {
		surrenderedIDs = append(surrenderedIDs, id.String())
	}
	// Aborted and cooperative sessions have no placement.
	if result.Team == nil && result.EndedBy != store.EndedByAdmin && result.EndedBy != store.EndedByReadyTimeout {
		rankPlayers(sessionPlayers, surrenderedIDs)
	}
	var team *sharedEvents.TeamResult
	if result.Team != nil {
		team = &sharedEvents.TeamResult{
			Outcome:  result.Team.Outcome,
			Score:    result.Team.Score,
			MaxScore: result.Team.MaxScore,
		}
	}
	return sharedEvents.GameSessionFinished{
		Meta: sharedEvents.Meta{
			EventID:    uuid.NewString(),
			OccurredAt: time.Now().UTC(),
			Version:    1,
		},
		SessionID:    session.ID.String(),
		ResultID:     result.ID.String(),
		RoomID:       session.RoomID.String(),
		GameID:       session.GameID,
		Mode:         string(session.Mode),
		EndedBy:      string(result.EndedBy),
		WinnerID:     winnerIDStr(result.WinnerID),
		IsDraw:       result.IsDraw,
		DurationSecs: durationSecs(result.DurationSecs),
		MoveCount:    session.MoveCount,
		Players:      sessionPlayers,
		Cooperative:  team != nil,
		Team:         team,
		Solo:         session.Solo,

		SurrenderedPlayerIDs: surrenderedIDs,
	}
}

// enqueueGameFinished writes game.session.finished to the transactional
// outbox. tx must be the transaction that finishes the session, so the event
// exists if and only if the finish commits.
func enqueueGameFinished(ctx context.Context, tx store.Store, session store.GameSession, players []store.RoomPlayer, result store.GameResult, resultPlayers []store.GameResultPlayer, surrendered []uuid.UUID) (uuid.UUID, error) {
	evt := gameFinishedEvent(session, players, result, resultPlayers, surrendered)
	payload, err := json.Marshal(evt)
	if err != nil {
		return uuid.Nil, fmt.Errorf("marshal game.session.finished: %w", err)
	}
	id := uuid.MustParse(evt.EventID)
	if err := tx.InsertOutboxEvent(ctx, store.OutboxEvent{
		EventID: id,
		Stream:  streamGameSessionFinished,
		Payload: payload,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("enqueue game.session.finished: %w", err)
	}
	return id, nil
}

// relayOutboxEvent publishes one committed outbox event right away so the
// common case has no relay latency. On failure the event stays pending and
// RunOutboxRelay retries it; errors are logged, never returned, because the
// match itself is already committed.
func (svc *Service) relayOutboxEvent(ctx context.Context, id uuid.UUID) {
	// Tests construct Service without a Redis client: nothing to publish.
	if svc.producer == nil {
		return
	}
	// The caller's request may be cancelled already; the publish still runs,
	// bounded so a hung broker cannot stall the caller.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), outboxPublishTimeout)
	defer cancel()
	if _, err := svc.store.RelayOutbox(ctx, store.OutboxFilter{EventID: &id}, svc.outboxPublisher(ctx)); err != nil {
		svc.log.ErrorContext(ctx, "outbox: relay event", "event_id", id, "error", err)
	}
}

// RunOutboxRelay republishes outbox events that the post-commit fast path
// could not deliver (Redis outage, crash between commit and XADD) and prunes
// old published rows. It blocks until ctx is cancelled. Safe to run on every
// replica: rows are claimed with SKIP LOCKED.
func (svc *Service) RunOutboxRelay(ctx context.Context, interval, retention time.Duration) {
	if svc.producer == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastPrune := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		tickCtx, cancel := context.WithTimeout(ctx, interval)
		n, err := svc.RelayPendingOutbox(tickCtx)
		cancel()
		if err != nil {
			svc.log.ErrorContext(tickCtx, "outbox: relay pending", "error", err)
		} else if n > 0 {
			svc.log.WarnContext(tickCtx, "outbox: relayed events missed by the fast path", "count", n)
		}
		if time.Since(lastPrune) >= time.Hour {
			lastPrune = time.Now()
			if _, err := svc.store.PruneOutbox(ctx, retention); err != nil {
				svc.log.ErrorContext(tickCtx, "outbox: prune", "error", err)
			}
		}
	}
}

// RelayPendingOutbox publishes one batch of pending outbox events and returns
// how many were published.
func (svc *Service) RelayPendingOutbox(ctx context.Context) (int, error) {
	if svc.producer == nil {
		return 0, nil
	}
	return svc.store.RelayOutbox(ctx, store.OutboxFilter{Limit: 100}, svc.outboxPublisher(ctx))
}

func (svc *Service) outboxPublisher(ctx context.Context) func(store.OutboxEvent) error {
	return func(e store.OutboxEvent) error {
		id, err := svc.producer.Publish(ctx, e.Stream, json.RawMessage(e.Payload))
		if err != nil {
			svc.log.ErrorContext(ctx, "outbox: streams xadd", "event_id", e.EventID, "stream", e.Stream, "error", err)
			return err
		}
		svc.log.InfoContext(ctx, "outbox: published", "event_id", e.EventID, "stream", e.Stream, "stream_id", id)
		return nil
	}
}

// markForfeits records the players who surrendered and left the game as
// forfeits: they placed below everyone still playing, whatever the end.
func markForfeits(players []store.GameResultPlayer, withdrawn []uuid.UUID) {
	for i := range players {
		if slices.Contains(withdrawn, players[i].PlayerID) {
			players[i].Outcome = store.OutcomeForgeit
		}
	}
}

// rankPlayers sets each player's final placement: winners and draws first,
// then the other players still in the game, then the surrendered ones in
// reverse order of surrender (each surrender placed the player last among
// those still playing). Tied players share a rank.
func rankPlayers(players []sharedEvents.SessionPlayer, surrendered []string) {
	topped := false
	for _, p := range players {
		if !slices.Contains(surrendered, p.PlayerID) && (p.Outcome == sharedEvents.OutcomeWin || p.Outcome == sharedEvents.OutcomeDraw) {
			topped = true
		}
	}
	standing := 0
	for i, p := range players {
		if slices.Contains(surrendered, p.PlayerID) {
			continue
		}
		players[i].Rank = 1
		if topped && p.Outcome != sharedEvents.OutcomeWin && p.Outcome != sharedEvents.OutcomeDraw {
			players[i].Rank = 2
		}
		standing = max(standing, players[i].Rank)
	}
	for i, p := range players {
		if at := slices.Index(surrendered, p.PlayerID); at >= 0 {
			players[i].Rank = standing + len(surrendered) - at
		}
	}
}

func outcomeFor(playerID uuid.UUID, result store.GameResult) string {
	if result.IsDraw {
		return "draw"
	}
	if result.EndedBy == store.EndedByForfeit {
		if result.WinnerID != nil && playerID == *result.WinnerID {
			return "win"
		}
		return "forfeit"
	}
	if result.WinnerID != nil && playerID == *result.WinnerID {
		return "win"
	}
	return "loss"
}

func winnerIDStr(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// --- Helpers -----------------------------------------------------------------

func buildGameResultParams(session store.GameSession, result engine.Result, players []store.RoomPlayer) store.CreateGameResultParams {
	if result.Team != nil {
		resultPlayers := make([]store.GameResultPlayer, len(players))
		for i, p := range players {
			resultPlayers[i] = store.GameResultPlayer{PlayerID: p.PlayerID, Seat: p.Seat, Outcome: store.OutcomeCooperative}
		}
		return store.CreateGameResultParams{
			SessionID: session.ID,
			GameID:    session.GameID,
			EndedBy:   store.EndedByNormal,
			Players:   resultPlayers,
			Team:      storeTeam(result.Team),
		}
	}

	endedBy := store.EndedByDraw
	var winnerID *uuid.UUID

	switch result.Status {
	case engine.ResultWin:
		endedBy = store.EndedByNormal
		if result.WinnerID != nil {
			id, err := uuid.Parse(string(*result.WinnerID))
			if err == nil {
				winnerID = &id
			}
		}
	case engine.ResultDraw:
		endedBy = store.EndedByDraw
	}

	// A game with one loser and no single winner: everyone else wins.
	var loserID *uuid.UUID
	if result.Status == engine.ResultWin && result.LoserID != nil {
		if id, err := uuid.Parse(string(*result.LoserID)); err == nil {
			loserID = &id
		}
	}

	resultPlayers := make([]store.GameResultPlayer, len(players))
	for i, p := range players {
		outcome := store.OutcomeLoss
		switch {
		case result.Status == engine.ResultDraw:
			outcome = store.OutcomeDraw
		case winnerID != nil && p.PlayerID == *winnerID:
			outcome = store.OutcomeWin
		case winnerID == nil && loserID != nil && p.PlayerID != *loserID:
			outcome = store.OutcomeWin
		}
		resultPlayers[i] = store.GameResultPlayer{
			PlayerID: p.PlayerID,
			Seat:     p.Seat,
			Outcome:  outcome,
		}
	}

	return store.CreateGameResultParams{
		SessionID: session.ID,
		GameID:    session.GameID,
		WinnerID:  winnerID,
		LoserID:   loserID,
		IsDraw:    result.Status == engine.ResultDraw,
		EndedBy:   endedBy,
		Players:   resultPlayers,
	}
}

// publicSession returns s without its raw state, for payloads sent to clients.
func publicSession(s store.GameSession) store.GameSession {
	s.State = nil
	return s
}

// normalizeTeamResult makes sure a session against the game (a cooperative
// game, or any solo session) always ends with a team result and a
// competitive table never does, whatever the plugin returned. A plugin that
// forgets the team result there is recorded as abandoned.
func normalizeTeamResult(game engine.Game, session store.GameSession, state engine.GameState, result engine.Result, log *slog.Logger) engine.Result {
	if session.Solo {
		if result.Team == nil {
			log.Error("solo session ended without a team result", "game_id", game.ID(), "session_id", session.ID)
			team := soloAbandonedResult(game, state)
			return engine.Result{Status: engine.ResultCooperative, Team: &team}
		}
		result.Status = engine.ResultCooperative
		result.WinnerID = nil
		return result
	}
	cg, cooperative := game.(engine.CooperativeGame)
	switch {
	case cooperative && result.Team == nil:
		log.Error("cooperative game ended without a team result", "game_id", game.ID())
		team := cg.AbandonedResult(state)
		return engine.Result{Status: engine.ResultCooperative, Team: &team}
	case cooperative:
		result.Status = engine.ResultCooperative
		result.WinnerID = nil
	case result.Team != nil:
		log.Error("competitive game returned a team result", "game_id", game.ID())
		result.Team = nil
	}
	return result
}

// soloAbandonedResult is the team result recorded when the platform ends a
// solo session itself. A game that lost its SoloGame implementation while
// the session was open falls back to its cooperative abandoned result, or
// to a bare defeat.
func soloAbandonedResult(game engine.Game, state engine.GameState) engine.TeamResult {
	if sg, ok := game.(engine.SoloGame); ok {
		return sg.SoloAbandonedResult(state)
	}
	if cg, ok := game.(engine.CooperativeGame); ok {
		return cg.AbandonedResult(state)
	}
	return engine.TeamResult{Outcome: engine.TeamDefeat}
}

func storeTeam(t *engine.TeamResult) *store.TeamResult {
	if t == nil {
		return nil
	}
	return &store.TeamResult{Outcome: string(t.Outcome), Score: t.Score, MaxScore: t.MaxScore}
}

func durationSecs(d *int) int {
	if d == nil {
		return 0
	}
	return *d
}
func timePtr(t time.Time) *time.Time { return &t }

var _ = ws.EventGameOver
