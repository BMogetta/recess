package rootaccess

import "testing"

func TestMatchWinner(t *testing.T) {
	players := []string{"p1", "p2", "p3"}
	cases := []struct {
		name        string
		tokens      map[string]int
		roundWinner string
		want        string
	}{
		{name: "nobody at the goal", tokens: map[string]int{"p1": 4, "p2": 4}, roundWinner: "p2", want: ""},
		{name: "round winner reaches it alone", tokens: map[string]int{"p1": 4, "p2": 5}, roundWinner: "p2", want: "p2"},
		{name: "Backdoor holder reaches it alone", tokens: map[string]int{"p1": 5, "p2": 3}, roundWinner: "p2", want: "p1"},
		{name: "both reach it, more tokens wins", tokens: map[string]int{"p1": 5, "p2": 6}, roundWinner: "p1", want: "p2"},
		{name: "both reach it tied, round winner wins over an earlier seat", tokens: map[string]int{"p1": 5, "p3": 5}, roundWinner: "p3", want: "p3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchWinner(players, tc.tokens, 5, tc.roundWinner); got != tc.want {
				t.Fatalf("matchWinner = %q, want %q", got, tc.want)
			}
		})
	}
}
