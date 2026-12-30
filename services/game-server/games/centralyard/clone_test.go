package centralyard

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
	seeds, turns := int64(6), 80
	if arena.Light() {
		seeds, turns = 2, 40
	}
	a := newSeededAdapter(zeroProfile, 5)
	rng := rand.New(rand.NewSource(5))
	for seed := int64(0); seed < seeds; seed++ {
		for _, st := range midGameStates(t, seed, turns) {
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

// searchRoot is a mid-round position filtered for the player to move, as
// the bot-runner receives it.
func searchRoot(t testing.TB) engine.GameState {
	t.Helper()
	st := midGameStates(&testing.T{}, 21, 14)[14]
	return arena.JSONRoundTrip(t, game.FilterState(st, st.CurrentPlayerID))
}

func BenchmarkCloneEngineState(b *testing.B) {
	s := toBotState(searchRoot(b))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}

func BenchmarkCloneSimState(b *testing.B) {
	root := searchRoot(b)
	s := newSeededAdapter(zeroProfile, 1).Determinize(toBotState(root), root.CurrentPlayerID)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Clone()
	}
}
