package borderwatch

import (
	"math/rand"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// TestClone_MatchesJSONAndSharesNothing checks both clones a search makes on
// random reachable states: the engine-backed root (hand-written copy, which
// must equal the JSON round-trip it replaced) and the simulation state
// (which must equal its source and share nothing with it).
func TestClone_MatchesJSONAndSharesNothing(t *testing.T) {
	seeds, plies := int64(4), 120
	if arena.Light() {
		seeds, plies = 1, 60
	}
	a := NewAdapter()
	rng := rand.New(rand.NewSource(5))
	for _, mode := range []string{ModeBase, ModeOrders} {
		for seed := int64(0); seed < seeds; seed++ {
			for _, st := range midGameStates(t, mode, seed, plies) {
				view := game.FilterState(st, st.CurrentPlayerID)
				for _, es := range []engine.GameState{st, roundtrip(t, st), view} {
					arena.CheckEngineClone(t, es)
				}
				s := a.Determinize(toBotState(view), st.CurrentPlayerID)
				for ply := 0; ply < 6 && !a.IsTerminal(s); ply++ {
					arena.CheckSimClone(t, s)
					moves := a.ValidMoves(s)
					s = a.ApplyMove(s, moves[rng.Intn(len(moves))])
				}
			}
		}
	}
}

func BenchmarkCloneEngineState(b *testing.B) {
	s := toBotState(searchPosition(&testing.T{}))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}

func BenchmarkCloneSimState(b *testing.B) {
	root := searchPosition(&testing.T{})
	s := NewAdapter().Determinize(toBotState(root), root.CurrentPlayerID)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}
