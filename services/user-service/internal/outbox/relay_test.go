package outbox

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/recess/services/user-service/internal/store"
)

type fakeStore struct {
	pending []store.OutboxTask
	failed  int
	marked  []uuid.UUID
}

func (f *fakeStore) RelayOutboxTasks(_ context.Context, ids []uuid.UUID, _ int, enqueue func(store.OutboxTask) error) (int, error) {
	n := 0
	for _, t := range f.pending {
		if len(ids) > 0 && t.EventID != ids[0] {
			continue
		}
		if err := enqueue(t); err != nil {
			f.failed++
			break
		}
		f.marked = append(f.marked, t.EventID)
		n++
	}
	return n, nil
}

func (f *fakeStore) PruneOutboxTasks(context.Context, time.Duration) (int, error) { return 0, nil }

type fakeEnqueuer struct {
	err   error
	tasks []*asynq.Task
	opts  [][]asynq.Option
}

func (f *fakeEnqueuer) EnqueueContext(_ context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	f.tasks = append(f.tasks, task)
	f.opts = append(f.opts, opts)
	return &asynq.TaskInfo{}, f.err
}

func newTask() store.OutboxTask {
	return store.OutboxTask{EventID: uuid.New(), TaskType: "notification:achievement-unlocked", Queue: "notification", Payload: []byte(`{}`)}
}

func TestRelay_EnqueuesWithEventIDAsTaskID(t *testing.T) {
	task := newTask()
	st := &fakeStore{pending: []store.OutboxTask{task}}
	enq := &fakeEnqueuer{}
	r := NewRelay(st, enq, slog.Default())

	r.Relay(context.Background(), []uuid.UUID{task.EventID})

	if len(st.marked) != 1 || len(enq.tasks) != 1 {
		t.Fatalf("marked=%d enqueued=%d, want 1 and 1", len(st.marked), len(enq.tasks))
	}
	if enq.tasks[0].Type() != task.TaskType {
		t.Errorf("task type %s, want %s", enq.tasks[0].Type(), task.TaskType)
	}
	var taskID, queue string
	for _, o := range enq.opts[0] {
		switch o.Type() {
		case asynq.TaskIDOpt:
			taskID = o.Value().(string)
		case asynq.QueueOpt:
			queue = o.Value().(string)
		}
	}
	if taskID != task.EventID.String() || queue != task.Queue {
		t.Errorf("task id %q queue %q, want %q and %q", taskID, queue, task.EventID, task.Queue)
	}
}

// A task enqueued by an attempt whose "published" mark did not commit comes
// back as a task ID conflict; it must count as delivered, not as a failure.
func TestRelay_TaskIDConflictCountsAsPublished(t *testing.T) {
	st := &fakeStore{pending: []store.OutboxTask{newTask()}}
	r := NewRelay(st, &fakeEnqueuer{err: asynq.ErrTaskIDConflict}, slog.Default())

	n, err := r.RelayPending(context.Background())
	if err != nil || n != 1 || st.failed != 0 {
		t.Errorf("n=%d failed=%d err=%v, want the conflict treated as published", n, st.failed, err)
	}
}

func TestRelay_EnqueueFailureLeavesTaskPending(t *testing.T) {
	st := &fakeStore{pending: []store.OutboxTask{newTask()}}
	r := NewRelay(st, &fakeEnqueuer{err: errors.New("redis down")}, slog.Default())

	n, _ := r.RelayPending(context.Background())
	if n != 0 || st.failed != 1 || len(st.marked) != 0 {
		t.Errorf("n=%d failed=%d marked=%d, want the task left pending", n, st.failed, len(st.marked))
	}
}
