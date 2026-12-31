package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	sharedtestutil "github.com/recess/shared/testutil"
)

func TestSurrender_Success(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "surr1")
	p2, _ := fs.CreatePlayer(ctx, "surr2")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "SURR0001", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)

	result, err := svc.Surrender(ctx, session.ID, p1.ID)
	if err != nil {
		t.Fatalf("Surrender: %v", err)
	}

	if !result.IsOver {
		t.Error("expected game to be over after surrender")
	}
	if result.Result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.Result.Status != engine.ResultWin {
		t.Errorf("expected win status, got %s", result.Result.Status)
	}
	// Winner should be p2 (the opponent)
	if result.Result.WinnerID == nil {
		t.Fatal("expected non-nil winner")
	}
	if string(*result.Result.WinnerID) != p2.ID.String() {
		t.Errorf("expected winner %s, got %s", p2.ID, *result.Result.WinnerID)
	}

	// Session should be finished
	refetched, _ := fs.GetGameSession(ctx, session.ID)
	if refetched.FinishedAt == nil {
		t.Error("expected session to be finished")
	}
}

func TestSurrender_SessionNotFound(t *testing.T) {
	svc, _ := newRuntimeWithStore(t)
	_, err := svc.Surrender(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, runtime.ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestSurrender_GameOver(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "surr3")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "SURR0003", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	_ = fs.FinishSession(ctx, session.ID)

	_, err := svc.Surrender(ctx, session.ID, p1.ID)
	if !errors.Is(err, runtime.ErrGameOver) {
		t.Errorf("expected ErrGameOver, got %v", err)
	}
}

func TestSurrender_NotParticipant(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "surr4")
	outsider, _ := fs.CreatePlayer(ctx, "outsider4")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "SURR0004", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)

	_, err := svc.Surrender(ctx, session.ID, outsider.ID)
	if !errors.Is(err, runtime.ErrNotParticipant) {
		t.Errorf("expected ErrNotParticipant, got %v", err)
	}
}

func TestSurrender_AllowedWhenSuspended(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "surr5")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "SURR0005", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	_ = fs.SuspendSession(ctx, session.ID, "test")

	result, err := svc.Surrender(ctx, session.ID, p1.ID)
	if err != nil {
		t.Fatalf("expected surrender to succeed on suspended session, got %v", err)
	}
	if !result.IsOver {
		t.Errorf("expected IsOver=true after surrender, got false")
	}
}

// --- VoteRematch tests -------------------------------------------------------

func TestVoteRematch_SessionNotFound(t *testing.T) {
	svc, _ := newRuntimeWithStore(t)
	_, _, _, _, _, err := svc.VoteRematch(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, runtime.ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestVoteRematch_NotFinished(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "rematch1")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "REMA0001", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)

	_, _, _, _, _, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if !errors.Is(err, runtime.ErrNotFinished) {
		t.Errorf("expected ErrNotFinished, got %v", err)
	}
}

func TestVoteRematch_NotParticipant(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "rematch2")
	outsider, _ := fs.CreatePlayer(ctx, "outsider5")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "REMA0002", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	_ = fs.FinishSession(ctx, session.ID)

	_, _, _, _, _, err := svc.VoteRematch(ctx, session.ID, outsider.ID)
	if !errors.Is(err, runtime.ErrNotParticipant) {
		t.Errorf("expected ErrNotParticipant, got %v", err)
	}
}

func TestVoteRematch_SinglePlayer_Consensus(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "rematch3")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "REMA0003", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	_ = fs.FinishSession(ctx, session.ID)

	_, total, roomID, unanimous, mode, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if err != nil {
		t.Fatalf("VoteRematch: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total 1, got %d", total)
	}
	if roomID != room.ID {
		t.Errorf("expected room %s, got %s", room.ID, roomID)
	}
	if !unanimous {
		t.Error("expected unanimous true with single player")
	}
	if mode != store.SessionModeCasual {
		t.Errorf("expected mode casual, got %s", mode)
	}
}

// TestVoteRematch_RejectsRanked guards the silent ranked→casual downgrade bug.
// A ranked session must always short-circuit with ErrRematchNotAllowedRanked
// so callers never reach the "start new session" path with a stale mode.
func TestVoteRematch_RejectsRanked(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "rankedRematch1")
	p2, _ := fs.CreatePlayer(ctx, "rankedRematch2")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "REMA0099", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeRanked)
	_ = fs.FinishSession(ctx, session.ID)

	_, _, _, unanimous, mode, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if !errors.Is(err, runtime.ErrRematchNotAllowedRanked) {
		t.Fatalf("expected ErrRematchNotAllowedRanked, got %v", err)
	}
	if unanimous {
		t.Error("unanimous must be false when rematch is rejected")
	}
	// Mode is still surfaced on rejection so the caller can log/audit the attempt.
	if mode != store.SessionModeRanked {
		t.Errorf("expected mode ranked, got %s", mode)
	}
}

