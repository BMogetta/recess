package consumer

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/shared/events"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

type countingProcessor struct{ calls atomic.Int64 }

func (p *countingProcessor) ProcessGameFinished(context.Context, events.GameSessionFinished) error {
	p.calls.Add(1)
	return nil
}

// The game.session.finished consumer runs as rating-service, fed by
// game-server.
func TestConsumer_RunsAsRatingServiceACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "rating-service")
	game := acl.AddUser(t, "game-server")
	proc := &countingProcessor{}
	c := New(acl.Client(t), proc, slog.New(slog.DiscardHandler), "c1")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	select {
	case <-c.Worker().Started():
	case <-done:
		t.Fatal("consumer stopped before starting (group create refused?)")
	}

	evt := events.GameSessionFinished{
		Meta:      events.Meta{EventID: uuid.NewString(), OccurredAt: time.Now(), Version: 1},
		SessionID: uuid.NewString(),
		Players:   []events.SessionPlayer{{PlayerID: uuid.NewString()}, {PlayerID: uuid.NewString()}},
	}
	if _, err := streams.NewProducer(game.Client(t)).Publish(ctx, streamGameSessionFinished, evt); err != nil {
		t.Fatalf("publish game.session.finished as game-server: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for proc.calls.Load() < 1 {
		if time.Now().After(deadline) {
			t.Fatal("game.session.finished not processed")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := c.Worker().DeadLetters(ctx, 10); err != nil {
		t.Fatalf("dead letters: %v", err)
	}

	cancel()
	<-done
	acl.AssertNoDenials(t)
	game.AssertNoDenials(t)
}
