package streams_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/streams"
	"github.com/recess/shared/testutil"
)

// addDeadLetter writes a DLQ entry the way the worker does.
func addDeadLetter(t *testing.T, rdb *redis.Client, stream, group, payload string) string {
	t.Helper()
	id, err := rdb.XAdd(context.Background(), &redis.XAddArgs{
		Stream: stream + ".dlq",
		Values: map[string]any{
			"payload":     payload,
			"original_id": "1-0",
			"group":       group,
			"error":       "boom " + payload,
			"attempts":    5,
			"failed_at":   "2026-12-30T10:00:00Z",
		},
	}).Result()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDeadLetters_OnlyOwnGroupNewestFirst(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	w := streams.NewWorker(rdb, "ev", "svc-a", "c1", func(context.Context, []byte) error { return nil })

	first := addDeadLetter(t, rdb, "ev", "svc-a", `{"n":1}`)
	addDeadLetter(t, rdb, "ev", "svc-b", `{"n":2}`)
	third := addDeadLetter(t, rdb, "ev", "svc-a", `{"n":3}`)

	dls, err := w.DeadLetters(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(dls) != 2 || dls[0].ID != third || dls[1].ID != first {
		t.Fatalf("got %+v, want svc-a entries newest first", dls)
	}
	dl := dls[0]
	if dl.Error != `boom {"n":3}` || dl.Attempts != 5 || string(dl.Payload) != `{"n":3}` || dl.OriginalID != "1-0" {
		t.Fatalf("fields not decoded: %+v", dl)
	}
	if !dl.FailedAt.Equal(time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("failed_at: %v", dl.FailedAt)
	}

	if dls, _ := w.DeadLetters(context.Background(), 1); len(dls) != 1 || dls[0].ID != third {
		t.Fatalf("limit not applied: %+v", dls)
	}
}

func TestDeadLetters_ScansPastOtherGroups(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	w := streams.NewWorker(rdb, "ev", "svc-a", "c1", func(context.Context, []byte) error { return nil })
	own := addDeadLetter(t, rdb, "ev", "svc-a", `{}`)
	for range 450 { // more than two scan pages of another group's entries
		addDeadLetter(t, rdb, "ev", "svc-b", `{}`)
	}
	dls, err := w.DeadLetters(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(dls) != 1 || dls[0].ID != own {
		t.Fatalf("got %+v, want the one svc-a entry", dls)
	}
}

func TestReplayDeadLetter_RunsHandlerAndDeletesOnSuccess(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	var got []string
	w := streams.NewWorker(rdb, "ev", "svc-a", "c1", func(_ context.Context, p []byte) error {
		got = append(got, string(p))
		return nil
	})
	id := addDeadLetter(t, rdb, "ev", "svc-a", `{"n":1}`)

	if err := w.ReplayDeadLetter(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != `{"n":1}` {
		t.Fatalf("handler got %v", got)
	}
	if n, _ := rdb.XLen(context.Background(), "ev.dlq").Result(); n != 0 {
		t.Fatalf("entry not deleted after replay, dlq len %d", n)
	}
	// Nothing went back to the source stream, so other groups never see it.
	if n, _ := rdb.XLen(context.Background(), "ev").Result(); n != 0 {
		t.Fatalf("replay wrote %d entries to the source stream", n)
	}
}

func TestReplayDeadLetter_HandlerErrorKeepsEntry(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	w := streams.NewWorker(rdb, "ev", "svc-a", "c1", func(context.Context, []byte) error { return errors.New("still broken") })
	id := addDeadLetter(t, rdb, "ev", "svc-a", `{}`)

	err := w.ReplayDeadLetter(context.Background(), id)
	if err == nil || errors.Is(err, streams.ErrDeadLetterNotFound) {
		t.Fatalf("want the handler error, got %v", err)
	}
	if n, _ := rdb.XLen(context.Background(), "ev.dlq").Result(); n != 1 {
		t.Fatalf("entry removed after a failed replay, dlq len %d", n)
	}
}

func TestDeadLetterActions_RefuseOtherGroupsAndUnknownIDs(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	called := false
	w := streams.NewWorker(rdb, "ev", "svc-a", "c1", func(context.Context, []byte) error { called = true; return nil })
	other := addDeadLetter(t, rdb, "ev", "svc-b", `{}`)

	for name, act := range map[string]func(string) error{
		"replay":  func(id string) error { return w.ReplayDeadLetter(context.Background(), id) },
		"discard": func(id string) error { return w.DiscardDeadLetter(context.Background(), id) },
	} {
		if err := act(other); !errors.Is(err, streams.ErrDeadLetterNotFound) {
			t.Fatalf("%s of another group's entry: %v", name, err)
		}
		if err := act("9999999999999-0"); !errors.Is(err, streams.ErrDeadLetterNotFound) {
			t.Fatalf("%s of an unknown id: %v", name, err)
		}
	}
	if called {
		t.Fatal("handler ran for another group's entry")
	}
	if n, _ := rdb.XLen(context.Background(), "ev.dlq").Result(); n != 1 {
		t.Fatalf("another group's entry was touched, dlq len %d", n)
	}
}

func TestDiscardDeadLetter_DeletesWithoutRunningHandler(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	called := false
	w := streams.NewWorker(rdb, "ev", "svc-a", "c1", func(context.Context, []byte) error { called = true; return nil })
	id := addDeadLetter(t, rdb, "ev", "svc-a", `{}`)

	if err := w.DiscardDeadLetter(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("discard ran the handler")
	}
	if n, _ := rdb.XLen(context.Background(), "ev.dlq").Result(); n != 0 {
		t.Fatalf("entry not deleted, dlq len %d", n)
	}
}
