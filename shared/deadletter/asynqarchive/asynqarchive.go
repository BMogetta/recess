// Package asynqarchive exposes one Asynq queue's archived tasks as a
// deadletter.TaskQueue. It lives apart from package deadletter so services
// without an Asynq server do not depend on Asynq.
package asynqarchive

import (
	"errors"
	"fmt"
	"sort"

	"github.com/hibiken/asynq"

	"github.com/recess/shared/deadletter"
)

// Inspector is the part of *asynq.Inspector the archive uses.
type Inspector interface {
	ListArchivedTasks(queue string, opts ...asynq.ListOption) ([]*asynq.TaskInfo, error)
	GetTaskInfo(queue, id string) (*asynq.TaskInfo, error)
	RunTask(queue, id string) error
	DeleteTask(queue, id string) error
}

// Queue is the archive of one Asynq queue.
type Queue struct {
	inspector Inspector
	queue     string
}

// New returns the archive of queue, read through inspector.
func New(inspector Inspector, queue string) *Queue {
	return &Queue{inspector: inspector, queue: queue}
}

// Queue returns the queue name.
func (q *Queue) Queue() string { return q.queue }

// Archived returns up to limit archived tasks, newest failure first.
func (q *Queue) Archived(limit int) ([]deadletter.ArchivedTask, error) {
	tasks, err := q.inspector.ListArchivedTasks(q.queue, asynq.PageSize(limit))
	if errors.Is(err, asynq.ErrQueueNotFound) {
		return nil, nil // no task was ever enqueued on it
	}
	if err != nil {
		return nil, fmt.Errorf("list archived %s: %w", q.queue, err)
	}
	out := make([]deadletter.ArchivedTask, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, deadletter.ArchivedTask{
			ID:       t.ID,
			Type:     t.Type,
			Error:    t.LastErr,
			Retried:  t.Retried,
			FailedAt: t.LastFailedAt,
			Payload:  t.Payload,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].FailedAt.After(out[j].FailedAt) })
	return out, nil
}

// Run moves an archived task back to pending.
func (q *Queue) Run(id string) error {
	if err := q.mustBeArchived(id); err != nil {
		return err
	}
	return q.wrap(q.inspector.RunTask(q.queue, id))
}

// Delete removes an archived task.
func (q *Queue) Delete(id string) error {
	if err := q.mustBeArchived(id); err != nil {
		return err
	}
	return q.wrap(q.inspector.DeleteTask(q.queue, id))
}

// mustBeArchived keeps a task ID from reaching a pending, scheduled or
// retrying task: only dead letters are run or deleted here.
func (q *Queue) mustBeArchived(id string) error {
	info, err := q.inspector.GetTaskInfo(q.queue, id)
	if err != nil {
		return q.wrap(err)
	}
	if info.State != asynq.TaskStateArchived {
		return deadletter.ErrTaskNotFound
	}
	return nil
}

func (q *Queue) wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, asynq.ErrTaskNotFound), errors.Is(err, asynq.ErrQueueNotFound):
		return deadletter.ErrTaskNotFound
	default:
		return fmt.Errorf("queue %s: %w", q.queue, err)
	}
}
