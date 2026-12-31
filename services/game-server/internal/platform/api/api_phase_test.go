package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil/simgame"
)

// newPhaseSession seats two players at a simgame session (every round a
// simultaneous phase) behind a router, with the ready check done.
func newPhaseSession(t *testing.T) (http.Handler, *fakeStore, uuid.UUID, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, simgame.Game{Rounds: 3})
	router := api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, nil, nil, nil)

	var ids []uuid.UUID
	var players []engine.Player
	for _, name := range []string{"alice", "bob"} {
		p, _ := s.CreatePlayer(ctx, name)
		ids = append(ids, p.ID)
		players = append(players, engine.Player{ID: engine.PlayerID(p.ID.String())})
	}
	room, _ := s.CreateRoom(ctx, store.CreateRoomParams{Code: "PHASE1", GameID: simgame.ID, OwnerID: ids[0], MaxPlayers: 2})
	for i, id := range ids {
		_ = s.AddPlayerToRoom(ctx, room.ID, id, i)
	}
	state, err := simgame.Game{Rounds: 3}.Init(players)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	raw, _ := json.Marshal(state)
	gs, err := s.CreateGameSession(ctx, room.ID, simgame.ID, raw, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("CreateGameSession: %v", err)
	}
	for _, id := range ids {
		_, _ = s.VoteReady(ctx, gs.ID, id)
	}
	return router, s, gs.ID, ids
}

// A move that names its phase is taken only while that phase is open; one
// that names none is taken for the open phase, as before.
func TestMove_PhaseBindsTheCommit(t *testing.T) {
	router, s, sessionID, ids := newPhaseSession(t)
	path := "/api/v1/sessions/" + sessionID.String() + "/move"
	move := func(player uuid.UUID, body map[string]any) (int, string) {
		w := postJSONAs(t, router, path, player, "player", body)
		return w.Code, w.Body.String()
	}

	if code, body := move(ids[0], map[string]any{"payload": map[string]any{"pick": 2}, "phase": -1}); code != http.StatusBadRequest {
		t.Errorf("negative phase: got %d, want 400: %s", code, body)
	}
	if code, body := move(ids[0], map[string]any{"payload": map[string]any{"pick": 2}, "phase": 1}); code != http.StatusConflict {
		t.Errorf("a phase that is not open: got %d, want 409: %s", code, body)
	}
	if commits, _ := s.ListSimultaneousCommits(context.Background(), sessionID, 0); len(commits) != 0 {
		t.Fatalf("a refused commit was stored: %d", len(commits))
	}

	code, body := move(ids[0], map[string]any{"payload": map[string]any{"pick": 2}, "phase": 0})
	if code != http.StatusOK {
		t.Fatalf("commit for the open phase: got %d: %s", code, body)
	}
	var ack api.MoveAckResponse
	_ = json.Unmarshal([]byte(body), &ack)
	if !ack.Committed {
		t.Errorf("ack = %+v, want a held commit", ack)
	}

	// No phase: the reveal happens as it always did.
	if code, body := move(ids[1], map[string]any{"payload": map[string]any{"pick": 3}}); code != http.StatusOK {
		t.Fatalf("commit without a phase: got %d: %s", code, body)
	}

	// A late commit for the revealed phase is refused and the next phase
	// stays open for the player.
	if code, body := move(ids[1], map[string]any{"payload": map[string]any{"pick": 1}, "phase": 0}); code != http.StatusConflict {
		t.Errorf("commit for a revealed phase: got %d, want 409: %s", code, body)
	}
	if commits, _ := s.ListSimultaneousCommits(context.Background(), sessionID, 2); len(commits) != 0 {
		t.Errorf("the late commit landed in the next phase: %d commits", len(commits))
	}
}
