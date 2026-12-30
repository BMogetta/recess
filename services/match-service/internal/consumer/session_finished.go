package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/streams"
)

const streamGameSessionFinished = "game.session.finished"

// SessionClearer releases the in-session queue guard of a finished session.
type SessionClearer interface {
	ClearSession(ctx context.Context, sessionID string, playerIDs []uuid.UUID) error
}

// SessionFinishedConsumer reads game.session.finished (consumer group
// "match-service") so players of a finished ranked session can queue again.
// Clearing is idempotent, so redeliveries need no dedupe.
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

// Run blocks until ctx is cancelled.
func (c *SessionFinishedConsumer) Run(ctx context.Context) error {
	c.log.Info("match session consumer starting", "stream", streamGameSessionFinished, "group", consumerGroup)
	return c.worker.Run(ctx)
}

func (c *SessionFinishedConsumer) handle(ctx context.Context, payload []byte) error {
	var evt sharedevents.GameSessionFinished
	if err := json.Unmarshal(payload, &evt); err != nil {
		return fmt.Errorf("unmarshal GameSessionFinished: %w", err)
	}
	if evt.SessionID == "" {
		c.log.Error("match: game.session.finished without session_id, skipping", "event_id", evt.EventID)
		return nil
	}
	players := make([]uuid.UUID, 0, len(evt.Players))
	for _, sp := range evt.Players {
		id, err := uuid.Parse(sp.PlayerID)
		if err != nil {
			c.log.Error("match: invalid player_id in game.session.finished", "player_id", sp.PlayerID, "session_id", evt.SessionID)
			continue
		}
		players = append(players, id)
	}
	if err := c.clearer.ClearSession(ctx, evt.SessionID, players); err != nil {
		return fmt.Errorf("clear session %s: %w", evt.SessionID, err)
	}
	return nil
}
