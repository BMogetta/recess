package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

// Simultaneous phases (engine.SimultaneousGame). The design and its
// tradeoffs are in docs/engine/simultaneous-turns.md. In short:
//
//   - the phase id is the session's move_count while the phase collects
//     moves: a commit does not change the session row, so the turn timer
//     armed for that move_count is the phase deadline;
//   - each commit is validated against the phase state and stored in
//     simultaneous_commits, never in the game state, so nothing that sends
//     state to clients can carry it;
//   - a commit is final (one per player per phase);
//   - the commit that completes the phase reveals it in the same
//     transaction: every move applied in SimultaneousPlayers order, one
//     moves row each, then IsOver;
//   - every phase write starts with LockSessionTurn, so commits, the reveal,
//     the deadline and withdrawals of one phase are serialized on the
//     session row, and a stale writer fails on the move_count check.

// ErrAlreadyCommitted is returned when a player commits a second move in the
// same simultaneous phase. The first one stands.
var ErrAlreadyCommitted = errors.New("move already committed for this phase")

// PhaseStatus is the public view of a simultaneous phase: who owes a move
// and who committed one, never what they committed. Players is in apply
// order; Committed and Pending split it and keep that order.
type PhaseStatus struct {
	PhaseID   int               `json:"phase_id"`
	Players   []engine.PlayerID `json:"players"`
	Committed []engine.PlayerID `json:"committed"`
	Pending   []engine.PlayerID `json:"pending"`
}

// CommitEvent is the simultaneous_commit WebSocket payload. It names the
// player who committed and nothing of the move.
type CommitEvent struct {
	SessionID uuid.UUID   `json:"session_id"`
	PlayerID  uuid.UUID   `json:"player_id"`
	Phase     PhaseStatus `json:"phase"`
}

// phaseCall is one write to a session in a simultaneous phase: a commit, a
// bot's commit or a withdrawal. state is the phase state, order its players.
type phaseCall struct {
	session     store.GameSession
	game        engine.Game
	state       engine.GameState
	order       []engine.PlayerID
	move        engine.Move
	playerID    uuid.UUID
	opts        applyOpts
	beforeStart bool
	// humans are the table's human players, set for a withdrawal.
	humans []uuid.UUID
}

// revealed is one move applied at a reveal.
type revealed struct {
	playerID   uuid.UUID
	payload    map[string]any
	moveNumber int
	fromTimer  bool
}

// phaseOutcome is what a phase transaction did, for the work after commit.
type phaseOutcome struct {
	// held: the commit was stored and the phase still waits for others.
	held bool
	// status is the phase the session is in after the transaction.
	status *PhaseStatus
	// withdrawMove is the move number of a recorded withdrawal, 0 if none.
	withdrawMove int
	// keepClock: the phase goes on after a withdrawal with the time it had.
	keepClock bool
	moves     []revealed
	state     engine.GameState
	over      bool
	result    engine.Result
	outboxID  uuid.UUID
}

// newPhaseStatus returns the status of the phase state is in at phaseID with
// no commits yet, or nil when state is not in a phase.
func newPhaseStatus(game engine.Game, state engine.GameState, phaseID int) *PhaseStatus {
	order := engine.SimultaneousPlayers(game, state)
	if len(order) == 0 {
		return nil
	}
	return phaseStatus(order, phaseID, nil)
}

func phaseStatus(order []engine.PlayerID, phaseID int, commits []store.SimultaneousCommit) *PhaseStatus {
	st := &PhaseStatus{
		PhaseID:   phaseID,
		Players:   slices.Clone(order),
		Committed: []engine.PlayerID{},
		Pending:   []engine.PlayerID{},
	}
	for _, p := range order {
		if hasCommit(commits, p) {
			st.Committed = append(st.Committed, p)
		} else {
			st.Pending = append(st.Pending, p)
		}
	}
	return st
}

