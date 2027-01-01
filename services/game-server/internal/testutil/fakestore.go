package testutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/taskoutbox"
)

var ErrNotFound = errors.New("not found")

// FakeStore is an in-memory implementation of store.Store for use in tests.
//
// Store methods are safe for concurrent use: runtime code under test spawns
// goroutines (bot moves, timer handlers) that hit the store while the test
// goroutine polls it. Direct access to the exported maps is not synchronized
// and must only happen while no such goroutine is running.
type FakeStore struct {
	// Pointer so that structs embedding FakeStore by value share one lock.
	mu *sync.Mutex

	Players       map[uuid.UUID]store.Player
	Rooms         map[uuid.UUID]store.Room
	RoomPlayers   map[uuid.UUID][]store.RoomPlayer
	RoomSettings  map[uuid.UUID]map[string]string
	Sessions      map[uuid.UUID]store.GameSession
	Moves         map[uuid.UUID][]store.Move
	PauseVoteMap  map[uuid.UUID][]uuid.UUID
	ResumeVoteMap map[uuid.UUID][]uuid.UUID
	GameResults   map[uuid.UUID]store.GameResult
	RematchVotes  map[uuid.UUID][]store.RematchVote
	// Outbox holds outbox events in insertion order.
	Outbox []FakeOutboxEvent
	// OutboxTasks holds task_outbox rows (audit:record) in insertion order.
	OutboxTasks []taskoutbox.Task

	// GameResultPlayers holds the per-player outcomes of each result, keyed
	// by session ID.
	GameResultPlayers map[uuid.UUID][]store.GameResultPlayer

	// Withdrawals holds each session's withdrawn players, earliest first.
	Withdrawals map[uuid.UUID][]uuid.UUID
	// withdrawnAt is when each withdrawal was recorded, keyed by session
	// and player, like session_withdrawals.withdrawn_at.
	withdrawnAt map[[2]uuid.UUID]time.Time

	// Commits holds each session's simultaneous-phase commits, oldest first.
	Commits map[uuid.UUID][]store.SimultaneousCommit

	// Test hooks — when set, these override the default no-op implementations.
	OnBulkCreateSessionEvents func(ctx context.Context, params []store.CreateSessionEventParams) error
	OnListSessionEvents       func(ctx context.Context, sessionID uuid.UUID) ([]store.SessionEvent, error)
	// CreateGameSessionErr, when set, is returned by CreateGameSession and
	// CreateSoloGameSession instead of creating a session (for example store.ErrActiveSessionExists
	// to play a start that lost the race to another one).
	CreateGameSessionErr error
	// GameStats is what ListPlayerGameStats returns per player (the real
	// aggregation is covered by the Postgres store tests).
	GameStats map[uuid.UUID][]store.PlayerGameStats
}

func NewFakeStore() *FakeStore {
	return &FakeStore{
		mu:            &sync.Mutex{},
		Players:       make(map[uuid.UUID]store.Player),
		Rooms:         make(map[uuid.UUID]store.Room),
		RoomPlayers:   make(map[uuid.UUID][]store.RoomPlayer),
		RoomSettings:  make(map[uuid.UUID]map[string]string),
		Sessions:      make(map[uuid.UUID]store.GameSession),
		Moves:         make(map[uuid.UUID][]store.Move),
		PauseVoteMap:  make(map[uuid.UUID][]uuid.UUID),
		ResumeVoteMap: make(map[uuid.UUID][]uuid.UUID),
		GameResults:   make(map[uuid.UUID]store.GameResult),
		RematchVotes:  make(map[uuid.UUID][]store.RematchVote),
	}
}

// --- Players -----------------------------------------------------------------

func (f *FakeStore) CreatePlayer(_ context.Context, username string) (store.Player, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Role matches the players.role column default.
	p := store.Player{ID: uuid.New(), Username: username, Role: store.RolePlayer, IsBot: false, CreatedAt: time.Now()}
	f.Players[p.ID] = p
	return p, nil
}

// CreateBotPlayer inserts a player with IsBot = true.
func (f *FakeStore) CreateBotPlayer(_ context.Context, username, profile string) (store.Player, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := store.Player{ID: uuid.New(), Username: username, Role: store.RolePlayer, IsBot: true, CreatedAt: time.Now()}
	if profile != "" {
		p.BotProfile = &profile
	}
	f.Players[p.ID] = p
	return p, nil
}

func (f *FakeStore) GetPlayer(_ context.Context, id uuid.UUID) (store.Player, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.Players[id]
	if !ok {
		return store.Player{}, ErrNotFound
	}
	return p, nil
}

func (f *FakeStore) GetPlayerByUsername(_ context.Context, username string) (store.Player, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.Players {
		if p.Username == username {
			return p, nil
		}
	}
	return store.Player{}, ErrNotFound
}

// --- Rooms -------------------------------------------------------------------

