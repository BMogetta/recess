package runtime

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
)

var updateWSGolden = flag.Bool("update", false, "rewrite testdata/ws/*.json")

// The frontend reads these files through its WebSocket event types and the
// hooks that consume them (useGameSocket), so a field renamed here or there
// fails one of the two suites. Regenerate them with
// `go test -run TestWSGolden . -args -update` in this package and update the
// frontend types to match.
func TestWSGolden(t *testing.T) {
	started := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	timeout := 60
	session := publicSession(store.GameSession{
		ID:              uuid.MustParse("11111111-1111-4111-8111-111111111111"),
		RoomID:          uuid.MustParse("22222222-2222-4222-8222-222222222222"),
		GameID:          "forgedprovenance",
		ReadyPlayers:    []string{},
		State:           []byte(`{"secret":"never sent"}`),
		Mode:            store.SessionModeCasual,
		MoveCount:       7,
		TurnTimeoutSecs: &timeout,
		LastMoveAt:      started.Add(time.Minute),
		StartedAt:       started,
	})
	p1, p2 := engine.PlayerID("33333333-3333-4333-8333-333333333333"), engine.PlayerID("44444444-4444-4444-8444-444444444444")

	moveApplied := MoveResult{
		Session: session,
		State:   engine.GameState{CurrentPlayerID: p2, Data: map[string]any{"round": 2}},
		Phase:   &PhaseStatus{PhaseID: 7, Players: []engine.PlayerID{p1, p2}, Committed: []engine.PlayerID{p1}, Pending: []engine.PlayerID{p2}},
	}

	over := session
	finished := started.Add(time.Hour)
	over.FinishedAt = &finished
	over.GameID = "containmentprotocol"
	team := engine.CooperativeResult(engine.TeamVictory, 25, 25)
	team.EndedBy = string(store.EndedByNormal)
	gameOver := MoveResult{
		Session: over,
		State:   engine.GameState{CurrentPlayerID: p1, Data: map[string]any{"phase": "game_over"}},
		IsOver:  true,
		Result:  &team,
	}

	// A competitive end: a winner, and the one loser some games name.
	win := gameOver
	win.Session.GameID = "bureaucracy"
	win.Result = &engine.Result{Status: engine.ResultWin, WinnerID: &p1, LoserID: &p2, EndedBy: string(store.EndedByNormal)}

	checkWSGolden(t, "move_applied.json", ws.Event{Type: ws.EventMoveApplied, Payload: moveApplied})
	checkWSGolden(t, "game_over_win.json", ws.Event{Type: ws.EventGameOver, Payload: win})
	checkWSGolden(t, "game_over.json", ws.Event{Type: ws.EventGameOver, Payload: gameOver})
}

func checkWSGolden(t *testing.T, name string, event ws.Event) {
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