func hasCommit(commits []store.SimultaneousCommit, p engine.PlayerID) bool {
	return slices.ContainsFunc(commits, func(c store.SimultaneousCommit) bool {
		return c.PlayerID.String() == string(p)
	})
}

func allCommitted(order []engine.PlayerID, commits []store.SimultaneousCommit) bool {
	for _, p := range order {
		if !hasCommit(commits, p) {
			return false
		}
	}
	return true
}

// applyInPhase handles a move or a withdrawal on a session in a phase.
func (svc *Service) applyInPhase(ctx context.Context, c phaseCall) (MoveResult, error) {
	if c.opts.withdraw {
		return svc.withdrawInPhase(ctx, c)
	}
	if _, reserved := c.move.Payload[withdrawPayloadKey]; reserved {
		return MoveResult{}, fmt.Errorf("%w: %s is reserved", ErrInvalidMove, withdrawPayloadKey)
	}
	if !slices.Contains(c.order, c.move.PlayerID) {
		return MoveResult{}, ErrNotYourTurn
	}
	// The phase state does not change until the reveal, and the lock below
	// fails if the phase moved on, so this validation holds at commit.
	if err := c.game.ValidateMove(c.state, c.move); err != nil {
		return MoveResult{}, fmt.Errorf("%w: %s", ErrInvalidMove, err.Error())
	}
	payloadJSON, err := json.Marshal(c.move.Payload)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: marshal payload: %w", err)
	}

	// A phase the client named was checked against this move_count in
	// applyMove; the lock fails with ErrStaleMoveCount (ErrMoveConflict)
	// if the phase was revealed since.
	phaseID := c.session.MoveCount
	var out phaseOutcome
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		out = phaseOutcome{}
		if err := tx.LockSessionTurn(ctx, c.session.ID, phaseID); err != nil {
			return err
		}
		inserted, err := tx.InsertSimultaneousCommit(ctx, store.SimultaneousCommit{
			SessionID: c.session.ID,
			PhaseID:   phaseID,
			PlayerID:  c.playerID,
			Payload:   payloadJSON,
			FromTimer: c.opts.fromTurnTimer,
		})
		if err != nil {
			return err
		}
		if !inserted {
			return ErrAlreadyCommitted
		}
		commits, err := tx.ListSimultaneousCommits(ctx, c.session.ID, phaseID)
		if err != nil {
			return err
		}
		if !allCommitted(c.order, commits) {
			out.held = true
			out.status = phaseStatus(c.order, phaseID, commits)
			return nil
		}
		return svc.revealInTx(ctx, tx, c.session, c.game, c.state, c.order, phaseID, commits, c.opts.endedBy, &out)
	}); err != nil {
		return MoveResult{}, phaseTxError(err, c.opts)
	}
	return svc.afterPhase(ctx, c, out)
}

