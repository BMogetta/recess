package bot_test

import (
	"context"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// deciderAdapter picks its move directly and records who asked.
type deciderAdapter struct {
	stubAdapter
	asked engine.PlayerID
}

func (d *deciderAdapter) Decide(_ bot.BotGameState, playerID engine.PlayerID) (bot.BotMove, error) {
	d.asked = playerID
	return bot.MoveFromPayload(map[string]any{"action": "play", "card_id": float64(3)})
}

// An adapter implementing Decider is asked for the move; the search never runs.
func TestDecideMove_UsesDecider(t *testing.T) {
	adapter := &deciderAdapter{}
	searched := false
	search := func(context.Context, bot.BotGameState, engine.PlayerID, bot.BotAdapter, bot.BotConfig) (bot.BotMove, error) {
		searched = true
		return "", bot.ErrNoMoves
	}
	bp := bot.NewBotPlayer("coop", adapter, bot.BotConfig{MaxThinkTime: time.Second}, search)

	payload, err := bp.DecideMove(context.Background(), engine.GameState{CurrentPlayerID: engine.PlayerID(bp.ID.String())})
	if err != nil {
		t.Fatalf("DecideMove: %v", err)
	}
	if searched {
		t.Error("search ran although the adapter implements Decider")
	}
	if adapter.asked != engine.PlayerID(bp.ID.String()) {
		t.Errorf("Decide asked for %q, want the bot %q", adapter.asked, bp.ID)
	}
	if payload["action"] != "play" || payload["card_id"] != float64(3) {
		t.Errorf("payload = %v", payload)
	}
}
