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
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

// TimerHandlers processes Asynq tasks for turn and ready timeouts.
type TimerHandlers struct {
	svc    *Service
	hub    *ws.Hub
	st     store.Store
	events *events.Store
	timer  Timer
	reg    engine.Registry
}

func NewTimerHandlers(svc *Service, hub *ws.Hub, st store.Store, ev *events.Store, timer Timer, reg engine.Registry) *TimerHandlers {
	return &TimerHandlers{svc: svc, hub: hub, st: st, events: ev, timer: timer, reg: reg}
}

// HandleTurnTimeout processes a turn timeout task fired by Asynq.
func (h *TimerHandlers) HandleTurnTimeout(ctx context.Context, task *asynq.Task) error {
	p, sessionID, err := parseTimerPayload(task)
	if err != nil {
		return fmt.Errorf("turn timeout: %w", err)
	}
	// A returned error makes Asynq retry the task (MaxRetry in
	// AsynqTimer.enqueue); a retry that finds the turn over is a no-op.
	if err := h.onTimeout(ctx, sessionID, p.MoveCount); err != nil {
		return fmt.Errorf("turn timeout %s: %w", sessionID, err)
	}
	return nil
}

// HandleReadyTimeout processes a ready timeout task fired by Asynq.
func (h *TimerHandlers) HandleReadyTimeout(ctx context.Context, task *asynq.Task) error {
	_, sessionID, err := parseTimerPayload(task)
	if err != nil {
		return fmt.Errorf("ready timeout: %w", err)
	}
	if err := h.onReadyTimeout(ctx, sessionID); err != nil {
		return fmt.Errorf("ready timeout %s: %w", sessionID, err)
	}
	return nil
}

// isNotFound reports whether err is a store lookup that found no row.
func isNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

func parseTimerPayload(task *asynq.Task) (timerPayload, uuid.UUID, error) {
	var p timerPayload
	if err := json.Unmarshal(task.Payload(), &p); err != nil {
		return timerPayload{}, uuid.Nil, fmt.Errorf("unmarshal payload: %w", err)
	}
	id, err := uuid.Parse(p.SessionID)
	if err != nil {
		return timerPayload{}, uuid.Nil, fmt.Errorf("parse session id: %w", err)
	}
	return p, id, nil
}

// onTimeout applies the timeout penalty for the turn identified by moveCount.
// moveCount is nil only for tasks enqueued before turn timers carried it.
// It drops ctx's cancellation: a penalty half applied when the task or the
// startup context ends would leave the session inconsistent.
//
// It returns an error only for a transient failure (a store call), so the
// timeout is tried again. A session that is gone, finished or paused, a
// stale turn, and failures a retry cannot fix (a corrupt state, an unknown
// game) return nil.
func (h *TimerHandlers) onTimeout(ctx context.Context, sessionID uuid.UUID, moveCount *int) error {
	ctx = context.WithoutCancel(ctx)
	session, err := h.st.GetGameSession(ctx, sessionID)
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("get session: %w", err)
	}
	if session.FinishedAt != nil || session.SuspendedAt != nil {
		return nil
	}
	if isStaleTurnTimeout(session, moveCount, time.Now()) {
		slog.DebugContext(ctx, "turn timer: ignoring stale timeout", "session_id", sessionID, "move_count", session.MoveCount)
		return nil
	}
	cfg, err := h.st.GetGameConfig(ctx, session.GameID)
	if err != nil {
		return fmt.Errorf("get game config %s: %w", session.GameID, err)
	}
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		slog.ErrorContext(ctx, "turn timer: unmarshal state failed", "session_id", sessionID, "error", err)
		return nil
	}

	timedOutPlayerID := state.CurrentPlayerID

	game, err := h.reg.Get(session.GameID)
	if err != nil {
		slog.ErrorContext(ctx, "turn timer: game not found", "game_id", session.GameID, "error", err)
		return nil
	}

	penalty := string(cfg.TimeoutPenalty)

	// In a simultaneous phase the turn timer is the phase deadline: every
	// player who has not committed gets the game's default move.
	if len(engine.SimultaneousPlayers(game, state)) > 0 {
		return h.applyPhaseDeadline(ctx, session, penalty)
	}

	// All timeouts go through the engine. Games that implement
	// TurnTimeoutHandler provide a game-specific payload; the penalty string
	// lets them vary behaviour (e.g. skip turn vs. forfeit).
	th, ok := game.(engine.TurnTimeoutHandler)
	if !ok {
		slog.ErrorContext(ctx, "turn timer: game does not implement TurnTimeoutHandler", "game_id", session.GameID)
		return nil
	}
	return h.applyEngineTimeout(ctx, session, timedOutPlayerID, th.TimeoutMove(penalty))
}

