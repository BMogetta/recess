package runtime

import (
	"testing"

	sharedEvents "github.com/recess/shared/events"
)

func TestRankPlayers(t *testing.T) {
	sp := func(id, outcome string) sharedEvents.SessionPlayer {
		return sharedEvents.SessionPlayer{PlayerID: id, Outcome: outcome}
	}
	cases := []struct {
		name        string
		players     []sharedEvents.SessionPlayer
		surrendered []string
		want        map[string]int
	}{
		{
			name:        "surrender then a normal win: the leaver is below the loser",
			players:     []sharedEvents.SessionPlayer{sp("a", "forfeit"), sp("b", "loss"), sp("c", "win")},
			surrendered: []string{"a"},
			want:        map[string]int{"c": 1, "b": 2, "a": 3},
		},
		{
			name:        "two surrenders: the earliest is last",
			players:     []sharedEvents.SessionPlayer{sp("a", "forfeit"), sp("b", "forfeit"), sp("c", "win"), sp("d", "loss")},
			surrendered: []string{"b", "a"},
			want:        map[string]int{"c": 1, "d": 2, "a": 3, "b": 4},
		},
		{
			name:        "draw among those still playing",
			players:     []sharedEvents.SessionPlayer{sp("a", "draw"), sp("b", "draw"), sp("c", "forfeit")},
			surrendered: []string{"c"},
			want:        map[string]int{"a": 1, "b": 1, "c": 2},
		},
		{
			name:    "plain two-player win",
			players: []sharedEvents.SessionPlayer{sp("a", "win"), sp("b", "loss")},
			want:    map[string]int{"a": 1, "b": 2},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rankPlayers(tc.players, tc.surrendered)
			for _, p := range tc.players {
				if p.Rank != tc.want[p.PlayerID] {
					t.Errorf("%s: rank %d, want %d", p.PlayerID, p.Rank, tc.want[p.PlayerID])
				}
			}
		})
	}
}