// withdrawInPhase applies a surrender through engine.Withdrawer while a phase
// collects moves. The withdrawal is a recorded move, so it moves the session
// to a new move_count: the other players' commits are carried over to it
// when the game stays in a phase and they still pass ValidateMove against
// the new state (a player whose commit does not is asked again), and the
// phase reveals at once if everyone left has committed.
func (svc *Service) withdrawInPhase(ctx context.Context, c phaseCall) (MoveResult, error) {
	w, ok := c.game.(engine.Withdrawer)
	if !ok {
		return MoveResult{}, fmt.Errorf("ApplyMove: %s does not support withdrawal", c.session.GameID)
	}
	newState, err := w.Withdraw(c.state, c.move.PlayerID)
	if err != nil {
		return MoveResult{}, fmt.Errorf("%w: %s", ErrInvalidMove, err.Error())
	}
	payloadJSON, err := json.Marshal(c.move.Payload)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: marshal payload: %w", err)
	}
	stateJSON, err := json.Marshal(newState)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: marshal state: %w", err)
	}

	phaseID := c.session.MoveCount
	moveNumber := phaseID + 1
	over, result := c.game.IsOver(newState)
	if over {
		result = normalizeTeamResult(c.game, c.session, newState, result, svc.log)
		result.EndedBy = string(store.EndedByNormal)
		if result.Status == engine.ResultDraw {
			result.EndedBy = string(store.EndedByDraw)
		}
	}
	var newOrder []engine.PlayerID
	if !over {
		newOrder = engine.SimultaneousPlayers(c.game, newState)
	}

	var out phaseOutcome
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		out = phaseOutcome{withdrawMove: moveNumber, state: newState}
		if err := tx.LockSessionTurn(ctx, c.session.ID, phaseID); err != nil {
			return err
		}
		commits, err := tx.ListSimultaneousCommits(ctx, c.session.ID, phaseID)
		if err != nil {
			return err
		}
		if err := tx.UpdateSessionState(ctx, c.session.ID, stateJSON, phaseID); err != nil {
			return fmt.Errorf("update state: %w", err)
		}
		if _, err := tx.RecordMove(ctx, store.RecordMoveParams{
			SessionID:  c.session.ID,
			PlayerID:   c.playerID,
			Payload:    payloadJSON,
			StateAfter: stateJSON,
			MoveNumber: moveNumber,
		}); err != nil {
			return fmt.Errorf("record move: %w", err)
		}
		if err := tx.RecordWithdrawal(ctx, c.session.ID, c.playerID, moveNumber); err != nil {
			return fmt.Errorf("record withdrawal: %w", err)
		}
		if err := tx.DeleteSimultaneousCommits(ctx, c.session.ID); err != nil {
			return err
		}
		ended, final := over, result
		if !ended {
			botsOnly, err := onlyBotsLeft(ctx, tx, c.session.ID, c.humans)
			if err != nil {
				return err
			}
			if botsOnly {
				res, id, err := finishBotsOnlyInTx(ctx, tx, c.session, moveNumber, c.beforeStart)
				if err != nil {
					return err
				}
				out.over, out.result, out.outboxID = true, res, id
				return nil
			}
		}
		if ended {
			out.over, out.result = true, final
			id, err := finishInTx(ctx, tx, c.session, &out.result, moveNumber, true)
			if err != nil {
				return err
			}
			out.outboxID = id
			return nil
		}
		if len(newOrder) == 0 {
			// The game left the phase on the withdrawal: the turn is
			// someone's again, with a fresh clock.
			return tx.TouchLastMoveAt(ctx, c.session.ID)
		}

		kept, err := svc.carryCommits(ctx, tx, c, newState, newOrder, moveNumber, commits)
		if err != nil {
			return err
		}
		if !allCommitted(newOrder, kept) {
			out.keepClock = true
			out.status = phaseStatus(newOrder, moveNumber, kept)
			return nil
		}
		advanced := c.session
		advanced.MoveCount = moveNumber
		return svc.revealInTx(ctx, tx, advanced, c.game, newState, newOrder, moveNumber, kept, "", &out)
	}); err != nil {
		return MoveResult{}, phaseTxError(err, c.opts)
	}
	return svc.afterPhase(ctx, c, out)
}

