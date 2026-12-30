package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/services/user-service/internal/store"
)

type outboxStore interface {
	RelayOutboxTasks(ctx context.Context, ids []uuid.UUID, limit int, enqueue func(store.OutboxTask) error) (int, error)
	PruneOutboxTasks(ctx context.Context, olderThan time.Duration) (int, error)
}

// An unlock task commits with the progress and survives a failed enqueue
// until a later relay succeeds; it is relayed exactly once after that.
func TestOutboxTask_CommitsWithProgressAndSurvivesEnqueueFailure(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	ob, ok := env.store.(outboxStore)
	if !ok {
		t.Fatal("store does not implement the outbox methods")
	}

	player := env.seedPlayer(t, "alice")
	task := store.OutboxTask{
		EventID:  uuid.New(),
		TaskType: "notification:achievement-unlocked",
		Queue:    "notification",
		Payload:  []byte(`{"player_id":"x"}`),
	}
	applied, err := env.store.ApplySessionAchievements(ctx, uuid.New(), player, func([]store.PlayerAchievement) (store.SessionAchievementWrites, error) {
		return store.SessionAchievementWrites{
			Updates: []store.AchievementUpdate{{Key: "games_played", Tier: 1, Progress: 1}},
			Tasks:   []store.OutboxTask{task},
		}, nil
	})
	if err != nil || !applied {
		t.Fatalf("apply: applied=%v err=%v", applied, err)
	}

	n, err := ob.RelayOutboxTasks(ctx, []uuid.UUID{task.EventID}, 1, func(store.OutboxTask) error {
		return errors.New("redis down")
	})
	if err != nil || n != 0 {
		t.Fatalf("failed relay: n=%d err=%v", n, err)
	}
	var attempts int
	var lastErr *string
	if err := env.pool.QueryRow(ctx,
		`SELECT attempts, last_error FROM users.task_outbox WHERE event_id = $1 AND published_at IS NULL`,
		task.EventID).Scan(&attempts, &lastErr); err != nil {
		t.Fatalf("task not pending after a failed enqueue: %v", err)
	}
	if attempts != 1 || lastErr == nil || *lastErr != "redis down" {
		t.Errorf("attempts=%d last_error=%v, want 1 and the enqueue error", attempts, lastErr)
	}

	var got []store.OutboxTask
	n, err = ob.RelayOutboxTasks(ctx, nil, 10, func(tk store.OutboxTask) error {
		got = append(got, tk)
		return nil
	})
	if err != nil || n != 1 || len(got) != 1 {
		t.Fatalf("retry relay: n=%d got=%d err=%v", n, len(got), err)
	}
	if got[0].EventID != task.EventID || got[0].TaskType != task.TaskType || got[0].Queue != task.Queue {
		t.Errorf("relayed %+v, want %+v", got[0], task)
	}

	n, err = ob.RelayOutboxTasks(ctx, nil, 10, func(store.OutboxTask) error {
		t.Error("published task relayed again")
		return nil
	})
	if err != nil || n != 0 {
		t.Fatalf("third relay: n=%d err=%v", n, err)
	}
}

// A compute error rolls back the whole session, outbox rows included.
func TestOutboxTask_RolledBackWithComputeError(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "bob")
	session := uuid.New()
	_, err := env.store.ApplySessionAchievements(ctx, session, player, func([]store.PlayerAchievement) (store.SessionAchievementWrites, error) {
		return store.SessionAchievementWrites{}, errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected the compute error")
	}

	var n int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM users.task_outbox`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("outbox has %d rows after a rolled-back session", n)
	}
	// The session was not marked applied, so the retry can still apply it.
	applied, err := env.store.ApplySessionAchievements(ctx, session, player, func([]store.PlayerAchievement) (store.SessionAchievementWrites, error) {
		return store.SessionAchievementWrites{}, nil
	})
	if err != nil || !applied {
		t.Errorf("retry after rollback: applied=%v err=%v", applied, err)
	}
}

// A task that keeps failing must not block newer tasks behind it.
func TestRelayOutboxTasks_FailingTaskDoesNotBlockOthers(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	ob := env.store.(outboxStore)

	player := env.seedPlayer(t, "dave")
	poison, good := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{poison, good} {
		task := store.OutboxTask{EventID: id, TaskType: "t", Queue: "q", Payload: []byte(`{}`)}
		if _, err := env.store.ApplySessionAchievements(ctx, uuid.New(), player, func([]store.PlayerAchievement) (store.SessionAchievementWrites, error) {
			return store.SessionAchievementWrites{Tasks: []store.OutboxTask{task}}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	enqueue := func(tk store.OutboxTask) error {
		if tk.EventID == poison {
			return errors.New("rejected")
		}
		return nil
	}

	// First run: the older poison task fails and stops the batch.
	if _, err := ob.RelayOutboxTasks(ctx, nil, 10, enqueue); err != nil {
		t.Fatal(err)
	}
	// Second run: the good task, with fewer attempts, goes first.
	n, err := ob.RelayOutboxTasks(ctx, nil, 10, enqueue)
	if err != nil || n != 1 {
		t.Fatalf("second relay: n=%d err=%v, want the good task published", n, err)
	}
}
