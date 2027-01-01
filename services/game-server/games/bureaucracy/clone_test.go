package bureaucracy

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// TestClone_MatchesJSONAndSharesNothing checks the state clone on random
// reachable states. The bot decides through bot.Decider, but ApplyMove,
// Determinize and the MCTS fallback still clone, so the copy must equal the
// JSON round-trip and share nothing with its source.
func TestClone_MatchesJSONAndSharesNothing(t *testing.T) {
	a := NewAdapter()
	for seed := int64(0); seed < int64(arena.Sized(6, 2)); seed++ {
		st, err := newSeededGame(players(2+int(seed%5)), seed)
		if err != nil {
			t.Fatal(err)
		}
		for steps := 0; steps < arena.Sized(150, 30); steps++ {
			view := a.game.FilterState(st, st.CurrentPlayerID)
			for _, es := range []engine.GameState{st, roundtrip(t, st), view} {
				arena.CheckEngineClone(t, es)
				arena.CheckJSONClone(t, bot.NewBotState(es))
			}
			arena.CheckJSONClone(t, a.Determinize(bot.NewBotState(st), st.CurrentPlayerID))
			if over, _ := a.game.IsOver(st); over {
				break
			}
			m, err := a.Decide(bot.NewBotState(st), st.CurrentPlayerID)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := m.Payload()
			st = mustApply(t, st, st.CurrentPlayerID, payload)
		}
	}
}
