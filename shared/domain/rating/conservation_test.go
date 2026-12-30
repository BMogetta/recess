package rating_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/recess/shared/domain/rating"
)

// Root Access reports one winner and ties everyone else for last. With
// equal K for every player, the engine must stay zero-sum: the winner's
// gain equals the losers' combined loss, at every table size.
func TestEngine_OneWinnerRestTied_ZeroSum(t *testing.T) {
	for n := 3; n <= 5; n++ {
		t.Run(fmt.Sprintf("%dplayers", n), func(t *testing.T) {
			e := rating.NewDefaultEngine()
			placements := make([]rating.Placement, n)
			for i := range placements {
				rank := 2
				if i == 0 {
					rank = 1
				}
				placements[i] = rating.Placement{
					Team: &rating.Team{Players: []*rating.Player{rating.NewPlayer(fmt.Sprintf("p%d", i))}},
					Rank: rank,
				}
			}
			deltas, err := e.ProcessMatch(&rating.MatchResult{Placements: placements})
			if err != nil {
				t.Fatalf("ProcessMatch: %v", err)
			}
			sum := 0.0
			for _, d := range deltas {
				sum += d
			}
			if math.Abs(sum) > eps {
				t.Errorf("sum of deltas = %.4f, want 0 (deltas %v)", sum, deltas)
			}
		})
	}
}