func (f *FakeStore) CreateRoom(_ context.Context, p store.CreateRoomParams) (store.Room, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := store.Room{
		ID:         uuid.New(),
		Code:       p.Code,
		GameID:     p.GameID,
		OwnerID:    p.OwnerID,
		Status:     store.RoomStatusWaiting,
		MaxPlayers: p.MaxPlayers,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	f.Rooms[r.ID] = r

	if len(p.DefaultSettings) > 0 {
		f.RoomSettings[r.ID] = make(map[string]string, len(p.DefaultSettings))
		for k, v := range p.DefaultSettings {
			f.RoomSettings[r.ID][k] = v
		}
	}

	return r, nil
}

func (f *FakeStore) GetRoom(_ context.Context, id uuid.UUID) (store.Room, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.Rooms[id]
	if !ok {
		return store.Room{}, ErrNotFound
	}
	return r, nil
}

func (f *FakeStore) GetRoomByCode(_ context.Context, code string) (store.Room, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.Rooms {
		if r.Code == code {
			return r, nil
		}
	}
	return store.Room{}, ErrNotFound
}

func (f *FakeStore) UpdateRoomStatus(_ context.Context, id uuid.UUID, status store.RoomStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.Rooms[id]
	if !ok {
		return ErrNotFound
	}
	r.Status = status
	f.Rooms[id] = r
	return nil
}

func (f *FakeStore) ListWaitingRooms(_ context.Context, limit, offset int) ([]store.Room, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rooms []store.Room
	for _, r := range f.Rooms {
		if f.isOpenRoom(r) {
			rooms = append(rooms, r)
		}
	}
	if offset > len(rooms) {
		return []store.Room{}, nil
	}
	rooms = rooms[offset:]
	if limit < len(rooms) {
		rooms = rooms[:limit]
	}
	return rooms, nil
}

func (f *FakeStore) CountWaitingRooms(_ context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, r := range f.Rooms {
		if f.isOpenRoom(r) {
			count++
		}
	}
	return count, nil
}

// isOpenRoom mirrors the PGStore open rooms filter: waiting, not solo and
// not ranked. Callers hold f.mu.
func (f *FakeStore) isOpenRoom(r store.Room) bool {
	return r.Status == store.RoomStatusWaiting && r.MaxPlayers != 1 &&
		f.RoomSettings[r.ID][store.RankedRoomSetting] != string(store.SessionModeRanked)
}

func (f *FakeStore) SoftDeleteRoom(_ context.Context, _ uuid.UUID) error { return nil }

func (f *FakeStore) UpdateRoomOwner(_ context.Context, roomID, newOwnerID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.Rooms[roomID]
	if !ok {
		return ErrNotFound
	}
	r.OwnerID = newOwnerID
	f.Rooms[roomID] = r
	return nil
}

func (f *FakeStore) DeleteRoom(_ context.Context, roomID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.Rooms, roomID)
	return nil
}

// --- Room settings -----------------------------------------------------------

func (f *FakeStore) GetRoomSettings(_ context.Context, roomID uuid.UUID) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	settings, ok := f.RoomSettings[roomID]
	if !ok {
		return map[string]string{}, nil
	}
	result := make(map[string]string, len(settings))
	for k, v := range settings {
		result[k] = v
	}
	return result, nil
}

func (f *FakeStore) SetRoomSetting(_ context.Context, roomID uuid.UUID, key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.RoomSettings[roomID]; !ok {
		f.RoomSettings[roomID] = make(map[string]string)
	}
	f.RoomSettings[roomID][key] = value
	return nil
}

// --- Room players ------------------------------------------------------------

func (f *FakeStore) AddPlayerToRoom(_ context.Context, roomID, playerID uuid.UUID, seat int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.RoomPlayers[roomID] = append(f.RoomPlayers[roomID], store.RoomPlayer{
		RoomID: roomID, PlayerID: playerID, Seat: seat, JoinedAt: time.Now(),
	})
	return nil
}

func (f *FakeStore) AddPlayerToRoomNextSeat(_ context.Context, roomID, playerID uuid.UUID) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	room, ok := f.Rooms[roomID]
	if !ok {
		return 0, store.ErrSeatRoomNotFound
	}
	if room.Status != store.RoomStatusWaiting {
		return 0, store.ErrSeatRoomNotWaiting
	}
	taken := map[int]bool{}
	for _, p := range f.RoomPlayers[roomID] {
		if p.PlayerID == playerID {
			return 0, store.ErrSeatAlreadyInRoom
		}
		taken[p.Seat] = true
	}
	if len(f.RoomPlayers[roomID]) >= room.MaxPlayers {
		return 0, store.ErrSeatRoomFull
	}
	seat := 0
	for taken[seat] {
		seat++
	}
	f.RoomPlayers[roomID] = append(f.RoomPlayers[roomID], store.RoomPlayer{
		RoomID: roomID, PlayerID: playerID, Seat: seat, JoinedAt: time.Now(),
	})
	return seat, nil
}

