package main

import (
	"testing"

	"github.com/recess/game-server/games"
)

// MinPlayers is the minimum for a table. One player alone plays only a game
// that implements engine.SoloGame, in a solo room; a minimum below 2 would
// let any table start with one seat and record a competitive result with
// the lone player as the winner. This binary registers every game.
func TestGamesNeedTwoPlayersForATable(t *testing.T) {
	for _, g := range games.All() {
		if g.MinPlayers() < 2 {
			t.Errorf("%s: MinPlayers() = %d, want 2 or more (solo play goes through engine.SoloGame)", g.ID(), g.MinPlayers())
		}
	}
}