// retryableMoveError reports whether a failed move may succeed when tried
// again. The turn having ended, the game being over, gone or paused, and a
// move the game refuses are final.
func retryableMoveError(err error) bool {
	switch {
	case errors.Is(err, errStaleTurn), errors.Is(err, ErrGameOver),
		errors.Is(err, ErrSessionNotFound), errors.Is(err, ErrSuspended),
		errors.Is(err, ErrInvalidMove), errors.Is(err, ErrNotYourTurn),
		errors.Is(err, ErrAlreadyCommitted), errors.Is(err, ErrGameNotFound),
		errors.Is(err, store.ErrSessionFinished):
		return false
	}
	return true
}

// isStaleTurnTimeout reports whether a turn timer fired for a turn that has
// already ended. Tasks without a move count predate per-turn timers; for those
// the only signal left is whether the current turn has actually run out.
func isStaleTurnTimeout(session store.GameSession, moveCount *int, now time.Time) bool {
	if moveCount != nil {
		return *moveCount != session.MoveCount
	}
	if session.TurnTimeoutSecs == nil || *session.TurnTimeoutSecs <= 0 {
		return false
	}
	deadline := session.LastMoveAt.Add(time.Duration(*session.TurnTimeoutSecs) * time.Second)
	return now.Before(deadline)
}

// applyEngineTimeout delegates a timeout to the engine by calling ApplyMove
// with the game-provided timeout payload.
func (h *TimerHandlers) applyEngineTimeout(ctx context.Context, session store.GameSession, timedOutPlayer engine.PlayerID, payload map[string]any) error {
	playerUUID, err := uuid.Parse(string(timedOutPlayer))
	if err != nil {
		slog.ErrorContext(ctx, "turn timer: engine timeout invalid player id", "player_id", timedOutPlayer, "error", err)
		return nil
	}

	expected := session.MoveCount
	result, err := h.svc.applyMove(ctx, session.ID, playerUUID, payload, applyOpts{
		expectedMoveCount: &expected,
		fromTurnTimer:     true,
		endedBy:           store.EndedByTimeout,
		timedOutPlayer:    &playerUUID,
	})
	if errors.Is(err, errStaleTurn) {
		slog.DebugContext(ctx, "turn timer: turn ended before timeout applied", "session_id", session.ID)
		return nil
	}
	if err != nil {
		if retryableMoveError(err) {
			return fmt.Errorf("apply timeout move: %w", err)
		}
		slog.ErrorContext(ctx, "turn timer: engine timeout apply move failed", "session_id", session.ID, "error", err)
		return nil
	}

	eventType := ws.EventMoveApplied
	if result.IsOver {
		eventType = ws.EventGameOver
	}

	players, _ := h.st.ListRoomPlayers(ctx, session.RoomID)
	h.svc.BroadcastMove(ctx, h.hub, result, eventType, players)

	// applyMove already armed the timer for the next turn. If the
	// post-timeout state hands the turn to a bot, wake it.
	h.svc.FireBots(ctx, h.hub, result)

	slog.InfoContext(ctx, "turn timer: engine timeout applied", "session_id", session.ID, "timed_out_player", timedOutPlayer, "is_over", result.IsOver)
	return nil
}