func (f *FakeStore) RemovePlayerFromRoom(_ context.Context, roomID, playerID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	players := f.RoomPlayers[roomID]
	updated := players[:0]
	for _, p := range players {
		if p.PlayerID != playerID {
			updated = append(updated, p)
		}
	}
	f.RoomPlayers[roomID] = updated
	return nil
}

func (f *FakeStore) ListRoomPlayers(_ context.Context, roomID uuid.UUID) ([]store.RoomPlayer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.RoomPlayers[roomID], nil
}

func (f *FakeStore) IsPlayerInActiveRoom(_ context.Context, playerID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for roomID, players := range f.RoomPlayers {
		room, ok := f.Rooms[roomID]
		if !ok {
			continue
		}
		if room.Status != store.RoomStatusWaiting && room.Status != store.RoomStatusInProgress {
			continue
		}
		for _, p := range players {
			if p.PlayerID == playerID && !f.seatWithdrawnLocked(roomID, p) {
				return true, nil
			}
		}
	}
	return false, nil
}

// seatWithdrawnLocked reports whether seat's player withdrew from the
// latest session of roomID after taking the seat, as
// PGStore.IsPlayerInActiveRoom checks. Callers hold f.mu.
func (f *FakeStore) seatWithdrawnLocked(roomID uuid.UUID, seat store.RoomPlayer) bool {
	var latest *store.GameSession
	for _, gs := range f.Sessions {
		if gs.RoomID != roomID || gs.DeletedAt != nil {
			continue
		}
		if latest == nil || gs.StartedAt.After(latest.StartedAt) {
			latest = &gs
		}
	}
	if latest == nil || !slices.Contains(f.Withdrawals[latest.ID], seat.PlayerID) {
		return false
	}
	at, ok := f.withdrawnAt[[2]uuid.UUID{latest.ID, seat.PlayerID}]
	return !ok || !at.Before(seat.JoinedAt)
}

// compactSeatsLocked renumbers the seats of roomID 0..n-1 in seat order, as
// PGStore.RemoveWithdrawnSeats does. Callers hold f.mu.
func (f *FakeStore) compactSeatsLocked(roomID uuid.UUID) {
	players := slices.Clone(f.RoomPlayers[roomID])
	slices.SortStableFunc(players, func(a, b store.RoomPlayer) int { return a.Seat - b.Seat })
	for i := range players {
		players[i].Seat = i
	}
	f.RoomPlayers[roomID] = players
}

func (f *FakeStore) RemoveWithdrawnSeats(_ context.Context, roomID, sessionID uuid.UUID) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	withdrawn := f.Withdrawals[sessionID]
	var removed []uuid.UUID
	kept := make([]store.RoomPlayer, 0, len(f.RoomPlayers[roomID]))
	for _, p := range f.RoomPlayers[roomID] {
		if slices.Contains(withdrawn, p.PlayerID) {
			removed = append(removed, p.PlayerID)
			continue
		}
		kept = append(kept, p)
	}
	f.RoomPlayers[roomID] = kept
	f.compactSeatsLocked(roomID)
	return removed, nil
}

func (f *FakeStore) ListPlayersInGame(_ context.Context, playerIDs []uuid.UUID) ([]store.PlayerInGame, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	wanted := make(map[uuid.UUID]bool, len(playerIDs))
	for _, id := range playerIDs {
		wanted[id] = true
	}
	out := []store.PlayerInGame{}
	for roomID, players := range f.RoomPlayers {
		room, ok := f.Rooms[roomID]
		if !ok || room.Status != store.RoomStatusInProgress {
			continue
		}
		var session *store.GameSession
		for _, gs := range f.Sessions {
			if gs.RoomID == roomID && gs.FinishedAt == nil {
				session = &gs
				break
			}
		}
		if session == nil {
			continue
		}
		settings := f.RoomSettings[roomID]
		seated := make([]uuid.UUID, len(players))
		for i, p := range players {
			seated[i] = p.PlayerID
		}
		mode := session.Mode
		if settings["session_mode"] == string(store.SessionModeRanked) {
			mode = store.SessionModeRanked
		}
		for _, p := range players {
			if !wanted[p.PlayerID] || slices.Contains(f.Withdrawals[session.ID], p.PlayerID) {
				continue
			}
			delete(wanted, p.PlayerID)
			out = append(out, store.PlayerInGame{
				PlayerID:        p.PlayerID,
				RoomID:          roomID,
				GameID:          room.GameID,
				Mode:            mode,
				AllowSpectators: settings["allow_spectators"] == "yes",
				Private:         settings["room_visibility"] == "private",
				SeatedPlayerIDs: seated,
			})
		}
	}
	return out, nil
}

// --- Game sessions -----------------------------------------------------------