func TestVoteRematch_TwoPlayers_PartialThenConsensus(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "rematch4a")
	p2, _ := fs.CreatePlayer(ctx, "rematch4b")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "REMA0004", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	_ = fs.FinishSession(ctx, session.ID)

	// First vote — not unanimous
	_, total, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if err != nil {
		t.Fatalf("VoteRematch p1: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if unanimous {
		t.Error("expected unanimous false after first vote")
	}

	// Second vote — unanimous
	_, _, _, unanimous, _, err = svc.VoteRematch(ctx, session.ID, p2.ID)
	if err != nil {
		t.Fatalf("VoteRematch p2: %v", err)
	}
	if !unanimous {
		t.Error("expected unanimous true after both votes")
	}
}

// finishedTwoPlayerRoom seats two players in a room whose casual session has
// finished, with the room left at roomStatus.
func finishedTwoPlayerRoom(t *testing.T, fs *testutil.FakeStore, code string, roomStatus store.RoomStatus) (p1, p2 store.Player, room store.Room, session store.GameSession) {
	t.Helper()
	ctx := context.Background()
	p1, _ = fs.CreatePlayer(ctx, code+"a")
	p2, _ = fs.CreatePlayer(ctx, code+"b")
	room, _ = fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: code, GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	state := engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}}
	stateBytes, _ := json.Marshal(state)
	session, _ = fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeCasual)
	if err := fs.FinishSession(ctx, session.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	if err := fs.UpdateRoomStatus(ctx, room.ID, roomStatus); err != nil {
		t.Fatalf("UpdateRoomStatus: %v", err)
	}
	return p1, p2, room, session
}

// A vote between the finish commit and the room being marked finished must
// be retryable and leave no trace: resetting the room to waiting then would
// be overwritten by the pending finished status and strand the room.
func TestVoteRematch_WhileRoomStillFinishing(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	p1, _, _, session := finishedTwoPlayerRoom(t, fs, "REMA0005", store.RoomStatusInProgress)

	_, _, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if !errors.Is(err, runtime.ErrNotFinished) {
		t.Fatalf("expected ErrNotFinished, got %v", err)
	}
	if unanimous {
		t.Error("unanimous must be false while the session is finishing")
	}
	if votes, _ := fs.ListRematchVotes(ctx, session.ID); len(votes) != 0 {
		t.Errorf("expected no vote recorded, got %d", len(votes))
	}

	// Once the room is marked finished, the same vote goes through.
	_ = fs.UpdateRoomStatus(ctx, session.RoomID, store.RoomStatusFinished)
	if _, _, _, _, _, err := svc.VoteRematch(ctx, session.ID, p1.ID); err != nil {
		t.Fatalf("VoteRematch after finish: %v", err)
	}
}

// A room whose finished status update was lost (it stays in progress long
// after finished_at) must not block the rematch forever: the vote goes
// through and the rematch resets the stranded room.
func TestVoteRematch_StrandedRoomHeals(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	p1, p2, room, session := finishedTwoPlayerRoom(t, fs, "REMA0008", store.RoomStatusInProgress)
	old := time.Now().Add(-time.Minute)
	session.FinishedAt = &old
	fs.Sessions[session.ID] = session

	if _, _, _, _, _, err := svc.VoteRematch(ctx, session.ID, p1.ID); err != nil {
		t.Fatalf("VoteRematch p1: %v", err)
	}
	_, _, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p2.ID)
	if err != nil {
		t.Fatalf("VoteRematch p2: %v", err)
	}
	if !unanimous {
		t.Error("expected the rematch to complete")
	}
	got, _ := fs.GetRoom(ctx, room.ID)
	if got.Status != store.RoomStatusWaiting {
		t.Errorf("expected room waiting, got %s", got.Status)
	}
}

// A vote on the old session after the rematch started a new one is closed,
// not retryable, and must not touch the running session's room.
func TestVoteRematch_AfterRematchStarted(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	p1, _, room, session := finishedTwoPlayerRoom(t, fs, "REMA0006", store.RoomStatusInProgress)
	if _, err := fs.CreateGameSession(ctx, room.ID, "tictactoe", []byte(`{}`), nil, store.SessionModeCasual); err != nil {
		t.Fatalf("create rematch session: %v", err)
	}

	_, _, _, _, _, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if !errors.Is(err, runtime.ErrRematchClosed) {
		t.Fatalf("expected ErrRematchClosed, got %v", err)
	}
	got, _ := fs.GetRoom(ctx, room.ID)
	if got.Status != store.RoomStatusInProgress {
		t.Errorf("room status changed to %s", got.Status)
	}
}

