package runtime

import (
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// Timer abstracts turn and ready timer scheduling.
// Implementations must be safe for concurrent use.
//
// Turn timers are armed per turn: the turn is identified by
// session.MoveCount at the time of scheduling. A timer that fires after the
// session has moved on to a later turn is stale and must be ignored.
type Timer interface {
	// Schedule arms the turn timer for session.MoveCount using the session's
	// configured turn timeout.
	Schedule(session store.GameSession)
	// ScheduleIn arms the turn timer for session.MoveCount with a custom delay.
	ScheduleIn(session store.GameSession, delay time.Duration)
	// Cancel disarms the turn timer armed for session.MoveCount.
	Cancel(session store.GameSession)
	ScheduleReady(sessionID uuid.UUID, timeout time.Duration)
	CancelReady(sessionID uuid.UUID)
}

// ResumePenalty is the fraction of turn_timeout_secs given after a pause.
const ResumePenalty = 0.4