func (f *FakeStore) CreateGameSession(
	_ context.Context,
	roomID uuid.UUID,
	gameID string,
	initialState []byte,
	turnTimeoutSecs *int,
	mode store.SessionMode,
) (store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.CreateGameSessionErr != nil {
		return store.GameSession{}, f.CreateGameSessionErr
	}
	gs := store.GameSession{
		ID:              uuid.New(),
		RoomID:          roomID,
		GameID:          gameID,
		State:           initialState,
		Mode:            mode,
		ReadyPlayers:    []string{},
		StartedAt:       time.Now(),
		LastMoveAt:      time.Now(),
		TurnTimeoutSecs: turnTimeoutSecs,
	}
	f.Sessions[gs.ID] = gs
	return gs, nil
}

func (f *FakeStore) CreateSoloGameSession(_ context.Context, roomID uuid.UUID, gameID string, initialState []byte) (store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.CreateGameSessionErr != nil {
		return store.GameSession{}, f.CreateGameSessionErr
	}
	gs := store.GameSession{
		ID:           uuid.New(),
		RoomID:       roomID,
		GameID:       gameID,
		State:        initialState,
		Mode:         store.SessionModeCasual,
		ReadyPlayers: []string{},
		StartedAt:    time.Now(),
		LastMoveAt:   time.Now(),
		Solo:         true,
	}
	f.Sessions[gs.ID] = gs
	return gs, nil
}

func (f *FakeStore) GetGameSession(_ context.Context, id uuid.UUID) (store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		// Also pgx.ErrNoRows, as PGStore answers a missing session.
		return store.GameSession{}, fmt.Errorf("%w: %w", ErrNotFound, pgx.ErrNoRows)
	}
	return gs, nil
}

func (f *FakeStore) GetActiveSessionByRoom(_ context.Context, roomID uuid.UUID) (store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, gs := range f.Sessions {
		if gs.RoomID == roomID && gs.FinishedAt == nil {
			return gs, nil
		}
	}
	// Wraps pgx.ErrNoRows like PGStore, so callers can tell "none" from a failure.
	return store.GameSession{}, errors.Join(ErrNotFound, pgx.ErrNoRows)
}

func (f *FakeStore) UpdateSessionState(_ context.Context, id uuid.UUID, state []byte, expectedMoveCount int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		return ErrNotFound
	}
	if gs.FinishedAt != nil {
		return store.ErrSessionFinished
	}
	if gs.MoveCount != expectedMoveCount {
		return store.ErrStaleMoveCount
	}
	gs.State = state
	gs.MoveCount++
	f.Sessions[id] = gs
	return nil
}

func (f *FakeStore) FinishSession(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		return ErrNotFound
	}
	if gs.FinishedAt != nil {
		return store.ErrSessionFinished
	}
	now := time.Now()
	gs.FinishedAt = &now
	f.Sessions[id] = gs
	return nil
}

func (f *FakeStore) SuspendSession(_ context.Context, id uuid.UUID, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		return ErrNotFound
	}
	now := time.Now()
	gs.SuspendedAt = &now
	gs.SuspendedReason = &reason
	gs.SuspendCount++
	f.Sessions[id] = gs
	return nil
}

func (f *FakeStore) ResumeSession(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		return ErrNotFound
	}
	gs.SuspendedAt = nil
	gs.SuspendedReason = nil
	// Match PG behavior: set last_move_at = NOW() - 60% * turn_timeout_secs
	// so that only 40% of the timeout remains after resume.
	timeout := 30 // default fallback
	if gs.TurnTimeoutSecs != nil {
		timeout = *gs.TurnTimeoutSecs
	}
	elapsed := time.Duration(float64(timeout)*0.6) * time.Second
	gs.LastMoveAt = time.Now().Add(-elapsed)
	f.Sessions[id] = gs
	return nil
}

func (f *FakeStore) ListActiveSessions(_ context.Context, playerID uuid.UUID) ([]store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var sessions []store.GameSession
	for _, gs := range f.Sessions {
		if gs.FinishedAt != nil || gs.DeletedAt != nil {
			continue
		}
		if slices.Contains(f.Withdrawals[gs.ID], playerID) {
			continue
		}
		for _, rp := range f.RoomPlayers[gs.RoomID] {
			if rp.PlayerID == playerID {
				sessions = append(sessions, gs)
				break
			}
		}
	}
	return sessions, nil
}

func (f *FakeStore) SoftDeleteSession(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		return ErrNotFound
	}
	now := time.Now()
	gs.DeletedAt = &now
	f.Sessions[id] = gs
	return nil
}

// GetGameConfig returns sensible defaults for any game ID.
// Tests do not populate game configs, so returning defaults avoids
// resolveTimeout failures in lobby.StartGame.
func (f *FakeStore) GetGameConfig(_ context.Context, _ string) (store.GameConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return store.GameConfig{
		DefaultTimeoutSecs: 60,
		MinTimeoutSecs:     10,
		MaxTimeoutSecs:     300,
	}, nil
}

func (f *FakeStore) TouchLastMoveAt(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok {
		return ErrNotFound
	}
	gs.LastMoveAt = time.Now()
	f.Sessions[id] = gs
	return nil
}

