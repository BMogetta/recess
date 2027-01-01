// Package engine defines the core interfaces and types for the Recess game engine.
// Any board game can be added as a plugin by implementing the Game interface.
package engine

import "time"

// PlayerID is a unique identifier for a player.
type PlayerID string

// Player represents a participant in a game session.
type Player struct {
	ID       PlayerID `json:"id"`
	Username string   `json:"username"`
}

// Move represents an action taken by a player during their turn.
// The Payload field is game-specific and interpreted by each Game implementation.
type Move struct {
	PlayerID  PlayerID       `json:"player_id"`
	Payload   map[string]any `json:"payload"`
	Timestamp time.Time      `json:"timestamp"`
	// FromTurnTimer is set by the runtime only for the move a turn timeout
	// applies (TurnTimeoutHandler.TimeoutMove). Games use it to refuse the
	// same payload when a client sends it. Never serialized.
	FromTurnTimer bool `json:"-"`
}

// GameState holds the full state of an in-progress game.
// The Data field is game-specific and opaque to the engine.
type GameState struct {
	CurrentPlayerID PlayerID       `json:"current_player_id"`
	Data            map[string]any `json:"data"`
}

// ResultStatus represents the outcome of a completed game.
type ResultStatus string

const (
	ResultWin  ResultStatus = "win"
	ResultDraw ResultStatus = "draw"
	// ResultCooperative ends a cooperative game: the players won or lost
	// together, Result.Team carries the shared outcome and WinnerID is nil.
	ResultCooperative ResultStatus = "cooperative"
)

// TeamOutcome is the shared outcome of a cooperative game.
type TeamOutcome string

const (
	// TeamVictory: the team reached the game's full objective.
	TeamVictory TeamOutcome = "victory"
	// TeamDefeat: the game beat the team (or the session was abandoned).
	TeamDefeat TeamOutcome = "defeat"
	// TeamCompleted: the game reached its normal end without a full victory
	// or a defeat. The score is the result.
	TeamCompleted TeamOutcome = "completed"
)

// TeamResult is the result every player of a cooperative game shares.
type TeamResult struct {
	Outcome  TeamOutcome `json:"outcome"`
	Score    int         `json:"score"`
	MaxScore int         `json:"max_score"`
}

// Result is returned when a game is over.
type Result struct {
	Status   ResultStatus `json:"status"`
	WinnerID *PlayerID    `json:"winner_id,omitempty"`
	// LoserID is set by games that end with one loser and no single winner
	// (Status ResultWin). Every other player still in the game wins; WinnerID
	// stays nil unless a single player is left besides the loser.
	LoserID *PlayerID `json:"loser_id,omitempty"`
	// EndedBy is set by the runtime (not by game plugins) to communicate the
	// game-over reason to WS clients. Plugins leave it empty.
	EndedBy string `json:"ended_by,omitempty"`
	// Team is set only by cooperative games (Status ResultCooperative).
	Team *TeamResult `json:"team,omitempty"`
}

// CooperativeResult builds the Result a cooperative game returns from IsOver.
func CooperativeResult(outcome TeamOutcome, score, maxScore int) Result {
	return Result{
		Status: ResultCooperative,
		Team:   &TeamResult{Outcome: outcome, Score: score, MaxScore: maxScore},
	}
}

// Game is the interface every board game plugin must implement.
// The engine calls these methods to manage the game lifecycle without
// knowing anything about the specific rules.
type Game interface {
	// ID returns a unique string identifier for the game type (e.g. "chess", "checkers").
	ID() string

	// Name returns a human-readable name for the game.
	Name() string

	// MinPlayers returns the minimum number of players a table needs. It is
	// 2 or more for every game: one player alone plays only a game that
	// implements SoloGame, in a solo room.
	MinPlayers() int

	// MaxPlayers returns the maximum number of players allowed.
	MaxPlayers() int

	// Init sets up the initial game state for the given players.
	Init(players []Player) (GameState, error)

	// ValidateMove checks whether a move is legal given the current state.
	// Returns an error describing why the move is invalid, or nil if valid.
	ValidateMove(state GameState, move Move) error

	// ApplyMove applies a validated move and returns the new game state.
	ApplyMove(state GameState, move Move) (GameState, error)

	// IsOver checks whether the game has ended.
	// Returns (true, result) if the game is over, (false, {}) otherwise.
	IsOver(state GameState) (bool, Result)
}