// carryCommits re-stores, for phaseID, the commits of players still in the
// phase whose move passes ValidateMove against state, and returns them.
func (svc *Service) carryCommits(ctx context.Context, tx store.Store, c phaseCall, state engine.GameState, order []engine.PlayerID, phaseID int, commits []store.SimultaneousCommit) ([]store.SimultaneousCommit, error) {
	var kept []store.SimultaneousCommit
	for _, cm := range commits {
		pid := engine.PlayerID(cm.PlayerID.String())
		if cm.PlayerID == c.playerID || !slices.Contains(order, pid) {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal(cm.Payload, &payload); err != nil {
			return nil, fmt.Errorf("decode commit of %s: %w", cm.PlayerID, err)
		}
		if err := c.game.ValidateMove(state, engine.Move{PlayerID: pid, Payload: payload, Timestamp: cm.CommittedAt, FromTurnTimer: cm.FromTimer}); err != nil {
			// The game's reason may quote the move, which is still hidden:
			// it stays out of the log.
			svc.log.InfoContext(ctx, "simultaneous: commit no longer valid after a withdrawal, player asked again",
				"session_id", c.session.ID, "player_id", cm.PlayerID)
			continue
		}
		cm.PhaseID = phaseID
		if _, err := tx.InsertSimultaneousCommit(ctx, cm); err != nil {
			return nil, err
		}
		kept = append(kept, cm)
	}
	return kept, nil
}

// revealInTx applies the committed moves of phaseID to state in order and
// records them, one move each, then finishes the session if the game is
// over. session must be at phaseID. endedBy overrides the end reason.
func (svc *Service) revealInTx(ctx context.Context, tx store.Store, session store.GameSession, game engine.Game, state engine.GameState, order []engine.PlayerID, phaseID int, commits []store.SimultaneousCommit, endedBy store.EndedBy, out *phaseOutcome) error {
	cur := state
	moveCount := phaseID
	for _, pid := range order {
		i := slices.IndexFunc(commits, func(c store.SimultaneousCommit) bool { return c.PlayerID.String() == string(pid) })
		if i < 0 {
			return fmt.Errorf("reveal: no commit for %s", pid)
		}
		cm := commits[i]
		// The decoded payload, exactly what GetStateAt replays from the
		// moves table, so a replay reproduces the reveal.
		var payload map[string]any
		if err := json.Unmarshal(cm.Payload, &payload); err != nil {
			return fmt.Errorf("reveal: decode commit of %s: %w", pid, err)
		}
		next, err := game.ApplyMove(cur, engine.Move{
			PlayerID:      pid,
			Payload:       payload,
			Timestamp:     cm.CommittedAt,
			FromTurnTimer: cm.FromTimer,
		})
		if err != nil {
			return fmt.Errorf("reveal: apply move of %s: %w", pid, err)
		}
		stateJSON, err := json.Marshal(next)
		if err != nil {
			return fmt.Errorf("reveal: marshal state: %w", err)
		}
		if err := tx.UpdateSessionState(ctx, session.ID, stateJSON, moveCount); err != nil {
			return fmt.Errorf("update state: %w", err)
		}
		moveCount++
		if _, err := tx.RecordMove(ctx, store.RecordMoveParams{
			SessionID:  session.ID,
			PlayerID:   cm.PlayerID,
			Payload:    cm.Payload,
			StateAfter: stateJSON,
			MoveNumber: moveCount,
		}); err != nil {
			return fmt.Errorf("record move: %w", err)
		}
		out.moves = append(out.moves, revealed{playerID: cm.PlayerID, payload: payload, moveNumber: moveCount, fromTimer: cm.FromTimer})
		cur = next
	}
	if err := tx.TouchLastMoveAt(ctx, session.ID); err != nil {
		return fmt.Errorf("touch last_move_at: %w", err)
	}
	if err := tx.DeleteSimultaneousCommits(ctx, session.ID); err != nil {
		return err
	}
	out.state = cur
	out.keepClock = false
	out.status = newPhaseStatus(game, cur, moveCount)

	over, result := game.IsOver(cur)
	if !over {
		return nil
	}
	result = normalizeTeamResult(game, session, cur, result, svc.log)
	result.EndedBy = string(store.EndedByNormal)
	if result.Status == engine.ResultDraw {
		result.EndedBy = string(store.EndedByDraw)
	}
	if endedBy != "" {
		result.EndedBy = string(endedBy)
	}
	id, err := finishInTx(ctx, tx, session, &result, moveCount, false)
	if err != nil {
		return err
	}
	out.over, out.result, out.outboxID = true, result, id
	out.status = nil
	return nil
}

// phaseTxError maps a phase transaction's error like applyMove maps its own.
func phaseTxError(err error, opts applyOpts) error {
	switch {
	case errors.Is(err, ErrAlreadyCommitted):
		return ErrAlreadyCommitted
	case errors.Is(err, store.ErrSessionFinished):
		return ErrGameOver
	case errors.Is(err, store.ErrStaleMoveCount):
		if opts.expectedMoveCount != nil {
			return errStaleTurn
		}
		return ErrMoveConflict
	}
	return fmt.Errorf("ApplyMove: %w", err)
}

// afterPhase does the work that follows a committed phase transaction:
// room status, timers and session events.
func (svc *Service) afterPhase(ctx context.Context, c phaseCall, out phaseOutcome) (MoveResult, error) {
	sessionID := c.session.ID
	if out.held {
		svc.appendCommitEvent(ctx, sessionID, c.playerID, c.session.MoveCount)
		committer := c.playerID
		return MoveResult{
			Session:     c.session,
			State:       c.state,
			Phase:       out.status,
			CommittedBy: &committer,
			BeforeStart: c.beforeStart,
		}, nil
	}

	if out.over {
		if err := svc.store.UpdateRoomStatus(context.WithoutCancel(ctx), c.session.RoomID, store.RoomStatusFinished); err != nil {
			svc.log.ErrorContext(ctx, "ApplyMove: finish room", "room_id", c.session.RoomID, "error", err)
		}
		svc.ReleaseRoomBots(c.session.RoomID)
	}
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, fmt.Errorf("ApplyMove: reload session: %w", err)
	}
	if svc.timer != nil && !c.opts.fromTurnTimer && !c.beforeStart {
		svc.timer.Cancel(c.session)
	}
	if svc.timer != nil && out.over && c.beforeStart {
		svc.timer.CancelReady(sessionID)
	}

	if svc.events != nil {
		if out.withdrawMove > 0 {
			svc.appendMoveEvent(ctx, sessionID, c.playerID, out.withdrawMove, c.move.Payload, true)
		} else if !c.opts.fromTurnTimer {
			// The commit that completed the phase.
			svc.appendCommitEvent(ctx, sessionID, c.playerID, c.session.MoveCount)
		}
		for _, m := range out.moves {
			if m.fromTimer {
				timedOut := m.playerID
				svc.events.Append(ctx, sessionID, events.TypeTurnTimeout, &timedOut, map[string]any{
					"timed_out_player": timedOut.String(),
					"penalty":          "engine_timeout",
				})
			}
		}
		for _, m := range out.moves {
			svc.appendMoveEvent(ctx, sessionID, m.playerID, m.moveNumber, m.payload, false)
		}
	}

	if out.over {
		svc.relayOutboxEvent(ctx, out.outboxID)
		if svc.events != nil {
			gameOver := map[string]any{
				"winner_id": out.result.WinnerID,
				"status":    out.result.Status,
				"ended_by":  out.result.EndedBy,
			}
			if out.result.Team != nil {
				gameOver["team"] = out.result.Team
			}
			svc.events.Append(ctx, sessionID, events.TypeGameOver, nil, gameOver)
			svc.events.Persist(ctx, sessionID)
		}
		result := out.result
		return MoveResult{Session: session, State: out.state, IsOver: true, Result: &result}, nil
	}

	switch {
	case svc.timer == nil || session.SuspendedAt != nil || c.beforeStart:
	case out.keepClock && c.session.TurnTimeoutSecs != nil:
		left := time.Until(c.session.LastMoveAt.Add(time.Duration(*c.session.TurnTimeoutSecs) * time.Second))
		svc.timer.ScheduleIn(session, max(left, 0))
	default:
		svc.timer.Schedule(session)
	}

	return MoveResult{
		Session:     session,
		State:       out.state,
		Phase:       out.status,
		BeforeStart: c.beforeStart,
	}, nil
}