func (f *FakeStore) CountFinishedSessions(_ context.Context, roomID uuid.UUID) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, gs := range f.Sessions {
		if gs.RoomID == roomID && gs.FinishedAt != nil {
			count++
		}
	}
	return count, nil
}

func (f *FakeStore) GetLastFinishedSession(_ context.Context, roomID uuid.UUID) (store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var last *store.GameSession
	for _, gs := range f.Sessions {
		gs := gs
		if gs.RoomID == roomID && gs.FinishedAt != nil {
			if last == nil || gs.FinishedAt.After(*last.FinishedAt) {
				last = &gs
			}
		}
	}
	if last == nil {
		return store.GameSession{}, ErrNotFound
	}
	return *last, nil
}

// ListSessionsNeedingTimer returns active, non-suspended sessions with a turn
// timeout configured. Used by TurnTimer.ReschedulePending on startup.
func (f *FakeStore) ListSessionsNeedingTimer(_ context.Context) ([]store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var result []store.GameSession
	for _, gs := range f.Sessions {
		if gs.FinishedAt != nil || gs.DeletedAt != nil || gs.SuspendedAt != nil {
			continue
		}
		if !gs.Solo && (gs.TurnTimeoutSecs == nil || *gs.TurnTimeoutSecs <= 0) {
			continue
		}
		result = append(result, gs)
	}
	return result, nil
}

// ListSessionsWithBots returns active, non-suspended casual sessions whose
// current player is a bot or that seat a bot.
func (f *FakeStore) ListSessionsWithBots(_ context.Context) ([]store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	isBot := func(id uuid.UUID) bool {
		p, ok := f.Players[id]
		return ok && p.IsBot
	}
	var result []store.GameSession
	for _, gs := range f.Sessions {
		if gs.FinishedAt != nil || gs.DeletedAt != nil || gs.SuspendedAt != nil || gs.Mode != store.SessionModeCasual {
			continue
		}
		var state struct {
			CurrentPlayerID string `json:"current_player_id"`
		}
		_ = json.Unmarshal(gs.State, &state)
		if id, err := uuid.Parse(state.CurrentPlayerID); err == nil && isBot(id) {
			result = append(result, gs)
			continue
		}
		for _, rp := range f.RoomPlayers[gs.RoomID] {
			if isBot(rp.PlayerID) {
				result = append(result, gs)
				break
			}
		}
	}
	return result, nil
}

// ListIdleSoloSessions returns unfinished solo sessions idle since before
// idleBefore, oldest first.
func (f *FakeStore) ListIdleSoloSessions(_ context.Context, idleBefore time.Time, limit int) ([]store.GameSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var result []store.GameSession
	for _, gs := range f.Sessions {
		if gs.Solo && gs.FinishedAt == nil && gs.DeletedAt == nil && gs.LastMoveAt.Before(idleBefore) {
			result = append(result, gs)
		}
	}
	slices.SortFunc(result, func(a, b store.GameSession) int { return a.LastMoveAt.Compare(b.LastMoveAt) })
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

// FinishIdleSoloSession finishes the session if it is an unfinished solo
// session idle since before idleBefore.
func (f *FakeStore) FinishIdleSoloSession(_ context.Context, id uuid.UUID, idleBefore time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok || !gs.Solo || gs.FinishedAt != nil || gs.DeletedAt != nil || !gs.LastMoveAt.Before(idleBefore) {
		return false, nil
	}
	now := time.Now()
	gs.FinishedAt = &now
	f.Sessions[id] = gs
	return true, nil
}

// --- Moves -------------------------------------------------------------------

func (f *FakeStore) RecordMove(_ context.Context, params store.RecordMoveParams) (store.Move, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := store.Move{
		ID:         uuid.New(),
		SessionID:  params.SessionID,
		PlayerID:   params.PlayerID,
		Payload:    params.Payload,
		StateAfter: params.StateAfter,
		MoveNumber: params.MoveNumber,
		AppliedAt:  time.Now(),
	}
	f.Moves[params.SessionID] = append(f.Moves[params.SessionID], m)
	return m, nil
}

func (f *FakeStore) RecordWithdrawal(_ context.Context, sessionID, playerID uuid.UUID, _ int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.Contains(f.Withdrawals[sessionID], playerID) {
		return errors.New("fakestore: player already withdrawn")
	}
	if f.Withdrawals == nil {
		f.Withdrawals = make(map[uuid.UUID][]uuid.UUID)
	}
	f.Withdrawals[sessionID] = append(f.Withdrawals[sessionID], playerID)
	if f.withdrawnAt == nil {
		f.withdrawnAt = make(map[[2]uuid.UUID]time.Time)
	}
	f.withdrawnAt[[2]uuid.UUID{sessionID, playerID}] = time.Now()
	return nil
}

func (f *FakeStore) ListWithdrawals(_ context.Context, sessionID uuid.UUID) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.Withdrawals[sessionID]), nil
}

// --- Simultaneous phases -------------------------------------------------------

