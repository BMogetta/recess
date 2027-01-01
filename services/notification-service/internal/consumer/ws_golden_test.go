package consumer

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/notification-service/internal/store"
	"github.com/recess/shared/events"
)

var updateWSGolden = flag.Bool("update", false, "rewrite testdata/ws/*.json")

// goldenStore stores a notification the way the database does, with a fixed
// id and clock so the published event is the same on every run.
type goldenStore struct{}

func (goldenStore) Create(_ context.Context, p store.CreateParams) (store.Notification, error) {
	expires := time.Date(2026, 1, 9, 15, 4, 5, 0, time.UTC)
	return store.Notification{
		ID:              uuid.MustParse("66666666-6666-4666-8666-666666666666"),
		PlayerID:        p.PlayerID,
		Type:            p.Type,
		Payload:         p.Payload,
		ActionExpiresAt: &expires,
		CreatedAt:       time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC),
	}, nil
}

// The frontend reads this file through its notification schema and the hook
// that consumes the event (useNotificationEvents), so a field renamed here or
// there fails one of the two suites. Regenerate it with
// `go test -run TestWSGolden . -args -update` in this package and update the
// frontend types to match.
func TestWSGolden(t *testing.T) {
	pub := &mockPublisher{}
	c := &Consumer{store: goldenStore{}, pub: pub, log: slog.Default()}
	evt := events.FriendshipRequested{
		RequesterID:       "33333333-3333-4333-8333-333333333333",
		RequesterUsername: "alice",
		AddresseeID:       "44444444-4444-4444-8444-444444444444",
	}
	if err := c.handleFriendshipRequested(context.Background(), newTask(taskFriendshipRequested, evt)); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if !pub.called {
		t.Fatal("no event published")
	}

	data, err := json.MarshalIndent(pub.event, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	path := filepath.Join("testdata", "ws", "notification_received.json")
	if *updateWSGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if string(want) != string(data) {
		t.Errorf("%s is out of date: run go test -run TestWSGolden . -args -update in this package and update the frontend WebSocket types\ngot:\n%s", path, data)
	}
}
