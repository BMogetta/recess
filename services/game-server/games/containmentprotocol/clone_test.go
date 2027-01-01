package containmentprotocol

import (
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// TestClone_MatchesJSONAndSharesNothing checks the adapter's state clone on
// random reachable states. The bot decides through bot.Decider, but
// ApplyMove, Determinize and the MCTS fallback still clone, so the
// hand-written copy must equal the JSON round-trip it replaced and share
// nothing with its source.
func TestClone_MatchesJSONAndSharesNothing(t *testing.T) {
	games := int64(6)
	if arena.Light() {
		games = 2
	}
	a := NewAdapter()
	for seed := int64(0); seed < games; seed++ {
		n, variant := 2+int(seed%4), VariantBase
		if seed%2 == 1 {
			variant = VariantAdvanced
		}
		st, err := newSeededGame(players(n), variant, seed)
		if err != nil {
			t.Fatal(err)
		}
		for steps := 0; steps < arena.Sized(200, 30); steps++ {
			view := a.game.FilterState(st, st.CurrentPlayerID)
			for _, es := range []engine.GameState{st, roundtrip(t, st), view} {
				arena.CheckEngineClone(t, es)
				arena.CheckJSONClone(t, &simState{es: es})
			}
			arena.CheckJSONClone(t, a.Determinize(&simState{es: st}, st.CurrentPlayerID))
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

func BenchmarkClone(b *testing.B) {
	st, err := newSeededGame(players(4), VariantAdvanced, 1)
	if err != nil {
		b.Fatal(err)
	}
	s := bot.BotGameState(&simState{es: arena.JSONRoundTrip(b, st)})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}
