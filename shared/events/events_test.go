package events

import "testing"

func TestGameSessionFinished_Aborted(t *testing.T) {
	cases := map[string]bool{
		"win":               false,
		"draw":              false,
		"forfeit":           false,
		"timeout":           false,
		EndedByReadyTimeout: true,
		EndedByAdmin:        true,
	}
	for endedBy, want := range cases {
		if got := (GameSessionFinished{EndedBy: endedBy}).Aborted(); got != want {
			t.Errorf("Aborted() for ended_by=%q = %v, want %v", endedBy, got, want)
		}
	}
}

// A solo session is played against the game, so it counts as cooperative
// for consumers even if a producer forgets the cooperative marker.
func TestGameSessionFinished_IsCooperative(t *testing.T) {
	cases := map[string]struct {
		evt  GameSessionFinished
		want bool
	}{
		"competitive":       {GameSessionFinished{Players: []SessionPlayer{{Outcome: OutcomeWin}}}, false},
		"cooperative":       {GameSessionFinished{Cooperative: true}, true},
		"team only":         {GameSessionFinished{Team: &TeamResult{Outcome: "defeat"}}, true},
		"cooperative score": {GameSessionFinished{Players: []SessionPlayer{{Outcome: OutcomeCooperative}}}, true},
		"solo only":         {GameSessionFinished{Solo: true}, true},
	}
	for name, c := range cases {
		if got := c.evt.IsCooperative(); got != c.want {
			t.Errorf("%s: IsCooperative() = %v, want %v", name, got, c.want)
		}
	}
}