// LockSessionTurn checks what PGStore checks. It holds no lock: FakeStore has
// no transactions, so concurrent phase writes need the Postgres tests.
func (f *FakeStore) LockSessionTurn(_ context.Context, id uuid.UUID, expectedMoveCount int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[id]
	if !ok || gs.FinishedAt != nil {
		return store.ErrSessionFinished
	}
	if gs.MoveCount != expectedMoveCount {
		return store.ErrStaleMoveCount
	}
	return nil
}

func (f *FakeStore) InsertSimultaneousCommit(_ context.Context, c store.SimultaneousCommit) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Commits == nil {
		f.Commits = make(map[uuid.UUID][]store.SimultaneousCommit)
	}
	for _, e := range f.Commits[c.SessionID] {
		if e.PhaseID == c.PhaseID && e.PlayerID == c.PlayerID {
			return false, nil
		}
	}
	if c.CommittedAt.IsZero() {
		c.CommittedAt = time.Now()
	}
	f.Commits[c.SessionID] = append(f.Commits[c.SessionID], c)
	return true, nil
}

func (f *FakeStore) ListSimultaneousCommits(_ context.Context, sessionID uuid.UUID, phaseID int) ([]store.SimultaneousCommit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.SimultaneousCommit
	for _, c := range f.Commits[sessionID] {
		if c.PhaseID == phaseID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *FakeStore) DeleteSimultaneousCommits(_ context.Context, sessionID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.Commits, sessionID)
	return nil
}

func (f *FakeStore) ListSessionMoves(_ context.Context, sessionID uuid.UUID, _, _ int) ([]store.Move, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Moves[sessionID], nil
}

func (f *FakeStore) GetMoveAt(_ context.Context, sessionID uuid.UUID, moveNumber int) (store.Move, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.Moves[sessionID] {
		if m.MoveNumber == moveNumber {
			return m, nil
		}
	}
	return store.Move{}, ErrNotFound
}

// --- Results -----------------------------------------------------------------

func (f *FakeStore) CreateGameResult(_ context.Context, params store.CreateGameResultParams) (store.GameResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Mirrors game_results_session_id_key: one result per session.
	if _, ok := f.GameResults[params.SessionID]; ok {
		return store.GameResult{}, store.ErrSessionFinished
	}
	r := store.GameResult{
		ID:        uuid.New(),
		SessionID: params.SessionID,
		GameID:    params.GameID,
		WinnerID:  params.WinnerID,
		LoserID:   params.LoserID,
		IsDraw:    params.IsDraw,
		EndedBy:   params.EndedBy,
		CreatedAt: time.Now(),
	}
	if params.Team != nil {
		team := *params.Team
		r.Team = &team
	}
	f.GameResults[params.SessionID] = r
	if f.GameResultPlayers == nil {
		f.GameResultPlayers = map[uuid.UUID][]store.GameResultPlayer{}
	}
	f.GameResultPlayers[params.SessionID] = append([]store.GameResultPlayer(nil), params.Players...)
	return r, nil
}

// WithTx executes fn with the same FakeStore — in-memory operations are
// already atomic so no real transaction is needed.
func (f *FakeStore) WithTx(_ context.Context, fn func(store.Store) error) error {
	return fn(f)
}

func (f *FakeStore) GetGameResult(_ context.Context, sessionID uuid.UUID) (store.GameResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.GameResults[sessionID]
	if !ok {
		return store.GameResult{}, ErrNotFound
	}
	return r, nil
}

func (f *FakeStore) GetPlayerStats(_ context.Context, playerID uuid.UUID) (store.PlayerStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return store.PlayerStats{PlayerID: playerID}, nil
}

func (f *FakeStore) ListPlayerGameStats(_ context.Context, playerID uuid.UUID) ([]store.PlayerGameStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if stats, ok := f.GameStats[playerID]; ok {
		return stats, nil
	}
	return []store.PlayerGameStats{}, nil
}

func (f *FakeStore) ListPlayerHistory(_ context.Context, _ uuid.UUID, _, _ int) ([]store.GameResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []store.GameResult{}, nil
}

// --- Rematch -----------------------------------------------------------------

func (f *FakeStore) UpsertRematchVote(_ context.Context, sessionID, playerID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	votes := f.RematchVotes[sessionID]
	for _, v := range votes {
		if v.PlayerID == playerID {
			return nil // already voted
		}
	}
	f.RematchVotes[sessionID] = append(votes, store.RematchVote{
		SessionID: sessionID,
		PlayerID:  playerID,
		VotedAt:   time.Now(),
	})
	return nil
}

func (f *FakeStore) ListRematchVotes(_ context.Context, sessionID uuid.UUID) ([]store.RematchVote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.RematchVotes[sessionID], nil
}

func (f *FakeStore) DeleteRematchVotes(_ context.Context, sessionID uuid.UUID) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := int64(len(f.RematchVotes[sessionID]))
	delete(f.RematchVotes, sessionID)
	return n, nil
}

// --- Session events ----------------------------------------------------------

