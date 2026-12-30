package bot

import (
	"encoding/json"
	"fmt"

	"github.com/recess/game-server/internal/domain/engine"
)

// concreteState wraps engine.GameState and implements BotGameState.
type concreteState struct {
	state engine.GameState
}

// NewBotState wraps an engine.GameState in a BotGameState.
func NewBotState(s engine.GameState) BotGameState {
	return &concreteState{state: s}
}

func (c *concreteState) EngineState() engine.GameState {
	return c.state
}

// Clone deep-copies the state with engine.DeepCopyData: a hand-written copy
// that returns exactly what a JSON round-trip would (the encoding the
// runtime persists to Postgres), without paying for encoding/json on every
// one of the thousands of clones a search makes.
func (c *concreteState) Clone() BotGameState {
	return &concreteState{state: engine.GameState{
		CurrentPlayerID: c.state.CurrentPlayerID,
		Data:            engine.DeepCopyData(c.state.Data),
	}}
}

// Payload deserializes a BotMove back into the map[string]any payload
// expected by the runtime's ApplyMove. Returns an error if the move is
// not valid JSON.
func (m BotMove) Payload() (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(m), &payload); err != nil {
		return nil, fmt.Errorf("bot: BotMove.Payload: %w", err)
	}
	return payload, nil
}

// MoveFromPayload serializes a map[string]any payload into a BotMove.
// Returns an error if the payload cannot be marshaled.
func MoveFromPayload(payload map[string]any) (BotMove, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("bot: MoveFromPayload: %w", err)
	}
	return BotMove(b), nil
}