func (svc *Service) appendCommitEvent(ctx context.Context, sessionID, playerID uuid.UUID, phaseID int) {
	if svc.events == nil {
		return
	}
	svc.events.Append(ctx, sessionID, events.TypeSimultaneousCommit, &playerID, map[string]any{
		"phase_id": phaseID,
	})
}

// applyPhaseDeadline commits the game's default move for every player of the
// phase at phaseID who has not committed, then reveals the phase. It runs
// from the turn timer, which delivers at least once: a duplicate or late
// task finds the session past phaseID and returns errStaleTurn.
func (svc *Service) applyPhaseDeadline(ctx context.Context, sessionID uuid.UUID, phaseID int, penalty string) (MoveResult, error) {
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return MoveResult{}, ErrSessionNotFound
	}
	if session.FinishedAt != nil {
		return MoveResult{}, ErrGameOver
	}
	if session.MoveCount != phaseID {
		return MoveResult{}, errStaleTurn
	}
	game, err := svc.registry.Get(session.GameID)
	if err != nil {
		return MoveResult{}, ErrGameNotFound
	}
	sg, ok := game.(engine.SimultaneousGame)
	if !ok {
		return MoveResult{}, fmt.Errorf("phase deadline: %s has no simultaneous phases", session.GameID)
	}
	var state engine.GameState
	if err := json.Unmarshal(session.State, &state); err != nil {
		return MoveResult{}, fmt.Errorf("phase deadline: deserialize state: %w", err)
	}
	order := sg.SimultaneousPlayers(state)
	if len(order) == 0 {
		return MoveResult{}, fmt.Errorf("phase deadline: session %s is not in a phase", sessionID)
	}

	opts := applyOpts{expectedMoveCount: &phaseID, fromTurnTimer: true, endedBy: store.EndedByTimeout}
	c := phaseCall{session: session, game: game, state: state, order: order, opts: opts}
	var out phaseOutcome
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		out = phaseOutcome{}
		if err := tx.LockSessionTurn(ctx, sessionID, phaseID); err != nil {
			return err
		}
		commits, err := tx.ListSimultaneousCommits(ctx, sessionID, phaseID)
		if err != nil {
			return err
		}
		for _, pid := range order {
			if hasCommit(commits, pid) {
				continue
			}
			playerID, err := uuid.Parse(string(pid))
			if err != nil {
				return fmt.Errorf("phase deadline: player id %q: %w", pid, err)
			}
			payload := sg.SimultaneousTimeoutMove(state, pid, penalty)
			if err := game.ValidateMove(state, engine.Move{PlayerID: pid, Payload: payload, Timestamp: time.Now(), FromTurnTimer: true}); err != nil {
				return fmt.Errorf("phase deadline: default move of %s is invalid: %w", pid, err)
			}
			payloadJSON, err := json.Marshal(payload)
			if err != nil {
				return fmt.Errorf("phase deadline: marshal default move: %w", err)
			}
			if _, err := tx.InsertSimultaneousCommit(ctx, store.SimultaneousCommit{
				SessionID: sessionID,
				PhaseID:   phaseID,
				PlayerID:  playerID,
				Payload:   payloadJSON,
				FromTimer: true,
			}); err != nil {
				return err
			}
		}
		if commits, err = tx.ListSimultaneousCommits(ctx, sessionID, phaseID); err != nil {
			return err
		}
		return svc.revealInTx(ctx, tx, session, game, state, order, phaseID, commits, opts.endedBy, &out)
	}); err != nil {
		return MoveResult{}, phaseTxError(err, opts)
	}
	return svc.afterPhase(ctx, c, out)
}

