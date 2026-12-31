package lobby

import (
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/store"
)

// seatedPlayers returns n room players in seat order and the engine players
// the lobby builds from them.
func seatedPlayers(n int) ([]store.RoomPlayer, []engine.Player) {
	rps := make([]store.RoomPlayer, n)
	eps := make([]engine.Player, n)
	for i := range n {
		id := uuid.New()
		rps[i] = store.RoomPlayer{PlayerID: id, Seat: i}
		eps[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	return rps, eps
}

func idPtr(id uuid.UUID) *uuid.UUID { return &id }

func TestResolveRematchFirstMover_SingleWinner(t *testing.T) {
	rps, eps := seatedPlayers(3)
	cases := []struct {
		name   string
		policy string
		winner int
		want   int
	}{
		{"winner_first picks the winner", "winner_first", 2, 2},
		{"loser_first picks the first non-winner seat", "loser_first", 0, 1},
		{"loser_first with the winner elsewhere", "loser_first", 2, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := store.GameResult{WinnerID: idPtr(rps[tc.winner].PlayerID)}
			got, err := resolveRematchFirstMover(tc.policy, "0", eps, rps, result)
			if err != nil {
				t.Fatalf("resolveRematchFirstMover: %v", err)
			}
			if got != tc.want {
				t.Errorf("seat = %d, want %d", got, tc.want)
			}
		})
	}
}

// A two-player one-loser game also names the winner: the winner path applies.
func TestResolveRematchFirstMover_WinnerAndLoser(t *testing.T) {
	rps, eps := seatedPlayers(2)
	result := store.GameResult{
		WinnerID: idPtr(rps[1].PlayerID),
		LoserID:  idPtr(rps[0].PlayerID),
	}
	for policy, want := range map[string]int{"winner_first": 1, "loser_first": 0} {
		got, err := resolveRematchFirstMover(policy, "0", eps, rps, result)
		if err != nil {
			t.Fatalf("%s: %v", policy, err)
		}
		if got != want {
			t.Errorf("%s: seat = %d, want %d", policy, got, want)
		}
	}
}

func TestResolveRematchFirstMover_OneLoser(t *testing.T) {
	cases := []struct {
		name    string
		players int
		policy  string
		loser   int
		want    int
	}{
		{"loser_first picks the loser", 3, "loser_first", 1, 1},
		{"loser_first picks the loser in the last seat", 4, "loser_first", 3, 3},
		{"winner_first picks the seat after the loser", 3, "winner_first", 1, 2},
		{"winner_first picks the seat after a loser in seat 0", 4, "winner_first", 0, 1},
		{"winner_first wraps past the last seat", 4, "winner_first", 3, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rps, eps := seatedPlayers(tc.players)
			result := store.GameResult{LoserID: idPtr(rps[tc.loser].PlayerID)}
			// The lobby does not promise the room players in seat order.
			reversed := make([]store.RoomPlayer, len(rps))
			for i, rp := range rps {
				reversed[len(rps)-1-i] = rp
			}
			for _, order := range [][]store.RoomPlayer{rps, reversed} {
				got, err := resolveRematchFirstMover(tc.policy, "0", eps, order, result)
				if err != nil {
					t.Fatalf("resolveRematchFirstMover: %v", err)
				}
				if got != tc.want {
					t.Errorf("seat = %d, want %d", got, tc.want)
				}
			}
		})
	}
}

// The loser left the room, or the result is a draw: no defined seat, so the
// policy falls back to a random seat in range.
func TestResolveRematchFirstMover_RandomFallback(t *testing.T) {
	rps, eps := seatedPlayers(3)
	results := map[string]store.GameResult{
		"loser no longer seated": {LoserID: idPtr(uuid.New())},
		"draw":                   {IsDraw: true},
	}
	for name, result := range results {
		for _, policy := range []string{"winner_first", "loser_first"} {
			got, err := resolveRematchFirstMover(policy, "0", eps, rps, result)
			if err != nil {
				t.Fatalf("%s %s: %v", name, policy, err)
			}
			if got < 0 || got >= len(eps) {
				t.Errorf("%s %s: seat = %d, out of range", name, policy, got)
			}
		}
	}
}
