package asynqarchive_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"github.com/recess/shared/deadletter"
	"github.com/recess/shared/deadletter/asynqarchive"
)

type fakeInspector struct {
	tasks   map[string]*asynq.TaskInfo // queue "q"
	listErr error
	runErr  error
	ran     []string
	deleted []string
	// archive, when set, is the archived set in asynq's page order (oldest
	// first); ListArchivedTasks pages through it.
	archive []*asynq.TaskInfo
}

func (f *fakeInspector) GetQueueInfo(string) (*asynq.QueueInfo, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.archive != nil {
		return &asynq.QueueInfo{Archived: len(f.archive)}, nil
	}
	n := 0
	for _, t := range f.tasks {
		if t.State == asynq.TaskStateArchived {
			n++
		}
	}
	return &asynq.QueueInfo{Archived: n}, nil
}

func (f *fakeInspector) ListArchivedTasks(queue string, opts ...asynq.ListOption) ([]*asynq.TaskInfo, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.archive != nil {
		size, page := 30, 1
		// asynq's option types are unexported: tell them apart by name.
		for _, o := range opts {
			n := int(reflect.ValueOf(o).Int())
			switch fmt.Sprintf("%T", o) {
			case "asynq.pageSizeOpt":
				size = n
			case "asynq.pageNumOpt":
				page = n
			}
		}
		lo := min((page-1)*size, len(f.archive))
		hi := min(lo+size, len(f.archive))
		return f.archive[lo:hi], nil
	}
	var out []*asynq.TaskInfo
	for _, t := range f.tasks {
		if t.State == asynq.TaskStateArchived && t.Queue == queue {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeInspector) GetTaskInfo(queue, id string) (*asynq.TaskInfo, error) {
	if t, ok := f.tasks[id]; ok && t.Queue == queue {
		return t, nil
	}
	return nil, asynq.ErrTaskNotFound
}

func (f *fakeInspector) RunTask(_, id string) error {
	if f.runErr != nil {
		// A concurrent replay moved the task out of the archive first.
		f.tasks[id].State = asynq.TaskStatePending
		return f.runErr
	}
	f.ran = append(f.ran, id)
	return nil
}
func (f *fakeInspector) DeleteTask(_, id string) error { f.deleted = append(f.deleted, id); return nil }

var t0 = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func newInspector() *fakeInspector {
	return &fakeInspector{tasks: map[string]*asynq.TaskInfo{
		"old":     {ID: "old", Queue: "q", Type: "audit:record", State: asynq.TaskStateArchived, LastErr: "e1", Retried: 25, LastFailedAt: t0.Add(-time.Hour), Payload: []byte(`{}`)},
		"new":     {ID: "new", Queue: "q", Type: "audit:record", State: asynq.TaskStateArchived, LastErr: "e2", Retried: 3, LastFailedAt: t0},
		"pending": {ID: "pending", Queue: "q", Type: "audit:record", State: asynq.TaskStatePending},
	}}
}

func TestArchived_NewestFirstWithFields(t *testing.T) {
	q := asynqarchive.New(newInspector(), "q")
	tasks, err := q.Archived(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 || tasks[0].ID != "new" || tasks[1].ID != "old" {
		t.Fatalf("got %+v", tasks)
	}
	if o := tasks[1]; o.Type != "audit:record" || o.Error != "e1" || o.Retried != 25 || !o.FailedAt.Equal(t0.Add(-time.Hour)) || string(o.Payload) != `{}` {
		t.Fatalf("fields: %+v", o)
	}
}

func TestArchived_UnknownQueueIsEmpty(t *testing.T) {
	insp := newInspector()
	insp.listErr = asynq.ErrQueueNotFound
	tasks, err := asynqarchive.New(insp, "q").Archived(10)
	if err != nil || len(tasks) != 0 {
		t.Fatalf("got %v, %v", tasks, err)
	}
}

func TestRunAndDelete_OnlyArchivedTasks(t *testing.T) {
	insp := newInspector()
	q := asynqarchive.New(insp, "q")
	if err := q.Run("new"); err != nil {
		t.Fatal(err)
	}
	if err := q.Delete("old"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"pending", "missing"} {
		if err := q.Run(id); !errors.Is(err, deadletter.ErrTaskNotFound) {
			t.Fatalf("run %s: %v", id, err)
		}
		if err := q.Delete(id); !errors.Is(err, deadletter.ErrTaskNotFound) {
			t.Fatalf("delete %s: %v", id, err)
		}
	}
	if len(insp.ran) != 1 || insp.ran[0] != "new" || len(insp.deleted) != 1 || insp.deleted[0] != "old" {
		t.Fatalf("ran %v, deleted %v", insp.ran, insp.deleted)
	}
}

// Asynq pages the archive oldest first: with more archived tasks than the
// limit, the newest ones must still be listed.
func TestArchived_NewestEvenPastOnePage(t *testing.T) {
	insp := &fakeInspector{}
	for i := range 250 {
		insp.archive = append(insp.archive, &asynq.TaskInfo{
			ID: fmt.Sprintf("t%03d", i), Queue: "q", State: asynq.TaskStateArchived,
			LastFailedAt: t0.Add(time.Duration(i) * time.Minute),
		})
	}
	tasks, err := asynqarchive.New(insp, "q").Archived(100)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 100 || tasks[0].ID != "t249" || tasks[99].ID != "t150" {
		t.Fatalf("got %d tasks, first %s, last %s", len(tasks), tasks[0].ID, tasks[len(tasks)-1].ID)
	}
}

// Another admin replayed the task between the archive check and the run.
func TestRun_TaskThatLeftTheArchiveIsNotFound(t *testing.T) {
	insp := newInspector()
	insp.runErr = errors.New("FAILED_PRECONDITION: task is already pending")
	q := asynqarchive.New(insp, "q")
	if err := q.Run("new"); !errors.Is(err, deadletter.ErrTaskNotFound) {
		t.Fatalf("got %v", err)
	}
}
