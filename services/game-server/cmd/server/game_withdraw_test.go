package main

import (
	"testing"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
)

// A surrender in a competitive game of three or more players removes the
// player and lets the others play on, which needs engine.Withdrawer. This
// binary registers every game, so a new multiplayer game cannot ship
// without it.
func TestMultiplayerCompetitiveGamesImplementWithdrawer(t *testing.T) {
	for _, g := range games.All() {
		if g.MaxPlayers() <= 2 || engine.IsCooperative(g) {
			continue
		}
		if _, ok := g.(engine.Withdrawer); !ok {
			t.Errorf("%s seats up to %d players but does not implement engine.Withdrawer", g.ID(), g.MaxPlayers())
		}
	}
}