// Registry is a read-only store of available games.
// Implement this interface to provide game lookup to the lobby.
type Registry interface {
	Get(id string) (Game, error)
}

// StateFilter is an optional interface a Game can implement when different
// players must receive different views of the same game state.
// If a game does not implement this interface, the full state is broadcast
// to all players unchanged.
//
// FilterState must return a state safe to send to playerID:
//   - strip other players' hands from the returned state
//   - strip chancellor_choices when playerID is not the active player
//   - spectators pass playerID == "" and receive a view with all hands empty
type StateFilter interface {
	FilterState(state GameState, playerID PlayerID) GameState
}

// MovePayloadFilter is an optional interface for games whose move payloads
// carry hidden information (for example the cards a player keeps or returns
// to the deck). FilterMovePayload returns the payload as viewer may see it
// while the session is still active. It must not mutate payload.
type MovePayloadFilter interface {
	FilterMovePayload(payload map[string]any, mover, viewer PlayerID) map[string]any
}

// FinishedRedactor is an optional interface for games whose state or move
// payloads hold secrets that stay hidden after the game ends (which tile a
// player lost, the seed of the server's random choices). A finished session
// is a public replay that otherwise serves every state and move in full.
// The session read routes (GET /sessions/{id}, /history and /events) pass
// every state and move payload of a finished session through these methods,
// for every reader, players included. The live game_over broadcast is still
// each player's StateFilter view. Games without it replay exactly as stored.
//
// RedactFinishedState receives either the stored state (a move's
// state_after) or a reader's StateFilter view of it (the session state), so
// it must accept both. RedactFinishedMovePayload receives a recorded move
// payload without any state, so it removes whatever could name a secret at
// any point of the game. Neither may mutate its argument.
type FinishedRedactor interface {
	RedactFinishedState(state GameState) GameState
	RedactFinishedMovePayload(payload map[string]any) map[string]any
}

// SettingsInitializer is an optional interface for games whose initial state
// depends on room settings (for example a match length declared through
// LobbySettingsProvider). When a game implements it, the lobby calls
// InitWithSettings with the room's settings instead of Init. Init must still
// work on its own and use the game's default settings.
type SettingsInitializer interface {
	InitWithSettings(players []Player, settings map[string]string) (GameState, error)
}

// CooperativeGame is an optional interface that declares a game cooperative:
// every player is on one team against the game. Its IsOver returns
// CooperativeResult instead of a winner. The platform then records a team
// result with no per-player win or loss, never rates the session, and refuses
// to start it in ranked mode.
//
// AbandonedResult returns the team result the platform records when it ends
// the session itself before the game does (a surrender or a ready timeout).
// The outcome should be TeamDefeat.
type CooperativeGame interface {
	AbandonedResult(state GameState) TeamResult
}

// Withdrawer is an optional interface for competitive games that go on when
// a player leaves. Every competitive game that seats more than two players
// must implement it. When a player surrenders, the platform calls Withdraw
// instead of ending the session: it removes playerID from the game for good
// (they never take another turn, score or win) and returns the new state.
// If it was playerID's turn, the turn passes on. The game then ends by its
// own rule through IsOver, which must report the end once a single player
// is left (of a table: a solo session, see SoloGame, started with one
// player and never withdraws, so a game that is also a SoloGame records at
// Init that it runs solo and does not apply this rule then). The platform
// records the surrender as a move, places a withdrawn player last among
// those still playing, and lists them in the finished event. Withdraw
// returns an error when playerID is not in the game.
type Withdrawer interface {
	Withdraw(state GameState, playerID PlayerID) (GameState, error)
}

