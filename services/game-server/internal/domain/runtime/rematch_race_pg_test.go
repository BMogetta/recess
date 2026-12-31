package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
)

// finishCasual makes a seeded session casual and ends it with a move by the
// player on the move, which also marks the room finished.
func finishCasual(t *testing.T, rt pgRuntime, gs store.GameSession) {
	t.Helper()
	ctx := context.Background()
	if _, err := rt.pool.Exec(ctx, `UPDATE game_sessions SET mode = 'casual' WHERE id = $1`, gs.ID); err != nil {
		t.Fatalf("make casual: %v", err)
	}
	var state engine.GameState
	if err := json.Unmarshal(gs.State, &state); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	mover := uuid.MustParse(string(state.CurrentPlayerID))
	if res, err := rt.svc.ApplyMove(ctx, gs.ID, mover, map[string]any{}); err != nil || !res.IsOver {
		t.Fatalf("finish session: over=%v err=%v", res.IsOver, err)
	}
}

// voteAndStart is the rematch endpoint without HTTP: the vote that wins the
// claim starts the next session for the room, as the room and not as the
// voter.
func voteAndStart(ctx context.Context, rt pgRuntime, lob *lobby.Service, sessionID, playerID uuid.UUID) (*store.GameSession, error) {
	_, _, roomID, ready, mode, err := rt.svc.VoteRematch(ctx, sessionID, playerID)
	if err != nil || !ready {
		return nil, err
	}
	next, err := lob.StartRematch(ctx, roomID, mode)
	if err != nil {
		return nil, err
	}
	return &next, nil
}

func activeSessions(t *testing.T, rt pgRuntime, roomID uuid.UUID) int {
	t.Helper()
	return countRows(t, rt.pool, `SELECT COUNT(*) FROM game_sessions WHERE room_id = $1 AND finished_at IS NULL`, roomID)
}

// A guest casting the last vote starts the rematch directly, like the owner.
func TestRematch_GuestLastVoteStartsRematch(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	lob := lobby.New(rt.st, &fakeRegistry{game: endsOnMoveGame{}})
	gs, owner, guest := seedPGSession(t, rt.st)
	finishCasual(t, rt, gs)

	if next, err := voteAndStart(ctx, rt, lob, gs.ID, owner); err != nil || next != nil {
		t.Fatalf("owner vote: started=%v err=%v", next != nil, err)
	}
	next, err := voteAndStart(ctx, rt, lob, gs.ID, guest)
	if err != nil {
		t.Fatalf("guest vote: %v", err)
	}
	if next == nil {
		t.Fatal("the guest's last vote did not start the rematch")
	}
	if next.Mode != store.SessionModeCasual {
		t.Errorf("expected a casual rematch, got %s", next.Mode)
	}
	if n := activeSessions(t, rt, gs.RoomID); n != 1 {
		t.Errorf("expected 1 active session, got %d", n)
	}
	room, err := rt.st.GetRoom(ctx, gs.RoomID)
	if err != nil {
		t.Fatal(err)
	}
	if room.Status != store.RoomStatusInProgress {
		t.Errorf("expected the room in progress, got %s", room.Status)
	}
}

// Owner and guest cast the last vote at the same time, round after round.
// Whichever of them wins the claim starts the rematch, and exactly one
// session starts per round.
func TestRematch_ConcurrentLastVotesStartOnce(t *testing.T) {
	rt := newPGRuntime(t)
	ctx := context.Background()
	lob := lobby.New(rt.st, &fakeRegistry{game: endsOnMoveGame{}})
	gs, owner, guest := seedPGSession(t, rt.st)
	finishCasual(t, rt, gs)

	const rounds = 15
	for i := 0; i < rounds; i++ {
		voters := []uuid.UUID{owner, guest}
		started := make([]*store.GameSession, len(voters))
		errs := make([]error, len(voters))
		var wg sync.WaitGroup
		start := make(chan struct{})
		for j, p := range voters {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				started[j], errs[j] = voteAndStart(ctx, rt, lob, gs.ID, p)
			}()
		}
		close(start)
		wg.Wait()

		var next *store.GameSession
		for j := range voters {
			// The loser may land after the rematch started and be told so.
			if errs[j] != nil && !errors.Is(errs[j], runtime.ErrRematchClosed) {
				t.Fatalf("round %d: vote %d: %v", i, j, errs[j])
			}
			if started[j] != nil {
				if next != nil {
					t.Fatalf("round %d: both votes started a rematch", i)
				}
				next = started[j]
			}
		}
		if next == nil {
			t.Fatalf("round %d: no vote started the rematch (errs %v)", i, errs)
		}
		if n := activeSessions(t, rt, gs.RoomID); n != 1 {
			t.Fatalf("round %d: expected 1 active session, got %d", i, n)
		}

		finishCasual(t, rt, *next)
		gs = *next
	}
}
