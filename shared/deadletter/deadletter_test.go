package deadletter_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/shared/deadletter"
	deadletterv1 "github.com/recess/shared/proto/deadletter/v1"
	"github.com/recess/shared/streams"
)

type fakeStream struct {
	name     string
	dls      []streams.DeadLetter
	replayed []string
	removed  []string
	replay   error
}

func (f *fakeStream) Stream() string { return f.name }
func (f *fakeStream) DeadLetters(_ context.Context, limit int) ([]streams.DeadLetter, error) {
	return f.dls[:min(limit, len(f.dls))], nil
}
func (f *fakeStream) ReplayDeadLetter(_ context.Context, id string) error {
	if !f.has(id) {
		return streams.ErrDeadLetterNotFound
	}
	f.replayed = append(f.replayed, id)
	return f.replay
}
func (f *fakeStream) DiscardDeadLetter(_ context.Context, id string) error {
	if !f.has(id) {
		return streams.ErrDeadLetterNotFound
	}
	f.removed = append(f.removed, id)
	return nil
}
func (f *fakeStream) has(id string) bool {
	for _, dl := range f.dls {
		if dl.ID == id {
			return true
		}
	}
	return false
}

type fakeQueue struct {
	name    string
	tasks   []deadletter.ArchivedTask
	ran     []string
	deleted []string
}

func (f *fakeQueue) Queue() string { return f.name }
func (f *fakeQueue) Archived(limit int) ([]deadletter.ArchivedTask, error) {
	return f.tasks[:min(limit, len(f.tasks))], nil
}
func (f *fakeQueue) Run(id string) error {
	if !f.has(id) {
		return deadletter.ErrTaskNotFound
	}
	f.ran = append(f.ran, id)
	return nil
}
func (f *fakeQueue) Delete(id string) error {
	if !f.has(id) {
		return deadletter.ErrTaskNotFound
	}
	f.deleted = append(f.deleted, id)
	return nil
}
func (f *fakeQueue) has(id string) bool {
	for _, t := range f.tasks {
		if t.ID == id {
			return true
		}
	}
	return false
}

var failedAt = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func newServer() (*deadletter.Server, *fakeStream, *fakeQueue) {
	st := &fakeStream{name: "player.banned", dls: []streams.DeadLetter{
		{ID: "2-0", Error: "db down", Attempts: 5, FailedAt: failedAt, Payload: []byte(`{"player_id":"p"}`)},
	}}
	q := &fakeQueue{name: "q", tasks: []deadletter.ArchivedTask{
		{ID: "new", Type: "audit:record", Error: "e2", Retried: 3, FailedAt: failedAt},
		{ID: "old", Type: "audit:record", Error: "e1", Retried: 25, FailedAt: failedAt.Add(-time.Hour)},
	}}
	empty := &fakeQueue{name: "empty"}
	return deadletter.NewServer([]deadletter.StreamSource{st}, []deadletter.TaskQueue{q, empty}), st, q
}

func streamSrc(name string) *deadletterv1.Source {
	return &deadletterv1.Source{Kind: deadletterv1.Kind_KIND_STREAM, Name: name}
}

func taskSrc(name string) *deadletterv1.Source {
	return &deadletterv1.Source{Kind: deadletterv1.Kind_KIND_TASK, Name: name}
}

func TestList_StreamsAndArchivedTasks(t *testing.T) {
	srv, _, _ := newServer()
	resp, err := srv.ListDeadLetters(context.Background(), &deadletterv1.ListDeadLettersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Sources) != 3 {
		t.Fatalf("sources %v, want the stream and both queues (also the empty one)", resp.Sources)
	}
	if len(resp.DeadLetters) != 3 {
		t.Fatalf("got %d dead letters, want the stream entry and two archived tasks", len(resp.DeadLetters))
	}
	s := resp.DeadLetters[0]
	if s.Source.Kind != deadletterv1.Kind_KIND_STREAM || s.Type != "player.banned" || s.Error != "db down" ||
		s.Attempts != 5 || s.FailedAtUnixMs != failedAt.UnixMilli() || s.Payload != `{"player_id":"p"}` {
		t.Fatalf("stream dead letter: %v", s)
	}
	if resp.DeadLetters[1].Id != "new" || resp.DeadLetters[2].Id != "old" {
		t.Fatalf("tasks out of order: %v, %v", resp.DeadLetters[1].Id, resp.DeadLetters[2].Id)
	}
	if task := resp.DeadLetters[2]; task.Type != "audit:record" || task.Error != "e1" || task.Attempts != 25 {
		t.Fatalf("task dead letter: %v", task)
	}
}