// applyPhaseDeadline applies the phase deadline of a session in a
// simultaneous phase and broadcasts the reveal.
func (h *TimerHandlers) applyPhaseDeadline(ctx context.Context, session store.GameSession, penalty string) error {
	result, err := h.svc.applyPhaseDeadline(ctx, session.ID, session.MoveCount, penalty)
	if errors.Is(err, errStaleTurn) || errors.Is(err, ErrGameOver) {
		slog.DebugContext(ctx, "turn timer: phase ended before its deadline applied", "session_id", session.ID)
		return nil
	}
	if err != nil {
		if retryableMoveError(err) {
			return fmt.Errorf("apply phase deadline: %w", err)
		}
		slog.ErrorContext(ctx, "turn timer: phase deadline failed", "session_id", session.ID, "error", err)
		return nil
	}
	eventType := ws.EventMoveApplied
	if result.IsOver {
		eventType = ws.EventGameOver
	}
	players, _ := h.st.ListRoomPlayers(ctx, session.RoomID)
	h.svc.BroadcastMove(ctx, h.hub, result, eventType, players)
	h.svc.FireBots(ctx, h.hub, result)
	slog.InfoContext(ctx, "turn timer: phase deadline applied", "session_id", session.ID, "phase_id", session.MoveCount, "is_over", result.IsOver)
	return nil
}

// onReadyTimeout drops ctx's cancellation for the same reason as onTimeout,
// and like it returns an error only for a transient failure. The finish runs
// in one transaction, so a retry after a failed one starts clean.
func (h *TimerHandlers) onReadyTimeout(ctx context.Context, sessionID uuid.UUID) error {
	ctx = context.WithoutCancel(ctx)
	session, err := h.st.GetGameSession(ctx, sessionID)
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("get session: %w", err)
	}
	if session.FinishedAt != nil || session.SuspendedAt != nil {
		return nil
	}

	players, err := h.st.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return fmt.Errorf("list room players: %w", err)
	}

	if len(readyTimeoutOutcome(players, session.ReadyPlayers).notReady) == 0 {
		return nil
	}

	var (
		outboxID uuid.UUID
		out      readyOutcome
	)
	if err := h.st.WithTx(ctx, func(tx store.Store) error {
		if err := tx.FinishSession(ctx, sessionID); err != nil {
			return fmt.Errorf("finish session: %w", err)
		}
		// FinishSession holds the session row lock now. Re-read the ready
		// votes under it: the last player may have readied up after the
		// check above, and a ready vote that arrives from here on blocks
		// on the lock and then sees the session finished.
		fresh, err := tx.GetGameSession(ctx, sessionID)
		if err != nil {
			return fmt.Errorf("reload session: %w", err)
		}
		if len(readyTimeoutOutcome(players, fresh.ReadyPlayers).notReady) == 0 {
			return errEveryoneReady
		}
		out, outboxID, err = recordReadyTimeoutInTx(ctx, tx, h.reg, session, players, fresh.ReadyPlayers)
		return err
	}); err != nil {
		if errors.Is(err, store.ErrSessionFinished) {
			// Another finish path (surrender, admin close) won the race.
			return nil
		}
		if errors.Is(err, errEveryoneReady) {
			slog.InfoContext(ctx, "turn timer: ready timeout lost the race to the last ready vote", "session_id", sessionID)
			return nil
		}
		return fmt.Errorf("end session: %w", err)
	}
	winnerID, isDraw, notReady := out.winnerID, out.isDraw, out.notReady

	// Outside the transaction: a failed statement would abort it.
	if err := h.st.UpdateRoomStatus(ctx, session.RoomID, store.RoomStatusFinished); err != nil {
		slog.ErrorContext(ctx, "turn timer: ready timeout finish room failed", "room_id", session.RoomID, "error", err)
	}
	h.svc.ReleaseRoomBots(session.RoomID)
	if h.svc != nil {
		h.svc.relayOutboxEvent(ctx, outboxID)
	}
	result := map[string]any{
		"winner_id": winnerID,
		"is_draw":   isDraw,
	}
	if out.team != nil {
		result["status"] = engine.ResultCooperative
		result["team"] = out.team
	}
	if h.events != nil {
		gameOver := map[string]any{
			"winner_id": winnerID,
			"is_draw":   isDraw,
			"ended_by":  store.EndedByReadyTimeout,
		}
		if out.team != nil {
			gameOver["team"] = out.team
		}
		h.events.Append(ctx, sessionID, events.TypeGameOver, nil, gameOver)
		h.events.Persist(ctx, sessionID)
	}

	h.hub.Broadcast(ctx, session.RoomID, ws.Event{
		Type: ws.EventGameOver,
		Payload: map[string]any{
			"session":  publicSession(session),
			"is_over":  true,
			"result":   result,
			"ended_by": store.EndedByReadyTimeout,
		},
	})

	slog.InfoContext(ctx, "turn timer: ready timeout ended session", "session_id", sessionID, "is_draw", isDraw, "not_ready_count", len(notReady))
	return nil
}

