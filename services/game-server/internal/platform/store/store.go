package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/recess/shared/taskoutbox"
)

// ErrSessionFinished is returned by session writes that require an active
// session when the session is already finished (or does not exist). It is
// the finish-once guard: of several concurrent finish paths, exactly one
// FinishSession call succeeds.
var ErrSessionFinished = errors.New("session already finished")

// ErrStaleMoveCount is returned by UpdateSessionState when the session is no
// longer on the expected turn: another move or a timeout got there first.
var ErrStaleMoveCount = errors.New("session moved past the expected turn")

// ErrActiveSessionExists is returned by CreateGameSession when the room
// already has an active (unfinished, not deleted) session: another start
// won the race. The database enforces it with a partial unique index.
var ErrActiveSessionExists = errors.New("room already has an active session")

// Errors returned by AddPlayerToRoomNextSeat.
var (
	ErrSeatRoomNotFound   = errors.New("room not found")
	ErrSeatRoomNotWaiting = errors.New("room is not in waiting state")
	ErrSeatAlreadyInRoom  = errors.New("player is already in the room")
	ErrSeatRoomFull       = errors.New("room is full")
)

// --- Models ------------------------------------------------------------------

type Player struct {
	ID        uuid.UUID  `json:"id"`
	Username  string     `json:"username"`
	Role      PlayerRole `json:"role"`
	AvatarURL *string    `json:"avatar_url,omitempty"`
	// IsBot is true for fill bots and named bots.
	// Set at insert time via CreateBotPlayer — never mutated after creation.
	IsBot bool `json:"is_bot"`
	// BotProfile labels the bot's difficulty ("easy" | "medium" | "hard" |
	// "aggressive") for UI badges and future param lookups. Nil for humans;
	// a CHECK on the players table enforces that humans never carry one.
	BotProfile *string    `json:"bot_profile,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
}

type PlayerRole string

const (
	RolePlayer  PlayerRole = "player"
	RoleManager PlayerRole = "manager"
	RoleOwner   PlayerRole = "owner"
)

type RoomStatus string

const (
	RoomStatusWaiting    RoomStatus = "waiting"
	RoomStatusInProgress RoomStatus = "in_progress"
	RoomStatusFinished   RoomStatus = "finished"
)

type Room struct {
	ID              uuid.UUID  `json:"id"`
	Code            string     `json:"code"`
	GameID          string     `json:"game_id"`
	OwnerID         uuid.UUID  `json:"owner_id"`
	Status          RoomStatus `json:"status"`
	MaxPlayers      int        `json:"max_players"`
	TurnTimeoutSecs *int       `json:"turn_timeout_secs,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}

type RoomPlayer struct {
	RoomID   uuid.UUID `json:"room_id"`
	PlayerID uuid.UUID `json:"player_id"`
	Seat     int       `json:"seat"`
	JoinedAt time.Time `json:"joined_at"`
}

type RoomSetting struct {
	RoomID    uuid.UUID `json:"room_id"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SessionMode controls whether rating changes apply after the session ends.
type SessionMode string

const (
	SessionModeCasual SessionMode = "casual"
	SessionModeRanked SessionMode = "ranked"
)

// RankedRoomSetting is the room setting that marks a ranked room, set to
// SessionModeRanked when match-service creates the room. It is not a lobby
// setting, so players can neither set nor change it.
const RankedRoomSetting = "session_mode"

// PlayerInGame is the live game one player is seated in, with what deciding
// whether others may watch it needs: the session mode, the room's
// allow_spectators and room_visibility settings, and every seated player.
type PlayerInGame struct {
	PlayerID        uuid.UUID
	RoomID          uuid.UUID
	GameID          string
	Mode            SessionMode
	AllowSpectators bool
	Private         bool
	SeatedPlayerIDs []uuid.UUID
}

type GameSession struct {
	ID              uuid.UUID   `json:"id"`
	RoomID          uuid.UUID   `json:"room_id"`
	GameID          string      `json:"game_id"`
	Name            *string     `json:"name,omitempty"`
	ReadyPlayers    []string    `json:"ready_players"`
	State           []byte      `json:"state"`
	Mode            SessionMode `json:"mode"`
	MoveCount       int         `json:"move_count"`
	SuspendCount    int         `json:"suspend_count"`
	SuspendedAt     *time.Time  `json:"suspended_at,omitempty"`
	SuspendedReason *string     `json:"suspended_reason,omitempty"`
	TurnTimeoutSecs *int        `json:"turn_timeout_secs,omitempty"`
	LastMoveAt      time.Time   `json:"last_move_at"`
	StartedAt       time.Time   `json:"started_at"`
	FinishedAt      *time.Time  `json:"finished_at,omitempty"`
	DeletedAt       *time.Time  `json:"deleted_at,omitempty"`
	// Solo marks a session one player plays alone against the game
	// (engine.SoloGame), started from a solo room. Never ranked.
	Solo bool `json:"solo,omitempty"`
}

type Move struct {
	ID         uuid.UUID `json:"id"`
	SessionID  uuid.UUID `json:"session_id"`
	PlayerID   uuid.UUID `json:"player_id"`
	Payload    []byte    `json:"payload"`
	StateAfter []byte    `json:"state_after,omitempty"`
	MoveNumber int       `json:"move_number"`
	AppliedAt  time.Time `json:"applied_at"`
}

// SimultaneousCommit is a move committed in a simultaneous phase
// (engine.SimultaneousGame) and not revealed yet. It is server-only: no
// client sees its payload before the phase reveals, so it has no JSON form.
type SimultaneousCommit struct {
	SessionID uuid.UUID
	// PhaseID is the session's move_count while the phase collects moves.
	PhaseID  int
	PlayerID uuid.UUID
	Payload  []byte
	// FromTimer marks the default move committed when the phase deadline
	// passed (engine.SimultaneousGame.SimultaneousTimeoutMove).
	FromTimer   bool
	CommittedAt time.Time
}

// TimeoutPenalty defines what happens when a player's turn expires.
type TimeoutPenalty string

const (
	PenaltyLoseTurn TimeoutPenalty = "lose_turn"
	PenaltyLoseGame TimeoutPenalty = "lose_game"
)

// GameConfig holds the configurable defaults for a specific game.
type GameConfig struct {
	GameID             string         `json:"game_id"`
	DefaultTimeoutSecs int            `json:"default_timeout_secs"`
	MinTimeoutSecs     int            `json:"min_timeout_secs"`
	MaxTimeoutSecs     int            `json:"max_timeout_secs"`
	TimeoutPenalty     TimeoutPenalty `json:"timeout_penalty"`
}

type EndedBy string

const (
	EndedByNormal       EndedBy = "win"
	EndedByDraw         EndedBy = "draw"
	EndedByForfeit      EndedBy = "forfeit"
	EndedByTimeout      EndedBy = "timeout"
	EndedByReadyTimeout EndedBy = "ready_timeout"
	EndedBySuspended    EndedBy = "suspended"
	// EndedByAdmin: a manager force-closed the session. Every player's
	// outcome is OutcomeAborted; the session is not rated.
	EndedByAdmin EndedBy = "admin"
)

type GameResult struct {
	ID        uuid.UUID  `json:"id"`
	SessionID uuid.UUID  `json:"session_id"`
	GameID    string     `json:"game_id"`
	WinnerID  *uuid.UUID `json:"winner_id,omitempty"`
	// LoserID is set only for a game with one loser and no single winner
	// (engine.Result.LoserID): every other player still in the game won.
	LoserID      *uuid.UUID `json:"loser_id,omitempty"`
	IsDraw       bool       `json:"is_draw"`
	EndedBy      EndedBy    `json:"ended_by"`
	DurationSecs *int       `json:"duration_secs,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	// Team is set only for cooperative games.
	Team *TeamResult `json:"team,omitempty"`
}

// TeamResult is the shared result of a cooperative game (game_results
// team_outcome, team_score and team_max_score).
type TeamResult struct {
	Outcome  string `json:"outcome"` // "victory" | "defeat" | "completed"
	Score    int    `json:"score"`
	MaxScore int    `json:"max_score"`
}

// MatchHistoryEntry is a GameResult enriched with the queried player's outcome.
type MatchHistoryEntry struct {
	ID                 uuid.UUID  `json:"id"`
	SessionID          uuid.UUID  `json:"session_id"`
	GameID             string     `json:"game_id"`
	Outcome            Outcome    `json:"outcome"`
	EndedBy            EndedBy    `json:"ended_by"`
	DurationSecs       *int       `json:"duration_secs,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	OpponentID         *uuid.UUID `json:"opponent_id,omitempty"`
	OpponentUsername   *string    `json:"opponent_username,omitempty"`
	OpponentIsBot      *bool      `json:"opponent_is_bot,omitempty"`
	OpponentBotProfile *string    `json:"opponent_bot_profile,omitempty"`
	// Team is set only for sessions against the game (cooperative games and
	// solo sessions); the opponent fields then name a teammate.
	Team *TeamResult `json:"team,omitempty"`
	// Solo marks a solo session: the player alone against the game, so the
	// opponent fields are empty.
	Solo bool `json:"solo,omitempty"`
}

type Outcome string

const (
	OutcomeWin     Outcome = "win"
	OutcomeLoss    Outcome = "loss"
	OutcomeDraw    Outcome = "draw"
	OutcomeForgeit Outcome = "forfeit"
	// OutcomeCooperative is every player's outcome in a cooperative game
	// (except one who surrendered): the team result is on the game result,
	// so the player neither won nor lost on their own.
	OutcomeCooperative Outcome = "cooperative"
	// OutcomeAborted is every player's outcome in a session an admin
	// force-closed (EndedByAdmin): nobody won or lost.
	OutcomeAborted Outcome = "aborted"
)

type GameResultPlayer struct {
	ResultID uuid.UUID `json:"result_id"`
	PlayerID uuid.UUID `json:"player_id"`
	Seat     int       `json:"seat"`
	Outcome  Outcome   `json:"outcome"`
}

type RematchVote struct {
	SessionID uuid.UUID `json:"session_id"`
	PlayerID  uuid.UUID `json:"player_id"`
	VotedAt   time.Time `json:"voted_at"`
}

// --- Store interface ---------------------------------------------------------

// Store is the interface for all database operations.
// Both the real pgx implementation and the fake test implementation satisfy this.
type Store interface {
	// Players
	CreatePlayer(ctx context.Context, username string) (Player, error)
	// CreateBotPlayer inserts a player with is_bot = TRUE. profile labels its
	// personality ("easy", "medium", ...); empty stores NULL.
	CreateBotPlayer(ctx context.Context, username, profile string) (Player, error)
	GetPlayer(ctx context.Context, id uuid.UUID) (Player, error)
	GetPlayerByUsername(ctx context.Context, username string) (Player, error)

	// Rooms
	CreateRoom(ctx context.Context, params CreateRoomParams) (Room, error)
	GetRoom(ctx context.Context, id uuid.UUID) (Room, error)
	GetRoomByCode(ctx context.Context, code string) (Room, error)
	UpdateRoomStatus(ctx context.Context, id uuid.UUID, status RoomStatus) error
	// ListWaitingRooms and CountWaitingRooms cover the rooms open to join:
	// waiting, not solo (max_players 1) and not ranked (RankedRoomSetting):
	// match-service fills and starts a ranked room, nobody joins it.
	ListWaitingRooms(ctx context.Context, limit, offset int) ([]Room, error)
	CountWaitingRooms(ctx context.Context) (int, error)
	SoftDeleteRoom(ctx context.Context, id uuid.UUID) error
	UpdateRoomOwner(ctx context.Context, roomID, newOwnerID uuid.UUID) error
	DeleteRoom(ctx context.Context, roomID uuid.UUID) error

	// Room settings
	GetRoomSettings(ctx context.Context, roomID uuid.UUID) (map[string]string, error)
	// SetRoomSetting upserts a single setting for a room.
	// The caller (lobby.validateSetting) is responsible for validating the key and value
	// before calling this method.
	SetRoomSetting(ctx context.Context, roomID uuid.UUID, key, value string) error

	// Room players
	// AddPlayerToRoom inserts a player at a caller-chosen seat. Use it only
	// for rooms nobody else can join yet (just created); otherwise use
	// AddPlayerToRoomNextSeat.
	AddPlayerToRoom(ctx context.Context, roomID, playerID uuid.UUID, seat int) error
	// AddPlayerToRoomNextSeat seats a player at the lowest free seat of a
	// waiting room. It locks the room row, re-checks status, membership and
	// capacity, and inserts in one transaction, so concurrent joins cannot
	// exceed max_players or share a seat. Returns the seat, or
	// ErrSeatRoomNotFound, ErrSeatRoomNotWaiting, ErrSeatAlreadyInRoom or
	// ErrSeatRoomFull.
	AddPlayerToRoomNextSeat(ctx context.Context, roomID, playerID uuid.UUID) (int, error)
	RemovePlayerFromRoom(ctx context.Context, roomID, playerID uuid.UUID) error
	ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]RoomPlayer, error)
	// IsPlayerInActiveRoom returns true if the player is in any room with
	// status 'waiting' or 'in_progress'. Used to prevent joining multiple rooms.
	// A seat whose player withdrew from the room's latest session after
	// taking it does not count: that player is free to create or join
	// another room. A seat taken again later (the room reopened) counts.
	IsPlayerInActiveRoom(ctx context.Context, playerID uuid.UUID) (bool, error)
	// RemoveWithdrawnSeats deletes the seats of roomID whose players withdrew
	// from sessionID and returns those players. A rematch calls it before it
	// reopens the room, so a withdrawn player is not pulled back into it. The
	// seats left are renumbered 0..n-1 in seat order under the room row lock,
	// so the freed seats leave no gap for the engine order, the fixed first
	// mover setting, results and events to disagree on.
	RemoveWithdrawnSeats(ctx context.Context, roomID, sessionID uuid.UUID) ([]uuid.UUID, error)
	// ListPlayersInGame returns, for each of playerIDs seated in an
	// in-progress room with an unfinished session, that room's game. Players
	// not in a game are absent. At most one entry per player.
	ListPlayersInGame(ctx context.Context, playerIDs []uuid.UUID) ([]PlayerInGame, error)

	// Game sessions
	// CreateGameSession returns ErrActiveSessionExists when the room already
	// has an active session.
	CreateGameSession(ctx context.Context, roomID uuid.UUID, gameID string, initialState []byte, turnTimeoutSecs *int, mode SessionMode) (GameSession, error)
	// CreateSoloGameSession creates a solo session: casual mode, no turn
	// timeout, solo set. Returns ErrActiveSessionExists like
	// CreateGameSession.
	CreateSoloGameSession(ctx context.Context, roomID uuid.UUID, gameID string, initialState []byte) (GameSession, error)
	GetGameSession(ctx context.Context, id uuid.UUID) (GameSession, error)
	GetGameResult(ctx context.Context, sessionID uuid.UUID) (GameResult, error)
	CountPauseVotes(ctx context.Context, sessionID uuid.UUID) (int, error)
	CountResumeVotes(ctx context.Context, sessionID uuid.UUID) (int, error)
	GetActiveSessionByRoom(ctx context.Context, roomID uuid.UUID) (GameSession, error)
	// UpdateSessionState writes state and bumps move_count, only if the
	// session is still at expectedMoveCount. Returns ErrSessionFinished if the
	// session is no longer active, ErrStaleMoveCount if it moved on.
	UpdateSessionState(ctx context.Context, id uuid.UUID, state []byte, expectedMoveCount int) error
	// FinishSession marks the session finished. Returns ErrSessionFinished if
	// it was already finished, so only one finish path can win.
	FinishSession(ctx context.Context, id uuid.UUID) error
	SuspendSession(ctx context.Context, id uuid.UUID, reason string) error
	ResumeSession(ctx context.Context, id uuid.UUID) error
	ListActiveSessions(ctx context.Context, playerID uuid.UUID) ([]GameSession, error)
	SoftDeleteSession(ctx context.Context, id uuid.UUID) error
	GetGameConfig(ctx context.Context, gameID string) (GameConfig, error)
	TouchLastMoveAt(ctx context.Context, sessionID uuid.UUID) error
	// CountFinishedSessions returns the number of completed sessions for a room.
	// Used by lobby.StartGame to detect rematches and apply rematch_first_mover_policy.
	CountFinishedSessions(ctx context.Context, roomID uuid.UUID) (int, error)
	// GetLastFinishedSession returns the most recently finished session for a room.
	// Returns an error if no finished session exists.
	GetLastFinishedSession(ctx context.Context, roomID uuid.UUID) (GameSession, error)
	// ListSessionsNeedingTimer returns active, non-suspended sessions with a
	// turn timeout configured, plus solo sessions (they have a ready timer
	// until they start). Used by TurnTimer.ReschedulePending on startup.
	ListSessionsNeedingTimer(ctx context.Context) ([]GameSession, error)
	// ListSessionsWithBots returns active, non-suspended casual sessions
	// whose player on the move is a bot or that seat a bot (who may owe a
	// move in a simultaneous phase). Used on startup to wake the bot turns a
	// restart interrupted.
	ListSessionsWithBots(ctx context.Context) ([]GameSession, error)
	// ListIdleSoloSessions returns up to limit unfinished solo sessions
	// whose last move is older than idleBefore, oldest first.
	ListIdleSoloSessions(ctx context.Context, idleBefore time.Time, limit int) ([]GameSession, error)
	// FinishIdleSoloSession finishes a solo session only if it is still
	// unfinished and idle since before idleBefore, in one compare-and-set.
	// It returns false when nothing matched (finished elsewhere, or a move
	// landed since it was listed).
	FinishIdleSoloSession(ctx context.Context, id uuid.UUID, idleBefore time.Time) (bool, error)

	// Moves
	RecordMove(ctx context.Context, params RecordMoveParams) (Move, error)
	ListSessionMoves(ctx context.Context, sessionID uuid.UUID, limit, offset int) ([]Move, error)
	GetMoveAt(ctx context.Context, sessionID uuid.UUID, moveNumber int) (Move, error)

	// Withdrawals: players who surrendered a session that went on without
	// them (engine.Withdrawer). RecordWithdrawal stores one with the move
	// number the surrender was recorded as; ListWithdrawals returns the
	// session's withdrawn players, earliest first.
	RecordWithdrawal(ctx context.Context, sessionID, playerID uuid.UUID, moveNumber int) error
	ListWithdrawals(ctx context.Context, sessionID uuid.UUID) ([]uuid.UUID, error)

	// Simultaneous phases (engine.SimultaneousGame): committed moves wait in
	// simultaneous_commits, never sent to clients, until the phase reveals.
	// LockSessionTurn takes the session row lock for the rest of the
	// transaction when the session is active and at expectedMoveCount, so
	// every commit, reveal, timeout and withdrawal of a phase is serialized.
	// Returns ErrSessionFinished or ErrStaleMoveCount otherwise. Call it
	// inside WithTx.
	LockSessionTurn(ctx context.Context, id uuid.UUID, expectedMoveCount int) error
	// InsertSimultaneousCommit stores c and reports true, or reports false
	// when c.PlayerID already committed in c.PhaseID (the earlier commit
	// stays).
	InsertSimultaneousCommit(ctx context.Context, c SimultaneousCommit) (bool, error)
	// ListSimultaneousCommits returns the moves committed in phaseID, oldest
	// first.
	ListSimultaneousCommits(ctx context.Context, sessionID uuid.UUID, phaseID int) ([]SimultaneousCommit, error)
	// DeleteSimultaneousCommits removes every commit of the session.
	DeleteSimultaneousCommits(ctx context.Context, sessionID uuid.UUID) error

	// Session events
	BulkCreateSessionEvents(ctx context.Context, params []CreateSessionEventParams) error
	ListSessionEvents(ctx context.Context, sessionID uuid.UUID) ([]SessionEvent, error)

	// Results
	// CreateGameResult records a session's result. Returns ErrSessionFinished
	// if the session already has one (one result per session).
	CreateGameResult(ctx context.Context, params CreateGameResultParams) (GameResult, error)
	GetPlayerStats(ctx context.Context, playerID uuid.UUID) (PlayerStats, error)
	// ListPlayerGameStats returns the player's stats per game they finished,
	// most played first. Aborted results are left out.
	ListPlayerGameStats(ctx context.Context, playerID uuid.UUID) ([]PlayerGameStats, error)
	ListPlayerHistory(ctx context.Context, playerID uuid.UUID, limit, offset int) ([]GameResult, error)
	ListPlayerMatches(ctx context.Context, playerID uuid.UUID, limit, offset int) ([]MatchHistoryEntry, error)
	CountPlayerMatches(ctx context.Context, playerID uuid.UUID) (int, error)

	// Rematch
	UpsertRematchVote(ctx context.Context, sessionID, playerID uuid.UUID) error
	ListRematchVotes(ctx context.Context, sessionID uuid.UUID) ([]RematchVote, error)
	// DeleteRematchVotes removes the session's votes and returns how many it
	// removed. Of two requests that both counted every vote, only one removes
	// any rows, so the caller that gets a non-zero count owns the rematch.
	DeleteRematchVotes(ctx context.Context, sessionID uuid.UUID) (int64, error)

	// Pause / resume votes
	VotePause(ctx context.Context, sessionID uuid.UUID, playerID uuid.UUID) (allVoted bool, err error)
	ClearPauseVotes(ctx context.Context, sessionID uuid.UUID) error
	VoteResume(ctx context.Context, sessionID uuid.UUID, playerID uuid.UUID) (allVoted bool, err error)
	ClearResumeVotes(ctx context.Context, sessionID uuid.UUID) error
	ForceCloseSession(ctx context.Context, sessionID uuid.UUID) error

	// Ready handshake
	VoteReady(ctx context.Context, sessionID uuid.UUID, playerID uuid.UUID) (allVoted bool, err error)
	ClearReadyVotes(ctx context.Context, sessionID uuid.UUID) error

	// Admin stats
	CountActiveRooms(ctx context.Context) (int, error)
	CountActiveSessions(ctx context.Context) (int, error)
	CountTotalPlayers(ctx context.Context) (int, error)
	CountSessionsToday(ctx context.Context) (int, error)

	// Cleanup
	// CleanupOrphanRooms deletes waiting rooms with 0 players older than
	// waitingMaxAge and finished rooms older than finishedMaxAge.
	// Returns the number of rooms cleaned up.
	CleanupOrphanRooms(ctx context.Context, waitingMaxAge, finishedMaxAge time.Duration) (int, error)
	// DeleteUnstartedRankedRooms deletes ranked rooms that any of playerIDs
	// sits in, still waiting with no session after olderThan. Such a room is
	// left behind when StartSession failed; it keeps its players busy.
	DeleteUnstartedRankedRooms(ctx context.Context, playerIDs []uuid.UUID, olderThan time.Duration) (int, error)
	// CancelUnstartedRankedRoom deletes roomID when it is a ranked room still
	// waiting with no session, whatever its age, and reports whether it did.
	// A room already gone, started or not ranked is left alone (false, nil),
	// so repeating the call is safe.
	CancelUnstartedRankedRoom(ctx context.Context, roomID uuid.UUID) (bool, error)

	// Task outbox
	// InsertOutboxTask records an Asynq task (audit:record) in task_outbox.
	// Call it inside WithTx so the task commits with the change it
	// describes; the shared/taskoutbox relay enqueues it.
	InsertOutboxTask(ctx context.Context, t taskoutbox.Task) error

	// Event outbox
	// InsertOutboxEvent records an event in the transactional outbox. Call it
	// inside WithTx so the event commits with the change it describes.
	InsertOutboxEvent(ctx context.Context, e OutboxEvent) error
	// RelayOutbox claims pending outbox events (one by EventID, or the oldest
	// Limit), calls publish for each and marks successes as published.
	// Rows claimed by a concurrent relay are skipped. Returns the number
	// published. Must not be called inside WithTx.
	RelayOutbox(ctx context.Context, f OutboxFilter, publish func(OutboxEvent) error) (int, error)
	// PruneOutbox deletes events published more than olderThan ago.
	PruneOutbox(ctx context.Context, olderThan time.Duration) (int, error)

	// Transactions
	// WithTx executes fn inside a database transaction. The Store passed to fn
	// routes all queries through the transaction. If fn returns an error or
	// panics, the transaction is rolled back; otherwise it is committed.
	WithTx(ctx context.Context, fn func(Store) error) error
}

// --- Params ------------------------------------------------------------------

type CreateRoomParams struct {
	Code            string
	GameID          string
	OwnerID         uuid.UUID
	MaxPlayers      int
	TurnTimeoutSecs *int
	// DefaultSettings is a map of key/value pairs to insert into room_settings
	// when the room is created. Populated by lobby.Service from engine.DefaultLobbySettings()
	// merged with any game-specific settings from engine.LobbySettingsProvider.
	DefaultSettings map[string]string
}

type RecordMoveParams struct {
	SessionID  uuid.UUID
	PlayerID   uuid.UUID
	Payload    []byte
	StateAfter []byte
	MoveNumber int
}

// OutboxEvent is a pending async event in the transactional outbox.
type OutboxEvent struct {
	EventID uuid.UUID
	Stream  string
	// Payload is the JSON document XADDed as the stream entry's payload field.
	Payload []byte
}

// OutboxFilter selects which pending outbox events RelayOutbox claims.
type OutboxFilter struct {
	// EventID restricts the relay to one event (the post-commit fast path).
	EventID *uuid.UUID
	// Limit caps the batch size when EventID is nil. Defaults to 100.
	Limit int
}

type CreateGameResultParams struct {
	SessionID uuid.UUID
	GameID    string
	WinnerID  *uuid.UUID
	// LoserID is set only for a game with one loser and no single winner.
	LoserID *uuid.UUID
	IsDraw  bool
	EndedBy EndedBy
	Players []GameResultPlayer
	// Team is set only for cooperative games.
	Team *TeamResult
}

// --- Query results -----------------------------------------------------------

// PlayerGameStats is one player's record in one game. GamesPlayed counts
// every finished result (cooperative ones and solo runs too); WinRate and the
// streaks only look at competitive table results (win, loss, draw, forfeit),
// so WinRate is nil when the player has none in that game. A streak is
// consecutive wins; a loss, draw or forfeit ends it, aborted and cooperative
// results and solo runs are skipped. Solo runs count only in GamesPlayed,
// Solo and BestSoloScore (nil without a solo run), never in the outcome
// counts.
type PlayerGameStats struct {
	GameID        string   `json:"game_id"`
	GamesPlayed   int      `json:"games_played"`
	Wins          int      `json:"wins"`
	Losses        int      `json:"losses"`
	Draws         int      `json:"draws"`
	Forfeits      int      `json:"forfeits"`
	Cooperative   int      `json:"cooperative"`
	Solo          int      `json:"solo"`
	BestSoloScore *int     `json:"best_solo_score,omitempty"`
	WinRate       *float64 `json:"win_rate,omitempty"`
	CurrentStreak int      `json:"current_streak"`
	BestStreak    int      `json:"best_streak"`
}

// PlayerStats is one player's totals across games. TotalGames counts every
// finished result (aborted ones excluded), solo runs included; the outcome
// counts leave solo runs out.
type PlayerStats struct {
	PlayerID   uuid.UUID `json:"player_id"`
	TotalGames int       `json:"total_games"`
	Wins       int       `json:"wins"`
	Losses     int       `json:"losses"`
	Draws      int       `json:"draws"`
	Forfeits   int       `json:"forfeits"`
}
