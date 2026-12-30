package rating_test

import (
	"testing"

	"github.com/recess/shared/domain/rating"
)

// A draw is neither a win nor a loss, even when the lower-rated player
// gains MMR from it. It breaks both streaks, so the streak multiplier only
// ever reflects consecutive decisive results.
func TestEngine_DrawBetweenUnequalPlayers_ResetsStreaks(t *testing.T) {
	e := rating.NewDefaultEngine()
	strong, weak := newPair(1700, 1400)
	strong.WinStreak = 4
	weak.LossStreak = 4

	deltas, err := play1v1(e, strong, weak, 1, 1)
	if err != nil {
		t.Fatalf("ProcessMatch: %v", err)
	}
	if deltas["a"] >= 0 || deltas["b"] <= 0 {
		t.Fatalf("precondition: draw should move MMR toward the weaker player, got %v", deltas)
	}
	for _, p := range []*rating.Player{strong, weak} {
		if p.WinStreak != 0 || p.LossStreak != 0 {
			t.Errorf("%s: draw must reset streaks, got win=%d loss=%d", p.ID, p.WinStreak, p.LossStreak)
		}
	}
}

// In a free-for-all where one player wins and the rest share last place,
// every loser is on a loss streak, regardless of how the tie among them
// moves their MMR.
func TestEngine_MultiTeam_StreaksFollowPlacement(t *testing.T) {
	e := rating.NewDefaultEngine()
	winner := rating.NewPlayer("w")
	// A heavy favourite who still loses: ties with weaker losers push its
	// pairwise delta further down, a weak loser's pairwise delta is pulled up.
	weakLoser := rating.NewPlayer("weak")
	weakLoser.MMR = 1000
	weakLoser.WinStreak = 2
	strongLoser := rating.NewPlayer("strong")
	strongLoser.MMR = 2000

	result := &rating.MatchResult{Placements: []rating.Placement{
		{Team: &rating.Team{Players: []*rating.Player{winner}}, Rank: 1},
		{Team: &rating.Team{Players: []*rating.Player{weakLoser}}, Rank: 2},
		{Team: &rating.Team{Players: []*rating.Player{strongLoser}}, Rank: 2},
	}}
	deltas, err := e.ProcessMatch(result)
	if err != nil {
		t.Fatalf("ProcessMatch: %v", err)
	}
	if deltas["weak"] <= 0 {
		t.Fatalf("precondition: weak loser should gain MMR from the tie, got %.4f", deltas["weak"])
	}
	if winner.WinStreak != 1 || winner.LossStreak != 0 {
		t.Errorf("winner: want win=1 loss=0, got win=%d loss=%d", winner.WinStreak, winner.LossStreak)
	}
	for _, p := range []*rating.Player{weakLoser, strongLoser} {
		if p.LossStreak != 1 || p.WinStreak != 0 {
			t.Errorf("%s: want win=0 loss=1, got win=%d loss=%d", p.ID, p.WinStreak, p.LossStreak)
		}
	}
}
