package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
)

const streamGameSessionFinished = sharedevents.StreamGameSessionFinished

// SessionClearer releases the in-session queue guard of a finished session
// and keeps the players' no-show count.
type SessionClearer interface {
	ClearSession(ctx context.Context, sessionID string, playerIDs []uuid.UUID) error
	RecordNoShow(ctx context.Context, sessionID string, playerID uuid.UUID) (time.Duration, error)
	ResetNoShows(ctx context.Context, playerIDs []uuid.UUID) error
}

// SessionFinishedConsumer reads game.session.finished (consumer group
// "match-service") so players of a finished ranked session can queue again.
// For ranked sessions it also starts a no-show cooldown for each player who
// did not ready up (ended_by ready_timeout), and resets the no-show count of
// everyone in a ranked game that was played. Clearing and resetting are
// idempotent, and a redelivery of the latest counted no-show session counts
// nothing (a player is in one ranked session at a time, so redeliveries are
// of that session).
type SessionFinishedConsumer struct {
	worker  *streams.Worker
	clearer SessionClearer
	log     *slog.Logger
}

func NewSessionFinished(rdb *redis.Client, clearer SessionClearer, log *slog.Logger, consumerName string) *SessionFinishedConsumer {
	c := &SessionFinishedConsumer{clearer: clearer, log: log}
	c.worker = streams.NewWorker(
		rdb,
		streamGameSessionFinished,
		consumerGroup,
		consumerName,
		c.handle,
		streams.WithLogger(log),
	)
	return c
}

// Worker returns the stream worker, whose dead letters the admin tools
// list, replay and discard (shared/deadletter).
func (c *SessionFinishedConsumer) Worker() *streams.Worker { return c.worker }

// Run blocks until ctx is cancelled.
func (c *SessionFinishedConsumer) Run(ctx context.Context) error {
	c.log.InfoContext(ctx, "match session consumer starting", "stream", streamGameSessionFinished, "group", consumerGroup)
	return c.worker.Run(ctx)
}

func (c *SessionFinishedConsumer) handle(ctx context.Context, payload []byte) error {
	var evt sharedevents.GameSessionFinished
	if err := json.Unmarshal(payload, &evt); err != nil {
		return fmt.Errorf("unmarshal GameSessionFinished: %w", err)
	}
	if evt.SessionID == "" {
		c.log.ErrorContext(ctx, "match: game.session.finished without session_id, skipping", "event_id", evt.EventID)
		return nil
	}
	players := make([]uuid.UUID, 0, len(evt.Players))
	for _, sp := range evt.Players {
		id, err := uuid.Parse(sp.PlayerID)
		if err != nil {
			c.log.ErrorContext(ctx, "match: invalid player_id in game.session.finished", "player_id", sp.PlayerID, "session_id", evt.SessionID)
			continue
		}
		players = append(players, id)
	}
	// Before the guard is cleared, so a no-show cannot slip into the queue
	// between the two.
	if err := c.trackNoShows(ctx, evt); err != nil {
		return err
	}
	if err := c.clearer.ClearSession(ctx, evt.SessionID, players); err != nil {
		return fmt.Errorf("clear session %s: %w", evt.SessionID, err)
	}
	return nil
}

// trackNoShows applies the no-show rules of a ranked session. In a
// ready_timeout every player who did not ready up has outcome loss, or draw
// when nobody readied up; the ones who did are the winners. A player who
// surrendered during the ready check has outcome forfeit there, and did not
// play either: also a no-show. Other outcomes (a cooperative team, an abort)
// are never no-shows.
func (c *SessionFinishedConsumer) trackNoShows(ctx context.Context, evt sharedevents.GameSessionFinished) error {
	if evt.Mode != "ranked" {
		return nil
	}
	if evt.EndedBy == sharedevents.EndedByReadyTimeout {
		for _, sp := range evt.Players {
			if sp.Outcome != sharedevents.OutcomeLoss && sp.Outcome != sharedevents.OutcomeDraw &&
				sp.Outcome != sharedevents.OutcomeForfeit {
				continue
			}
			id, err := uuid.Parse(sp.PlayerID)
			if err != nil {
				continue
			}
			cooldown, err := c.clearer.RecordNoShow(ctx, evt.SessionID, id)
			if err != nil {
				return fmt.Errorf("record no-show %s: %w", id, err)
			}
			if cooldown > 0 {
				c.log.InfoContext(ctx, "match: no-show cooldown started", "player_id", id, "session_id", evt.SessionID, "cooldown", cooldown)
			}
		}
		return nil
	}
	if evt.Aborted() {
		return nil
	}
	var played []uuid.UUID
	for _, sp := range evt.Players {
		if id, err := uuid.Parse(sp.PlayerID); err == nil {
			played = append(played, id)
		}
	}
	if err := c.clearer.ResetNoShows(ctx, played); err != nil {
		return fmt.Errorf("reset no-shows: %w", err)
	}
	return nil
}
