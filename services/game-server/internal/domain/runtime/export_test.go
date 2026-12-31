package runtime

import "github.com/google/uuid"

// BotTurnInFlight reports whether svc has a bot turn running for sessionID.
func BotTurnInFlight(svc *Service, sessionID uuid.UUID) bool {
	svc.botTurns.mu.Lock()
	defer svc.botTurns.mu.Unlock()
	_, busy := svc.botTurns.inFlight[sessionID]
	return busy
}
