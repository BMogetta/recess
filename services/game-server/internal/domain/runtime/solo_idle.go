package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

// DefaultSoloIdleExpiry is how long a solo session may go without a move
// before the platform ends it (SOLO_IDLE_EXPIRY).
const DefaultSoloIdleExpiry = 24 * time.Hour

// soloIdleCheckInterval is how often RunSoloIdleExpiry looks for idle solo
// sessions. A run ends at most this long after its expiry, which is
// nothing next to a 24 hour idle time.
const soloIdleCheckInterval = 5 * time.Minute

// soloIdleBatch bounds the sessions ended per pass, so one pass never holds
// the loop for long; the rest wait for the next tick.
const soloIdleBatch = 100

// errSoloNotIdle aborts an idle expiry whose session got a move, or was
// finished elsewhere, after it was listed.
var errSoloNotIdle = errors.New("solo session no longer idle")

// RunSoloIdleExpiry ends every unfinished solo session whose last move is
// older than idle, as a defeat with the game's SoloAbandonedResult. It
// blocks until ctx is cancelled. Safe on every replica: each finish is one
// compare-and-set on the session row (store.FinishIdleSoloSession) in the
// same transaction as the result and the outboxed event, so a session is
// ended once whoever gets there first.
func (svc *Service) RunSoloIdleExpiry(ctx context.Context, hub *ws.Hub, idle time.Duration) {
	interval := min(soloIdleCheckInterval, idle)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		n, err := svc.ExpireIdleSoloSessions(ctx, hub, idle)
		if err != nil {
			svc.log.ErrorContext(ctx, "solo idle expiry: pass failed", "error", err)
		} else if n > 0 {
			svc.log.InfoContext(ctx, "solo idle expiry: ended idle solo sessions", "count", n)
		}
	}
}

// ExpireIdleSoloSessions runs one pass of the idle expiry and returns how
// many sessions it ended. A session another replica ended first, or that
// got a move since it was listed, is skipped without error.
func (svc *Service) ExpireIdleSoloSessions(ctx context.Context, hub *ws.Hub, idle time.Duration) (int, error) {
	cutoff := time.Now().Add(-idle)
	sessions, err := svc.store.ListIdleSoloSessions(ctx, cutoff, soloIdleBatch)
	if err != nil {
		return 0, fmt.Errorf("list idle solo sessions: %w", err)
	}
	ended := 0
	for _, s := range sessions {
		if ctx.Err() != nil {
			return ended, ctx.Err()
		}
		ok, err := svc.expireIdleSolo(ctx, hub, s, cutoff)
		if err != nil {
			svc.log.ErrorContext(ctx, "solo idle expiry: end session", "session_id", s.ID, "error", err)
			continue
		}
		if ok {
			ended++
		}
	}
	return ended, nil
}

// expireIdleSolo ends one idle solo session: the finish, the team result
// (the game's SoloAbandonedResult, ended_by timeout, the player's
// cooperative outcome) and game.session.finished commit together, then the
// room is finished and game_over is broadcast, like every other finish
// path. It reports false when the session was no longer idle.
func (svc *Service) expireIdleSolo(ctx context.Context, hub *ws.Hub, listed store.GameSession, cutoff time.Time) (bool, error) {
	// A finish half done when the loop stops would leave the session
	// finished without its room status, events or broadcast.
	ctx = context.WithoutCancel(ctx)

	var (
		outboxID uuid.UUID
		session  store.GameSession
		state    engine.GameState
		players  []store.RoomPlayer
		team     engine.TeamResult
	)
	if err := svc.store.WithTx(ctx, func(tx store.Store) error {
		ok, err := tx.FinishIdleSoloSession(ctx, listed.ID, cutoff)
		if err != nil {
			return err
		}
		if !ok {
			return errSoloNotIdle
		}
		// Read under the row lock: the state is final now, since a move
		// needs an unfinished session.
		session, err = tx.GetGameSession(ctx, listed.ID)
		if err != nil {
			return fmt.Errorf("reload session: %w", err)
		}
		// The run ends whatever happens below: a state that does not decode
		// or a game removed from the registry records a bare defeat, so no
		// session keeps its player in an active game, or the batch, forever.
		team = engine.TeamResult{Outcome: engine.TeamDefeat}
		game, gameErr := svc.registry.Get(session.GameID)
		switch {
		case json.Unmarshal(session.State, &state) != nil:
			svc.log.ErrorContext(ctx, "solo idle expiry: state does not decode, recording a bare defeat", "session_id", session.ID)
		case gameErr != nil:
			svc.log.ErrorContext(ctx, "solo idle expiry: game not registered, recording a bare defeat", "game_id", session.GameID, "session_id", session.ID)
		default:
			team = soloAbandonedResult(game, state)
		}
		players, err = tx.ListRoomPlayers(ctx, session.RoomID)
		if err != nil {
			return fmt.Errorf("list room players: %w", err)
		}
		resultPlayers := make([]store.GameResultPlayer, len(players))
		for i, p := range players {
			resultPlayers[i] = store.GameResultPlayer{PlayerID: p.PlayerID, Seat: p.Seat, Outcome: store.OutcomeCooperative}
		}
		gameResult, err := tx.CreateGameResult(ctx, store.CreateGameResultParams{
			SessionID: session.ID,
			GameID:    session.GameID,
			EndedBy:   store.EndedByTimeout,
			Players:   resultPlayers,
			Team:      storeTeam(&team),
		})
		if err != nil {
			return fmt.Errorf("create game result: %w", err)
		}
		outboxID, err = enqueueGameFinished(ctx, tx, session, players, gameResult, resultPlayers, nil)
		return err
	}); err != nil {
		if errors.Is(err, errSoloNotIdle) {
			return false, nil
		}
		return false, err
	}

	// Outside the transaction: a failed statement aborts a Postgres
	// transaction, and a stale room status must not undo the finish.
	if err := svc.store.UpdateRoomStatus(ctx, session.RoomID, store.RoomStatusFinished); err != nil {
		svc.log.ErrorContext(ctx, "solo idle expiry: finish room", "room_id", session.RoomID, "error", err)
	}
	svc.ReleaseRoomBots(session.RoomID)
	if svc.timer != nil {
		svc.timer.Cancel(session)
		svc.timer.CancelReady(session.ID)
	}
	svc.relayOutboxEvent(ctx, outboxID)

	result := &engine.Result{
		Status:  engine.ResultCooperative,
		EndedBy: string(store.EndedByTimeout),
		Team:    &team,
	}
	if svc.events != nil {
		svc.events.Append(ctx, session.ID, events.TypeGameOver, nil, map[string]any{
			"winner_id": nil,
			"status":    engine.ResultCooperative,
			"ended_by":  store.EndedByTimeout,
			"team":      team,
		})
		svc.events.Persist(ctx, session.ID)
	}
	// Through BroadcastMove, like a surrender: an open game page replaces
	// its cached session with the payload, so it needs the final state
	// (filtered per viewer) to show the defeat.
	if hub != nil {
		svc.BroadcastMove(ctx, hub, MoveResult{Session: session, State: state, IsOver: true, Result: result}, ws.EventGameOver, players)
	}
	svc.log.InfoContext(ctx, "solo idle expiry: ended session", "session_id", session.ID, "game_id", session.GameID, "last_move_at", session.LastMoveAt)
	return true, nil
}
