package queue

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	sharedws "github.com/recess/shared/ws"
)

var updateWSGolden = flag.Bool("update", false, "rewrite testdata/ws/*.json")

// The frontend reads these files through its WebSocket event types and the
// queue hook that consumes them (useQueueEvents), so a field renamed here or
// there fails one of the two suites. Regenerate them with
// `go test -run TestWSGolden . -args -update` in this package and update the
// frontend types to match.
func TestWSGolden(t *testing.T) {
	matchID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	checkWSGolden(t, "match_found.json", sharedws.Event{
		Type:    sharedws.EventMatchFound,
		Payload: matchFoundPayload(matchID, 0.82),
	})
	checkWSGolden(t, "match_ready.json", sharedws.Event{
		Type: sharedws.EventMatchReady,
		Payload: matchReadyPayload(
			"22222222-2222-4222-8222-222222222222",
			"11111111-1111-4111-8111-111111111111",
		),
	})
}

func checkWSGolden(t *testing.T, name string, event sharedws.Event) {
	t.Helper()
	data, err := json.MarshalIndent(event, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	path := filepath.Join("testdata", "ws", name)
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