// cooperativeReadyTimeout rewrites a ready-timeout outcome for a session
// against the game (a cooperative game or a solo session): nobody wins,
// every player gets the cooperative outcome and the team result is the
// game's abandoned result (SoloAbandonedResult in solo). Competitive tables
// are left as is.
func cooperativeReadyTimeout(reg engine.Registry, session store.GameSession, players []store.RoomPlayer, out *readyOutcome) {
	if reg == nil {
		return
	}
	game, err := reg.Get(session.GameID)
	if err != nil {
		return
	}
	cg, cooperative := game.(engine.CooperativeGame)
	if !cooperative && !session.Solo {
		return
	}
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		slog.Error("turn timer: ready timeout unmarshal state failed", "session_id", session.ID, "error", err)
	}
	var team engine.TeamResult
	if session.Solo {
		team = soloAbandonedResult(game, state)
	} else {
		team = cg.AbandonedResult(state)
	}
	out.team = &team
	out.winnerID = nil
	out.isDraw = false
	out.players = make([]store.GameResultPlayer, len(players))
	for i, p := range players {
		out.players[i] = store.GameResultPlayer{PlayerID: p.PlayerID, Seat: p.Seat, Outcome: store.OutcomeCooperative}
	}
}

// recordReadyTimeoutInTx scores the ready timeout of a session tx already
// finished, stores its result and enqueues game.session.finished for it. It
// serves the ready timer and a withdrawal that ends a session before the
// ready check completed, so both score it the same way:
//
//   - a player who withdrew is out of the game whether or not they readied
//     up: never a winner, and forfeit in the stored result as in the event;
//   - the players still in it who readied up win, the others lose, and
//     nobody ready left is a draw;
//   - a session against the game (cooperative or solo) gets the game's
//     abandoned team result instead (cooperativeReadyTimeout).
func recordReadyTimeoutInTx(ctx context.Context, tx store.Store, reg engine.Registry, session store.GameSession, players []store.RoomPlayer, readyPlayers []string) (readyOutcome, uuid.UUID, error) {
	withdrawn, err := tx.ListWithdrawals(ctx, session.ID)
	if err != nil {
		return readyOutcome{}, uuid.Nil, fmt.Errorf("list withdrawals: %w", err)
	}
	stillIn := make([]string, 0, len(readyPlayers))
	for _, id := range readyPlayers {
		if pid, err := uuid.Parse(id); err != nil || !slices.Contains(withdrawn, pid) {
			stillIn = append(stillIn, id)
		}
	}
	out := readyTimeoutOutcome(players, stillIn)
	cooperativeReadyTimeout(reg, session, players, &out)
	if out.team == nil {
		markForfeits(out.players, withdrawn)
	}
	gameResult, err := tx.CreateGameResult(ctx, store.CreateGameResultParams{
		SessionID: session.ID,
		GameID:    session.GameID,
		WinnerID:  out.winnerID,
		IsDraw:    out.isDraw,
		EndedBy:   store.EndedByReadyTimeout,
		Players:   out.players,
		Team:      storeTeam(out.team),
	})
	if err != nil {
		return readyOutcome{}, uuid.Nil, fmt.Errorf("create game result: %w", err)
	}
	// Published in every mode, like the other finish paths. rating-service
	// and user-service treat ended_by=ready_timeout as aborted: not rated.
	id, err := enqueueGameFinished(ctx, tx, session, players, gameResult, out.players, withdrawn)
	if err != nil {
		return readyOutcome{}, uuid.Nil, err
	}
	return out, id, nil
}