// IsCooperative reports whether g implements CooperativeGame.
func IsCooperative(g Game) bool {
	_, ok := g.(CooperativeGame)
	return ok
}

// SoloGame is an optional interface for a game that one player can play
// alone against the game, under its solo rules. The lobby then offers a solo
// room for it. A solo session starts with exactly one player (Init gets a
// one-element slice: that is how the game knows it runs solo), its IsOver
// must return CooperativeResult, and it is never rated or ranked. It has no
// turn timer and cannot be paused.
//
// SoloAbandonedResult returns the result the platform records when it ends
// a solo session itself (a surrender, an idle expiry, a ready timeout) or
// when IsOver ends a solo session without a team result. The outcome should
// be TeamDefeat. Every team result needs a MaxScore: a game without a
// natural maximum reports its theoretical one.
//
// A cooperative game that adds solo implements SoloAbandonedResult too,
// usually delegating to AbandonedResult.
type SoloGame interface {
	SoloAbandonedResult(state GameState) TeamResult
}

// SupportsSolo reports whether g implements SoloGame.
func SupportsSolo(g Game) bool {
	_, ok := g.(SoloGame)
	return ok
}

// TurnTimeoutHandler is an optional interface a Game can implement to provide
// a custom move payload when a player's turn times out.
// The timer calls ApplyMove with the returned payload instead of applying
// the platform-level penalty directly.
// The move is applied on behalf of the timed-out player (state.CurrentPlayerID).
//
// penalty is the platform-level timeout penalty from the game config
// (e.g. "lose_turn", "lose_game"). Games may use it to vary behavior or
// ignore it and always apply their own semantics.
type TurnTimeoutHandler interface {
	TimeoutMove(penalty string) map[string]any
}

// SimultaneousGame is an optional interface for games with simultaneous
// phases, where several players each choose a move against the same state
// (one shared dice roll, for example) and the choices are revealed together.
// See docs/engine/simultaneous-turns.md for the full contract.
//
// While a phase collects moves the runtime validates each one with
// ValidateMove against the phase's state and holds it server-side, without
// applying it: the state does not change until every listed player has
// committed. A committed move is final. Once the last one is in, the runtime
// applies them all with ApplyMove, in the order SimultaneousPlayers lists
// the players, records each as a move and only then calls IsOver.
// ApplyMove must therefore accept every move that passed ValidateMove
// against the phase's state, whatever its position in that order.
//
// CurrentPlayerID does not authorize moves during a phase; set it to "" so
// clients and tools that read it do not show one player on the move.
type SimultaneousGame interface {
	// SimultaneousPlayers returns the players who each owe one move in the
	// simultaneous phase state is in, in the order their moves are applied
	// at reveal. An empty result means state is not in a phase: the turn
	// belongs to CurrentPlayerID as usual. The list changes only through
	// ApplyMove or Withdraw (Withdraw removes the leaver from it).
	SimultaneousPlayers(state GameState) []PlayerID

	// SimultaneousTimeoutMove returns the move committed for player when the
	// phase deadline passes before they commit one. It must pass
	// ValidateMove for state with FromTurnTimer set. penalty is the game
	// config's timeout penalty, as for TurnTimeoutHandler.
	SimultaneousTimeoutMove(state GameState, player PlayerID, penalty string) map[string]any
}

// SimultaneousPlayers returns the players of the simultaneous phase state is
// in, or nil when g has no simultaneous phases or state is not in one.
func SimultaneousPlayers(g Game, state GameState) []PlayerID {
	sg, ok := g.(SimultaneousGame)
	if !ok {
		return nil
	}
	return sg.SimultaneousPlayers(state)
}