// PhaseView is a viewer's view of the phase a session is in: the public
// status plus, for a player who committed, their own move.
type PhaseView struct {
	PhaseStatus
	// OwnMove is the viewer's own committed move, for a client that
	// reconnects mid-phase. Nobody else's move is ever included.
	OwnMove map[string]any `json:"own_move,omitempty"`
}

// PhaseFor returns viewer's view of the simultaneous phase session is in,
// or nil when it is not in one (or is finished). state is session's state.
func (svc *Service) PhaseFor(ctx context.Context, session store.GameSession, state engine.GameState, viewer uuid.UUID) (*PhaseView, error) {
	if session.FinishedAt != nil {
		return nil, nil
	}
	game, err := svc.registry.Get(session.GameID)
	if err != nil {
		return nil, nil
	}
	order := engine.SimultaneousPlayers(game, state)
	if len(order) == 0 {
		return nil, nil
	}
	commits, err := svc.store.ListSimultaneousCommits(ctx, session.ID, session.MoveCount)
	if err != nil {
		return nil, fmt.Errorf("PhaseFor: %w", err)
	}
	view := &PhaseView{PhaseStatus: *phaseStatus(order, session.MoveCount, commits)}
	for _, c := range commits {
		if c.PlayerID != viewer {
			continue
		}
		if err := json.Unmarshal(c.Payload, &view.OwnMove); err != nil {
			return nil, fmt.Errorf("PhaseFor: decode own move: %w", err)
		}
	}
	return view, nil
}