func TestList_CutsLongPayloads(t *testing.T) {
	st := &fakeStream{name: "ev", dls: []streams.DeadLetter{{ID: "1-0", Payload: []byte(strings.Repeat("é", 5000))}}}
	srv := deadletter.NewServer([]deadletter.StreamSource{st}, nil)
	resp, err := srv.ListDeadLetters(context.Background(), &deadletterv1.ListDeadLettersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	p := resp.DeadLetters[0].Payload
	if len(p) > 4<<10+len("…") || !strings.HasSuffix(p, "…") || strings.ContainsRune(p, '�') {
		t.Fatalf("payload not cut on a rune boundary: %d bytes", len(p))
	}
}

func TestReplay_StreamAndTask(t *testing.T) {
	srv, st, insp := newServer()
	ctx := context.Background()
	if _, err := srv.ReplayDeadLetter(ctx, &deadletterv1.ReplayDeadLetterRequest{Source: streamSrc("player.banned"), Id: "2-0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.ReplayDeadLetter(ctx, &deadletterv1.ReplayDeadLetterRequest{Source: taskSrc("q"), Id: "new"}); err != nil {
		t.Fatal(err)
	}
	if len(st.replayed) != 1 || len(insp.ran) != 1 || insp.ran[0] != "new" {
		t.Fatalf("replayed %v, ran %v", st.replayed, insp.ran)
	}
}

func TestReplay_HandlerFailureIsFailedPrecondition(t *testing.T) {
	srv, st, _ := newServer()
	st.replay = fmt.Errorf("%w: still broken", streams.ErrReplayHandler)
	_, err := srv.ReplayDeadLetter(context.Background(), &deadletterv1.ReplayDeadLetterRequest{Source: streamSrc("player.banned"), Id: "2-0"})
	if status.Code(err) != codes.FailedPrecondition || !strings.Contains(err.Error(), "still broken") {
		t.Fatalf("got %v", err)
	}
}

// Only a failed handler is FailedPrecondition: a processed entry that could
// not be deleted, or Redis failing, must not read as "the handler failed".
func TestReplay_OtherStreamErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want codes.Code
	}{
		{fmt.Errorf("%w: xdel: timeout", streams.ErrReplayedNotDeleted), codes.DataLoss},
		{errors.New("xrange: connection refused"), codes.Unavailable},
	} {
		srv, st, _ := newServer()
		st.replay = tc.err
		_, err := srv.ReplayDeadLetter(context.Background(), &deadletterv1.ReplayDeadLetterRequest{Source: streamSrc("player.banned"), Id: "2-0"})
		if status.Code(err) != tc.want {
			t.Errorf("%v: got %v, want %s", tc.err, err, tc.want)
		}
	}
}

func TestDiscard_StreamAndTask(t *testing.T) {
	srv, st, insp := newServer()
	ctx := context.Background()
	if _, err := srv.DiscardDeadLetter(ctx, &deadletterv1.DiscardDeadLetterRequest{Source: streamSrc("player.banned"), Id: "2-0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.DiscardDeadLetter(ctx, &deadletterv1.DiscardDeadLetterRequest{Source: taskSrc("q"), Id: "old"}); err != nil {
		t.Fatal(err)
	}
	if len(st.removed) != 1 || len(insp.deleted) != 1 || insp.deleted[0] != "old" {
		t.Fatalf("removed %v, deleted %v", st.removed, insp.deleted)
	}
}

func TestActions_RefuseWhatIsNotADeadLetterOfThisService(t *testing.T) {
	srv, _, insp := newServer()
	ctx := context.Background()
	cases := []struct {
		name string
		src  *deadletterv1.Source
		id   string
		want codes.Code
	}{
		{"unknown task", taskSrc("q"), "nope", codes.NotFound},
		{"unknown stream entry", streamSrc("player.banned"), "9-9", codes.NotFound},
		{"queue of another service", taskSrc("game"), "new", codes.InvalidArgument},
		{"stream of another service", streamSrc("game.session.finished"), "2-0", codes.InvalidArgument},
		{"no kind", &deadletterv1.Source{Name: "q"}, "new", codes.InvalidArgument},
		{"no id", taskSrc("q"), "", codes.InvalidArgument},
	}
	for _, tc := range cases {
		_, rerr := srv.ReplayDeadLetter(ctx, &deadletterv1.ReplayDeadLetterRequest{Source: tc.src, Id: tc.id})
		_, derr := srv.DiscardDeadLetter(ctx, &deadletterv1.DiscardDeadLetterRequest{Source: tc.src, Id: tc.id})
		if status.Code(rerr) != tc.want || status.Code(derr) != tc.want {
			t.Errorf("%s: replay %v, discard %v, want %s", tc.name, rerr, derr, tc.want)
		}
	}
	if len(insp.ran) != 0 || len(insp.deleted) != 0 {
		t.Fatalf("a refused action reached Asynq: ran %v, deleted %v", insp.ran, insp.deleted)
	}
}

func TestLocalClient_DelegatesToServer(t *testing.T) {
	srv, st, _ := newServer()
	c := deadletter.LocalClient(srv)
	resp, err := c.ListDeadLetters(context.Background(), &deadletterv1.ListDeadLettersRequest{})
	if err != nil || len(resp.DeadLetters) != 3 {
		t.Fatalf("list: %v %v", resp, err)
	}
	if _, err := c.DiscardDeadLetter(context.Background(), &deadletterv1.DiscardDeadLetterRequest{Source: streamSrc("player.banned"), Id: "2-0"}); err != nil || len(st.removed) != 1 {
		t.Fatalf("discard: %v", err)
	}
}