func (f *FakeStore) BulkCreateSessionEvents(ctx context.Context, params []store.CreateSessionEventParams) error {
	if f.OnBulkCreateSessionEvents != nil {
		return f.OnBulkCreateSessionEvents(ctx, params)
	}
	return nil
}

func (f *FakeStore) ListSessionEvents(ctx context.Context, sessionID uuid.UUID) ([]store.SessionEvent, error) {
	if f.OnListSessionEvents != nil {
		return f.OnListSessionEvents(ctx, sessionID)
	}
	return nil, nil
}

// --- Pause / resume votes ----------------------------------------------------

func (f *FakeStore) VotePause(_ context.Context, sessionID uuid.UUID, playerID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Sessions[sessionID]; !ok {
		return false, ErrNotFound
	}
	for _, id := range f.PauseVoteMap[sessionID] {
		if id == playerID {
			return f.checkAllVotedByID(sessionID, f.PauseVoteMap[sessionID]), nil
		}
	}
	f.PauseVoteMap[sessionID] = append(f.PauseVoteMap[sessionID], playerID)
	return f.checkAllVotedByID(sessionID, f.PauseVoteMap[sessionID]), nil
}

func (f *FakeStore) ClearPauseVotes(_ context.Context, sessionID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.PauseVoteMap[sessionID] = []uuid.UUID{}
	return nil
}

func (f *FakeStore) VoteResume(_ context.Context, sessionID uuid.UUID, playerID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Sessions[sessionID]; !ok {
		return false, ErrNotFound
	}
	for _, id := range f.ResumeVoteMap[sessionID] {
		if id == playerID {
			return f.checkAllVotedByID(sessionID, f.ResumeVoteMap[sessionID]), nil
		}
	}
	f.ResumeVoteMap[sessionID] = append(f.ResumeVoteMap[sessionID], playerID)
	return f.checkAllVotedByID(sessionID, f.ResumeVoteMap[sessionID]), nil
}

func (f *FakeStore) ClearResumeVotes(_ context.Context, sessionID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ResumeVoteMap[sessionID] = []uuid.UUID{}
	return nil
}

func (f *FakeStore) CountPauseVotes(_ context.Context, sessionID uuid.UUID) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.PauseVoteMap[sessionID]), nil
}

func (f *FakeStore) CountResumeVotes(_ context.Context, sessionID uuid.UUID) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.ResumeVoteMap[sessionID]), nil
}

// --- Ready handshake ---------------------------------------------------------

func (f *FakeStore) VoteReady(_ context.Context, sessionID uuid.UUID, playerID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[sessionID]
	if !ok {
		return false, ErrNotFound
	}
	if gs.FinishedAt != nil {
		return false, store.ErrSessionFinished
	}
	playerStr := playerID.String()
	for _, v := range gs.ReadyPlayers {
		if v == playerStr {
			// Matches PGStore: only the completing vote reports allVoted.
			return false, nil
		}
	}
	gs.ReadyPlayers = append(gs.ReadyPlayers, playerStr)
	f.Sessions[sessionID] = gs
	return f.checkAllVoted(sessionID, gs.ReadyPlayers), nil
}

func (f *FakeStore) ClearReadyVotes(_ context.Context, sessionID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	gs.ReadyPlayers = []string{}
	f.Sessions[sessionID] = gs
	return nil
}

func (f *FakeStore) ForceCloseSession(_ context.Context, sessionID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	gs, ok := f.Sessions[sessionID]
	if !ok || gs.FinishedAt != nil {
		return store.ErrSessionFinished
	}
	now := time.Now()
	gs.FinishedAt = &now
	gs.SuspendedAt = nil
	gs.SuspendedReason = nil
	f.Sessions[sessionID] = gs
	return nil
}

// checkAllVoted es el original — recibe []string, usado para ready players.
// Compares total vote count (including bots) against total player count.
// The PG store requires every human seat to have voted and ignores bot votes;
// bots auto-confirm before any human vote, so counting every seat here gives
// the same result in every flow the runtime has.
func (f *FakeStore) checkAllVoted(sessionID uuid.UUID, votes []string) bool {
	gs, ok := f.Sessions[sessionID]
	if !ok {
		return false
	}
	return len(votes) >= len(f.RoomPlayers[gs.RoomID])
}

// checkAllVotedByID — recibe []uuid.UUID, usado para pause/resume votes.
// Only counts human players (excludes bots), matching the real PG store behavior
// where the SQL query filters with p.is_bot = FALSE.
func (f *FakeStore) checkAllVotedByID(sessionID uuid.UUID, votes []uuid.UUID) bool {
	gs, ok := f.Sessions[sessionID]
	if !ok {
		return false
	}
	withdrawn := f.Withdrawals[sessionID]
	counted := 0
	for _, v := range votes {
		if !slices.Contains(withdrawn, v) {
			counted++
		}
	}
	humans := 0
	for _, rp := range f.RoomPlayers[gs.RoomID] {
		p, ok := f.Players[rp.PlayerID]
		if (!ok || !p.IsBot) && !slices.Contains(withdrawn, rp.PlayerID) {
			humans++
		}
	}
	return counted >= humans
}

