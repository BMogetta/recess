package runner

import (
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
)

func TestOutcomeFromResult_Cooperative(t *testing.T) {
	res := engine.CooperativeResult(engine.TeamVictory, 25, 25)
	if got := outcomeFromResult(&res, "bot"); got != "team_victory" {
		t.Fatalf("outcome = %q, want team_victory", got)
	}
}
