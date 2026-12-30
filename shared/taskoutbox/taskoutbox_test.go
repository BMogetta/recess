package taskoutbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/taskoutbox"
	"github.com/recess/shared/testutil"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := testutil.NewTestDB(t, testutil.MigrationInitial, testutil.MigrationAdmin, testutil.MigrationAuditTrail)
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func published(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) bool {
	t.Helper()
	var ok bool
	if err := pool.QueryRow(context.Background(),
		`SELECT published_at IS NOT NULL FROM task_outbox WHERE event_id = $1`, id).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

type failingEnqueuer struct{}

func (failingEnqueuer) EnqueueContext(context.Context, *asynq.Task, ...asynq.Option) (*asynq.TaskInfo, error) {
	return nil, errors.New("broker down")
}

// Each relay claims only its producer's rows; enqueued tasks are marked
// published under their event_id, and a broker failure leaves them pending
// for the next run.
func TestRelay_PerProducer(t *testing.T) {
	ctx := context.Background()
	pool := newPool(t)
	mr := miniredis.RunT(t)
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	mine := taskoutbox.Task{EventID: uuid.New(), TaskType: "audit:record", Queue: "user", Payload: []byte(`{"a":1}`)}
	theirs := taskoutbox.Task{EventID: uuid.New(), TaskType: "audit:record", Queue: "user", Payload: []byte(`{"b":2}`)}
	if err := taskoutbox.Insert(ctx, pool, "game-server", mine); err != nil {
		t.Fatal(err)
	}
	if err := taskoutbox.Insert(ctx, pool, "chat-service", theirs); err != nil {
		t.Fatal(err)
	}

	down := taskoutbox.NewRelay(taskoutbox.NewPG(pool, "game-server"), failingEnqueuer{}, slog.Default())
	if n, err := down.RelayPending(ctx); err != nil || n != 0 {
		t.Fatalf("relay with the broker down: n=%d err=%v", n, err)
	}
	if published(t, pool, mine.EventID) {
		t.Fatal("a failed enqueue must leave the task pending")
	}

	relay := taskoutbox.NewRelay(taskoutbox.NewPG(pool, "game-server"), client, slog.Default())
	if n, err := relay.RelayPending(ctx); err != nil || n != 1 {
		t.Fatalf("relay: n=%d err=%v, want 1 task", n, err)
	}
	if !published(t, pool, mine.EventID) {
		t.Fatal("game-server task should be published")
	}
	if published(t, pool, theirs.EventID) {
		t.Fatal("game-server relay must not claim chat-service's task")
	}

	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: mr.Addr()})
	t.Cleanup(func() { _ = inspector.Close() })
	info, err := inspector.GetTaskInfo("user", mine.EventID.String())
	if err != nil {
		t.Fatalf("task not in the user queue under its event_id: %v", err)
	}
	var payload map[string]int
	if err := json.Unmarshal(info.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if info.Type != "audit:record" || payload["a"] != 1 {
		t.Fatalf("unexpected task: %s %s", info.Type, info.Payload)
	}

	// The fast path for an already published task is a no-op.
	relay.Relay(ctx, mine.EventID)
	if n, _ := relay.RelayPending(ctx); n != 0 {
		t.Fatalf("nothing left to relay, got %d", n)
	}
}
