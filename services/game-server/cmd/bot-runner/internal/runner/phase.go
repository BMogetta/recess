package runner

import (
	"slices"
	"time"

	"github.com/recess/game-server/internal/domain/engine"
)

// phaseStatus mirrors the `phase` field of move_applied payloads, of the
// simultaneous_commit event and of GET /sessions/{id}
// (defs/simultaneous_phase.json). It is present only while the session is in
// a simultaneous phase, where every listed player commits one move against
// the same state and CurrentPlayerID is empty.
type phaseStatus struct {
	PhaseID   int               `json:"phase_id"`
	Players   []engine.PlayerID `json:"players"`
	Committed []engine.PlayerID `json:"committed"`
	Pending   []engine.PlayerID `json:"pending"`
	// OwnMove is the caller's own committed move; only GET /sessions/{id}
	// sends it, so a bot that reconnects mid-phase knows it already
	// committed.
	OwnMove map[string]any `json:"own_move,omitempty"`
}

// commitEventPayload is the simultaneous_commit event: a player committed
// in a phase that still waits for others.
type commitEventPayload struct {
	SessionID string      `json:"session_id"`
	PlayerID  string      `json:"player_id"`
	Phase     phaseStatus `json:"phase"`
}

// sessionView is the subset of GET /sessions/{id} the bot plays from.
type sessionView struct {
	Session struct {
		SuspendedAt *time.Time `json:"suspended_at,omitempty"`
		// The turn's clock: it started at LastMoveAt and runs for
		// TurnTimeoutSecs (none when absent). MoveCount and LastMoveAt
		// identify the turn for pacing.
		MoveCount       int       `json:"move_count"`
		TurnTimeoutSecs *int      `json:"turn_timeout_secs,omitempty"`
		LastMoveAt      time.Time `json:"last_move_at"`
	} `json:"session"`
	State  engine.GameState `json:"state"`
	Result *engine.Result   `json:"result"`
	Phase  *phaseStatus     `json:"phase,omitempty"`
}

// noCommit is the committed-phase marker of a game in which the bot has not
// committed yet. Phase ids are move counts, so never negative.
const noCommit = -1

// owesMove reports whether the bot should act on state and phase: the player
// on the move in a turn-based state, or pending in a simultaneous phase it
// has not committed to yet. committedPhase is the last phase the bot
// committed in this game, which covers a phase status that predates the
// bot's own commit (an event in flight, a lagging poll).
func owesMove(bot engine.PlayerID, state engine.GameState, phase *phaseStatus, committedPhase int) bool {
	if phase == nil {
		return state.CurrentPlayerID == bot
	}
	return phase.PhaseID != committedPhase && phase.OwnMove == nil && slices.Contains(phase.Pending, bot)
}
