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