// broadcastCommit tells the room who committed and who is still pending.
func (svc *Service) broadcastCommit(ctx context.Context, hub *ws.Hub, result MoveResult) {
	if result.Phase == nil {
		return
	}
	hub.Broadcast(ctx, result.Session.RoomID, ws.Event{
		Type: ws.EventSimultaneousCommit,
		Payload: CommitEvent{
			SessionID: result.Session.ID,
			PlayerID:  *result.CommittedBy,
			Phase:     *result.Phase,
		},
	})
}

// FireBots wakes the bots on the move after result: the player on the move
// in a turn-based state, or every bot of a simultaneous phase that has not
// committed yet. It does nothing when the game is over or the call only
// committed a move to a phase that still waits.
func (svc *Service) FireBots(ctx context.Context, hub *ws.Hub, result MoveResult) {
	if result.IsOver || result.CommittedBy != nil {
		return
	}
	svc.fireBots(ctx, hub, result.Session, result.State)
}

// fireBots wakes the bot or bots on the move in state, session's state.
func (svc *Service) fireBots(ctx context.Context, hub *ws.Hub, session store.GameSession, state engine.GameState) {
	if game, err := svc.registry.Get(session.GameID); err == nil {
		if order := engine.SimultaneousPlayers(game, state); len(order) > 0 {
			svc.firePhaseBots(ctx, hub, session.ID, session.MoveCount, order)
			return
		}
	}
	current, err := uuid.Parse(string(state.CurrentPlayerID))
	if err != nil {
		return
	}
	svc.MaybeFireBot(ctx, hub, session.ID, current)
}

// firePhaseBots fires every player of the phase at phaseID who has not
// committed; MaybeFireBot skips the humans. Bot turns of one session run one
// at a time (botTurns), so the bots after the first are replayed through
// WakeBot as each one finishes.
func (svc *Service) firePhaseBots(ctx context.Context, hub *ws.Hub, sessionID uuid.UUID, phaseID int, order []engine.PlayerID) {
	commits, err := svc.store.ListSimultaneousCommits(ctx, sessionID, phaseID)
	if err != nil {
		// Nothing else wakes the phase's bots: try again shortly. The wake
		// re-reads the session, so a phase that moved on makes it a no-op.
		svc.log.ErrorContext(ctx, "simultaneous: list commits", "session_id", sessionID, "error", err)
		wakeCtx := context.WithoutCancel(ctx)
		time.AfterFunc(botTurnRetryDelay, func() { svc.WakeBot(wakeCtx, hub, sessionID) })
		return
	}
	for _, pid := range order {
		if hasCommit(commits, pid) {
			continue
		}
		id, err := uuid.Parse(string(pid))
		if err != nil {
			continue
		}
		svc.MaybeFireBot(ctx, hub, sessionID, id)
	}
}