// --- Match history -----------------------------------------------------------

func (f *FakeStore) ListPlayerMatches(_ context.Context, _ uuid.UUID, _, _ int) ([]store.MatchHistoryEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return nil, nil
}

func (f *FakeStore) CountPlayerMatches(_ context.Context, _ uuid.UUID) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return 0, nil
}

// --- Player settings ---------------------------------------------------------

// --- Admin stats -------------------------------------------------------------

func (f *FakeStore) CountActiveRooms(_ context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, r := range f.Rooms {
		if r.DeletedAt == nil && (r.Status == store.RoomStatusWaiting || r.Status == store.RoomStatusInProgress) {
			count++
		}
	}
	return count, nil
}

func (f *FakeStore) CountActiveSessions(_ context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, gs := range f.Sessions {
		if gs.FinishedAt == nil && gs.DeletedAt == nil {
			count++
		}
	}
	return count, nil
}

func (f *FakeStore) CountTotalPlayers(_ context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, p := range f.Players {
		if p.DeletedAt == nil && !p.IsBot {
			count++
		}
	}
	return count, nil
}

func (f *FakeStore) CountSessionsToday(_ context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	today := time.Now().Truncate(24 * time.Hour)
	for _, gs := range f.Sessions {
		if gs.DeletedAt == nil && !gs.StartedAt.Before(today) {
			count++
		}
	}
	return count, nil
}

// --- Cleanup -----------------------------------------------------------------

func (f *FakeStore) DeleteUnstartedRankedRooms(_ context.Context, _ []uuid.UUID, _ time.Duration) (int, error) {
	return 0, nil
}

func (f *FakeStore) CancelUnstartedRankedRoom(_ context.Context, roomID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.Rooms[roomID]
	if !ok || r.DeletedAt != nil || r.Status != store.RoomStatusWaiting {
		return false, nil
	}
	if f.RoomSettings[roomID]["session_mode"] != string(store.SessionModeRanked) {
		return false, nil
	}
	for _, gs := range f.Sessions {
		if gs.RoomID == roomID {
			return false, nil
		}
	}
	delete(f.Rooms, roomID)
	delete(f.RoomPlayers, roomID)
	delete(f.RoomSettings, roomID)
	return true, nil
}

func (f *FakeStore) CleanupOrphanRooms(_ context.Context, waitingMaxAge, finishedMaxAge time.Duration) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	now := time.Now()
	for id, r := range f.Rooms {
		if r.DeletedAt != nil {
			continue
		}
		if r.Status == store.RoomStatusWaiting && now.Sub(r.UpdatedAt) > waitingMaxAge {
			if len(f.RoomPlayers[id]) == 0 {
				delete(f.Rooms, id)
				count++
			}
		}
		if r.Status == store.RoomStatusFinished && now.Sub(r.UpdatedAt) > finishedMaxAge {
			now := time.Now()
			r.DeletedAt = &now
			f.Rooms[id] = r
			count++
		}
	}
	return count, nil
}

// --- Exec (used by test migrations) ------------------------------------------

func (f *FakeStore) Exec(_ context.Context, _ string) error { return nil }

// --- Event outbox ------------------------------------------------------------

func (f *FakeStore) InsertOutboxTask(_ context.Context, t taskoutbox.Task) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.OutboxTasks = append(f.OutboxTasks, t)
	return nil
}

// FakeOutboxEvent is an outbox row in the FakeStore.
type FakeOutboxEvent struct {
	store.OutboxEvent
	Published bool
	Attempts  int
}

func (f *FakeStore) InsertOutboxEvent(_ context.Context, e store.OutboxEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.Outbox {
		if o.EventID == e.EventID {
			return errors.New("duplicate outbox event_id")
		}
	}
	f.Outbox = append(f.Outbox, FakeOutboxEvent{OutboxEvent: e})
	return nil
}

// RelayOutbox holds the store lock while publishing, which serializes relays
// the way row locks do in Postgres.
func (f *FakeStore) RelayOutbox(_ context.Context, filter store.OutboxFilter, publish func(store.OutboxEvent) error) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	published, claimed := 0, 0
	for i := range f.Outbox {
		o := &f.Outbox[i]
		if o.Published || (filter.EventID != nil && o.EventID != *filter.EventID) {
			continue
		}
		if claimed == limit {
			break
		}
		claimed++
		o.Attempts++
		if err := publish(o.OutboxEvent); err != nil {
			break
		}
		o.Published = true
		published++
	}
	return published, nil
}

func (f *FakeStore) PruneOutbox(_ context.Context, _ time.Duration) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.Outbox[:0]
	pruned := 0
	for _, o := range f.Outbox {
		if o.Published {
			pruned++
			continue
		}
		kept = append(kept, o)
	}
	f.Outbox = kept
	return pruned, nil
}
