package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/games/rootaccess"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
)

// The last two humans at a table with bots surrender at the same moment, on
// real Postgres. The session row lock serializes the two withdrawals, so
// the second one sees the first and ends the session: both withdrawals are
// recorded, and the session has exactly one result and one
// game.session.finished event.
func TestWithdraw_ConcurrentLastHumansEndSessionOnce(t *testing.T) {
	rt := newPGRuntime(t)
	svc := runtime.New(rt.st, &fakeRegistry{game: &rootaccess.RootAccess{}}, nil, rt.rdb, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	const rounds = 5
	for i := range rounds {
		var ids []uuid.UUID
		for j := range 4 {
			var p store.Player
			var err error
			if j < 2 {
				p, err = rt.st.CreatePlayer(ctx, "wh_"+uuid.NewString()[:8])
			} else {
				p, err = rt.st.CreateBotPlayer(ctx, "bot:easy:"+uuid.NewString()[:8], "easy")
			}
			if err != nil {
				t.Fatalf("create player: %v", err)
			}
			ids = append(ids, p.ID)
		}
		room, err := rt.st.CreateRoom(ctx, store.CreateRoomParams{
			Code: uuid.NewString()[:8], GameID: "rootaccess", OwnerID: ids[0], MaxPlayers: 4,
		})
		if err != nil {
			t.Fatalf("CreateRoom: %v", err)
		}
		players := make([]engine.Player, len(ids))
		for j, id := range ids {
			if err := rt.st.AddPlayerToRoom(ctx, room.ID, id, j); err != nil {
				t.Fatalf("AddPlayerToRoom: %v", err)
			}
			players[j] = engine.Player{ID: engine.PlayerID(id.String())}
		}
		if err := rt.st.UpdateRoomStatus(ctx, room.ID, store.RoomStatusInProgress); err != nil {
			t.Fatalf("UpdateRoomStatus: %v", err)
		}
		state, err := (&rootaccess.RootAccess{}).Init(players)
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		raw, _ := json.Marshal(state)
		gs, err := rt.st.CreateGameSession(ctx, room.ID, "rootaccess", raw, nil, store.SessionModeCasual)
		if err != nil {
			t.Fatalf("CreateGameSession: %v", err)
		}
		for _, id := range ids {
			if _, err := rt.st.VoteReady(ctx, gs.ID, id); err != nil && !errors.Is(err, store.ErrSessionFinished) {
				t.Fatalf("VoteReady: %v", err)
			}
		}

		ok := raceFinish(
			func() error { _, err := svc.Surrender(ctx, gs.ID, ids[0]); return err },
			func() error { _, err := svc.Surrender(ctx, gs.ID, ids[1]); return err },
		)
		if ok != 2 {
			t.Errorf("round %d: %d of 2 surrenders succeeded", i, ok)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM session_withdrawals WHERE session_id = $1`, gs.ID); n != 2 {
			t.Errorf("round %d: %d withdrawals recorded, want 2", i, n)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM game_results WHERE session_id = $1 AND ended_by = 'forfeit'`, gs.ID); n != 1 {
			t.Errorf("round %d: %d forfeit results, want 1", i, n)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM event_outbox WHERE payload->>'session_id' = $1`, gs.ID.String()); n != 1 {
			t.Errorf("round %d: %d outbox events, want 1", i, n)
		}
		if n := countRows(t, rt.pool, `SELECT COUNT(*) FROM rooms WHERE id = $1 AND status = 'finished'`, room.ID); n != 1 {
			t.Errorf("round %d: room not finished", i)
		}
	}
}
