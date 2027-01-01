package runtime

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// BotTurnInFlight reports whether svc has a bot turn running for sessionID.
func BotTurnInFlight(svc *Service, sessionID uuid.UUID) bool {
	svc.botTurns.mu.Lock()
	defer svc.botTurns.mu.Unlock()
	_, busy := svc.botTurns.inFlight[sessionID]
	return busy
}

// SetBotTurnRetryDelay shortens the delay before a failed bot turn is
// played again, for the duration of the test.
func SetBotTurnRetryDelay(t *testing.T, d time.Duration) {
	old := botTurnRetryDelay
	botTurnRetryDelay = d
	t.Cleanup(func() { botTurnRetryDelay = old })
}

// BotTurnMaxRetries is how many times a failed bot turn is played again.
const BotTurnMaxRetries = botTurnMaxRetries
