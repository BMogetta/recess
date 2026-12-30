package arena

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

func avg(total time.Duration, n int) time.Duration {
	if n == 0 {
		return 0
	}
	return (total / time.Duration(n)).Round(time.Millisecond)
}

// TournamentEnv enables the strength ladder; it plays dozens of full games
// at full search budget, too slow for the regular test run.
const TournamentEnv = "BOT_TOURNAMENT"

// Ladder is the profile pairs a ladder plays, weaker first.
var Ladder = [][2]string{{"easy", "medium"}, {"medium", "hard"}, {"easy", "hard"}}

// RunLadder plays base for every pair in Ladder and fails when the stronger
// profile does not win a strict majority of the decisive games. It skips
// unless BOT_TOURNAMENT is set; BOT_TOURNAMENT_PAIRS overrides base.Pairs.
func RunLadder(t *testing.T, base Series) {
	t.Helper()
	if os.Getenv(TournamentEnv) == "" {
		t.Skip("set " + TournamentEnv + "=1 to play the strength ladder")
	}
	if n, err := strconv.Atoi(os.Getenv(TournamentEnv + "_PAIRS")); err == nil && n > 0 {
		base.Pairs = n
	}
	for _, pair := range Ladder {
		s := base
		s.A, s.B = pair[0], pair[1]
		sc, err := s.Run(context.Background())
		if err != nil {
			t.Fatalf("%s vs %s: %v", s.A, s.B, err)
		}
		games := sc.A + sc.B + sc.Draws
		t.Logf("%s vs %s: %d games, %s %d, %s %d, draws %d (stalled %d), %.1f moves/game; search %s avg %v max %v, %s avg %v max %v",
			s.A, s.B, games, s.A, sc.A, s.B, sc.B, sc.Draws, sc.Stalls, float64(sc.Moves)/float64(max(games, 1)),
			s.A, avg(sc.ThinkA, sc.SearchesA), sc.MaxThinkA.Round(time.Millisecond),
			s.B, avg(sc.ThinkB, sc.SearchesB), sc.MaxThinkB.Round(time.Millisecond))
		// All draws means both play the game out perfectly (tictactoe at
		// these budgets); there is no strength left to separate.
		if sc.A+sc.B > 0 && sc.B <= sc.A {
			t.Errorf("%s did not beat %s: %d wins to %d", s.B, s.A, sc.B, sc.A)
		}
	}
}