// lostClaimStore simulates the other request deleting the votes first.
type lostClaimStore struct {
	*testutil.FakeStore
}

func (lostClaimStore) DeleteRematchVotes(context.Context, uuid.UUID) (int64, error) {
	return 0, nil
}

// The request that loses the claim answers like a plain vote and leaves the
// room alone for the winner to reset.
func TestVoteRematch_LostClaimDoesNotComplete(t *testing.T) {
	fs := testutil.NewFakeStore()
	svc := runtime.New(lostClaimStore{fs}, &fakeRegistry{game: &stubTicTacToe{}}, nil, nil, nil)
	ctx := context.Background()
	p1, p2, room, session := finishedTwoPlayerRoom(t, fs, "REMA0007", store.RoomStatusFinished)
	_ = fs.UpsertRematchVote(ctx, session.ID, p2.ID)

	votes, total, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p1.ID)
	if err != nil {
		t.Fatalf("VoteRematch: %v", err)
	}
	if unanimous {
		t.Error("the request that lost the claim must not complete the rematch")
	}
	if len(votes) != 2 || total != 2 {
		t.Errorf("expected 2/2 votes, got %d/%d", len(votes), total)
	}
	got, _ := fs.GetRoom(ctx, room.ID)
	if got.Status != store.RoomStatusFinished {
		t.Errorf("room status changed to %s", got.Status)
	}
}

// A vote left by a player who is no longer seated does not count: the claim
// starts the next game with no owner check, so a departed player's vote must
// not stand in for the vote of whoever took the seat.
func TestVoteRematch_DepartedPlayerVoteDoesNotCount(t *testing.T) {
	svc, fs := newRuntimeWithStore(t)
	ctx := context.Background()
	_, p2, room, session := finishedTwoPlayerRoom(t, fs, "DEPARTED", store.RoomStatusFinished)

	if _, _, _, _, _, err := svc.VoteRematch(ctx, session.ID, p2.ID); err != nil {
		t.Fatalf("VoteRematch p2: %v", err)
	}
	if err := fs.RemovePlayerFromRoom(ctx, room.ID, p2.ID); err != nil {
		t.Fatalf("RemovePlayerFromRoom: %v", err)
	}
	p3, _ := fs.CreatePlayer(ctx, "DEPARTEDc")
	if err := fs.AddPlayerToRoom(ctx, room.ID, p3.ID, 1); err != nil {
		t.Fatalf("AddPlayerToRoom: %v", err)
	}

	votes, total, _, unanimous, _, err := svc.VoteRematch(ctx, session.ID, p3.ID)
	if err != nil {
		t.Fatalf("VoteRematch p3: %v", err)
	}
	if unanimous {
		t.Fatal("a departed player's vote completed the rematch")
	}
	if len(votes) != 1 || total != 2 {
		t.Errorf("expected 1 of 2 votes, got %d of %d", len(votes), total)
	}
}

// failingResultStore refuses to record game results.
type failingResultStore struct {
	*testutil.FakeStore
}

func (failingResultStore) CreateGameResult(context.Context, store.CreateGameResultParams) (store.GameResult, error) {
	return store.GameResult{}, errors.New("insert failed")
}

// WithTx must hand the wrapper, not the embedded FakeStore, to fn.
func (s failingResultStore) WithTx(_ context.Context, fn func(store.Store) error) error {
	return fn(s)
}

// A surrender whose result cannot be recorded must fail instead of
// publishing game.session.finished with a zero result_id.
func TestSurrender_ResultInsertFailureDoesNotPublish(t *testing.T) {
	fs := testutil.NewFakeStore()
	st := failingResultStore{fs}
	rdb, _ := sharedtestutil.NewTestRedis(t)
	svc := runtime.New(st, &fakeRegistry{game: &stubTicTacToe{}}, nil, rdb, nil)
	ctx := context.Background()

	p1, _ := fs.CreatePlayer(ctx, "fail1")
	p2, _ := fs.CreatePlayer(ctx, "fail2")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{
		Code: "FAIL0001", GameID: "tictactoe", OwnerID: p1.ID, MaxPlayers: 2,
	})
	_ = fs.AddPlayerToRoom(ctx, room.ID, p1.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, p2.ID, 1)
	stateBytes, _ := json.Marshal(engine.GameState{CurrentPlayerID: engine.PlayerID(p1.ID.String()), Data: map[string]any{}})
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", stateBytes, nil, store.SessionModeRanked)

	if _, err := svc.Surrender(ctx, session.ID, p1.ID); err == nil {
		t.Fatal("expected Surrender to fail when the result cannot be recorded")
	}
	if n, _ := rdb.XLen(ctx, "game.session.finished").Result(); n != 0 {
		t.Fatalf("expected no game.session.finished event, got %d", n)
	}
}