// errEveryoneReady rolls back a ready timeout whose session got its last
// ready vote before the timeout could finish it.
var errEveryoneReady = errors.New("every player is ready")

// readyOutcome is the result of a ready timeout: who did not ready up, and
// the resulting winner or draw.
type readyOutcome struct {
	notReady []uuid.UUID
	winnerID *uuid.UUID
	isDraw   bool
	players  []store.GameResultPlayer
	// team is set only for cooperative games and solo sessions.
	team *engine.TeamResult
}

// readyTimeoutOutcome scores a ready timeout: players who did not ready up
// lose, the others win, and a draw if nobody readied up.
func readyTimeoutOutcome(players []store.RoomPlayer, readyPlayers []string) readyOutcome {
	readySet := make(map[string]bool, len(readyPlayers))
	for _, id := range readyPlayers {
		readySet[id] = true
	}
	var out readyOutcome
	absent := make(map[uuid.UUID]bool)
	for _, p := range players {
		if !readySet[p.PlayerID.String()] {
			out.notReady = append(out.notReady, p.PlayerID)
			absent[p.PlayerID] = true
		}
	}
	out.isDraw = len(out.notReady) == len(players)
	out.players = make([]store.GameResultPlayer, len(players))
	for i, p := range players {
		outcome := store.OutcomeWin
		switch {
		case out.isDraw:
			outcome = store.OutcomeDraw
		case absent[p.PlayerID]:
			outcome = store.OutcomeLoss
		default:
			w := p.PlayerID
			out.winnerID = &w
		}
		out.players[i] = store.GameResultPlayer{PlayerID: p.PlayerID, Seat: p.Seat, Outcome: outcome}
	}
	return out
}

// expiredTurnRetryDelay is how long ReschedulePending waits before it tries
// again a turn timeout that failed on a transient error.
const expiredTurnRetryDelay = 5 * time.Second

// expiredTurnTimeout applies the timeout of s's turn, which ran out while the
// server was down. A transient failure re-arms the timer, so Asynq retries it
// like any other turn timeout.
func (h *TimerHandlers) expiredTurnTimeout(ctx context.Context, s store.GameSession) {
	moveCount := s.MoveCount
	if err := h.onTimeout(ctx, s.ID, &moveCount); err != nil {
		slog.WarnContext(ctx, "turn timer: expired turn timeout failed, re-arming", "session_id", s.ID, "error", err)
		h.timer.ScheduleIn(s, expiredTurnRetryDelay)
	}
}

// ReschedulePending re-arms timers for sessions that were active when the server
// last shut down. Acts as a safety net on startup — Asynq tasks persist in Redis,
// but this handles edge cases like Redis data loss or first deploy migration.
func (h *TimerHandlers) ReschedulePending(ctx context.Context) {
	sessions, err := h.st.ListSessionsNeedingTimer(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "turn timer: reschedule pending failed", "error", err)
		return
	}
	rescheduled, immediate := 0, 0
	for _, s := range sessions {
		hasTurnTimer := s.TurnTimeoutSecs != nil && *s.TurnTimeoutSecs > 0
		if !hasTurnTimer && !s.Solo {
			continue
		}
		// No turn runs before the ready check completes: the last ready vote
		// arms the first turn timer. Re-arm the ready timer instead, in case
		// Redis lost it. A solo session has no turn timer but still has this
		// one.
		if h.svc != nil && !h.svc.sessionStarted(ctx, s) {
			h.timer.ScheduleReady(s.ID, max(time.Until(s.StartedAt.Add(DefaultReadyTimeout)), 0))
			continue
		}
		if !hasTurnTimer {
			continue
		}
		remaining := time.Until(s.LastMoveAt.Add(time.Duration(*s.TurnTimeoutSecs) * time.Second))
		if remaining <= 0 {
			immediate++
			go h.expiredTurnTimeout(ctx, s)
			continue
		}
		// Re-arm with what is left of the turn. The full timeout would give
		// the player on the move a fresh turn on every restart or deploy.
		h.timer.ScheduleIn(s, remaining)
		rescheduled++
	}
	slog.InfoContext(ctx, "turn timer: reschedule pending complete", "rescheduled", rescheduled, "immediate", immediate)
}
