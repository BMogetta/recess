package borderwatch

import (
	"math/rand"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"
)

// claimTable gives alice (seat 0) a full side on post 0 and bob the given
// partial side; every other card is in the Troop Deck unless moved.
func claimTable(mine, theirs []Card) table {
	tb := emptyTable(false)
	put(&tb, 0, 0, mine...)
	put(&tb, 1, 0, theirs...)
	return tb
}

func canClaim(tb *table, seat, post int) bool {
	return tb.claimable(seat, post, tb.publicPool())
}

// moveToDiscard takes c out of the deck (if there) and discards it.
func discardCard(tb *table, c Card) { tb.discard = append(tb.discard, c) }

func TestClaim_WorkedExample(t *testing.T) {
	// Section 7: CRIMSON 9-8-7 is the strongest Royal Phalanx left once it
	// is on the board; an opponent who cannot reach 24 cannot stop it.
	tb := claimTable([]Card{tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7)},
		[]Card{tc("SAPPHIRE", 2), tc("SAPPHIRE", 3)})
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("worked example must be claimable")
	}
	st := stateOf(t, tb)
	if wireOf(t, st).Posts[0].ClaimableBy != alice {
		t.Fatal("claimable_by must name alice")
	}
	st = mustApply(t, st, alice, claim(0))
	if wireOf(t, st).Posts[0].Owner != alice {
		t.Fatal("post not secured")
	}
	if st.CurrentPlayerID != alice || wireOf(t, st).Phase != "claim" {
		t.Fatal("claiming must not end the turn")
	}
}

func TestClaim_TieWithAPossibleCompletionBlocks(t *testing.T) {
	mine := []Card{tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7)}
	theirs := []Card{tc("AMBER", 9), tc("AMBER", 8)}

	// AMBER 7 is still unplayed: AMBER 9-8-7 would tie, which counts against
	// the claimant.
	tb := claimTable(mine, theirs)
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("a possible tie must block the claim")
	}

	// The claimant holding AMBER 7 does not help: hands are not public.
	tb = claimTable(mine, theirs)
	give(&tb, 0, tc("AMBER", 7))
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("the claimant's own hand must not be excluded")
	}

	// Discarded: AMBER 7 is gone, the best completion is a 23-point banner.
	tb = claimTable(mine, theirs)
	discardCard(&tb, tc("AMBER", 7))
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("a discarded card must be excluded from the pool")
	}

	// On another post: also excluded.
	tb = claimTable(mine, theirs)
	put(&tb, 0, 4, tc("AMBER", 7))
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("a card on the board must be excluded from the pool")
	}
}

func TestClaim_StrictlyBeatenCompletionBlocks(t *testing.T) {
	mine := []Card{tc("CRIMSON", 6), tc("CRIMSON", 7), tc("CRIMSON", 8)}
	tb := claimTable(mine, []Card{tc("AMBER", 9)})
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("AMBER 7-8-9 is still possible and beats 21")
	}
	// Bury AMBER 8 and every other 9-8 color run: SAPPHIRE/EMERALD/... 9s
	// stay, but AMBER can no longer reach a run above 21.
	tb = claimTable(mine, []Card{tc("AMBER", 9)})
	discardCard(&tb, tc("AMBER", 8))
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("without AMBER 8 the opponent's best is a 9-high banner")
	}
}

func TestClaim_EmptyOpponentSide(t *testing.T) {
	// 3-card side, nothing on the other side: the whole pool may complete.
	tb := claimTable([]Card{tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7)}, nil)
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("other factions can still make a 7-8-9 run and tie")
	}
	for f := 1; f < numFactions; f++ {
		discardCard(&tb, troopCard(f, 9))
	}
	tb.decks[deckTroop] = nil
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("with every other 9 gone, 24 is unbeatable")
	}
}

func TestClaim_Trench(t *testing.T) {
	mine := []Card{tc("CRIMSON", 6), tc("CRIMSON", 7), tc("CRIMSON", 8), tc("CRIMSON", 9)}
	tb := emptyTable(false)
	tb.posts[0].trench = true
	put(&tb, 0, 0, mine...)
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("other factions' 6-7-8-9 tie at 30")
	}
	tb = emptyTable(false)
	tb.posts[0].trench = true
	put(&tb, 0, 0, mine...)
	for f := 1; f < numFactions; f++ {
		discardCard(&tb, troopCard(f, 9))
	}
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("without other 9s the best 4-card run is 26")
	}
	// Three cards on a Trench post are not a full side.
	tb = emptyTable(false)
	tb.posts[0].trench = true
	put(&tb, 0, 0, mine[:3]...)
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("a 3-card side on a Trench post is not full")
	}
	// Opponent with one slot left on a Trench post: four of a kind of 2s
	// vs a 4-card mixed run.
	tb = emptyTable(false)
	tb.posts[0].trench = true
	put(&tb, 0, 0, tc("CRIMSON", 2), tc("SAPPHIRE", 3), tc("AMBER", 4), tc("SLATE", 5))
	put(&tb, 1, 0, tc("CRIMSON", 1), tc("SAPPHIRE", 1), tc("AMBER", 1))
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("a fourth 1 makes four of a kind, which beats a run")
	}
	for _, f := range []int{2, 4, 5} {
		discardCard(&tb, troopCard(f, 1))
	}
	tb.decks[deckTroop] = nil
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("with every other 1 gone the opponent is stuck at Brute Force")
	}
}

func TestClaim_Blizzard(t *testing.T) {
	tb := emptyTable(false)
	tb.posts[0].blizzard = true
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("SAPPHIRE", 8), tc("AMBER", 7))
	put(&tb, 1, 0, tc("SLATE", 1), tc("PURPLE", 1))
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("1+1+9 = 11 cannot reach 24")
	}
	tb = emptyTable(false)
	tb.posts[0].blizzard = true
	put(&tb, 0, 0, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3))
	put(&tb, 1, 0, tc("SLATE", 2), tc("PURPLE", 1))
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("under Blizzard a Royal Phalanx of 6 loses to any 3+ completion")
	}
	// Both full under Blizzard: higher sum wins even against a run.
	tb = emptyTable(false)
	tb.posts[0].blizzard = true
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("SAPPHIRE", 9), tc("AMBER", 1))
	put(&tb, 1, 0, tc("SLATE", 4), tc("SLATE", 5), tc("SLATE", 6))
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) || canClaim(&tb, 1, 0) {
		t.Fatal("19 beats 15 under Blizzard")
	}
}

func TestClaim_BothFull(t *testing.T) {
	tb := emptyTable(false)
	put(&tb, 1, 0, tc("SLATE", 4), tc("SLATE", 5), tc("SLATE", 6))
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("SAPPHIRE", 9), tc("AMBER", 9))
	fillDeck(&tb)
	if !canClaim(&tb, 1, 0) || canClaim(&tb, 0, 0) {
		t.Fatal("the Royal Phalanx must win")
	}
}

func TestClaim_BothFullTieGoesToFirstFilled(t *testing.T) {
	tb := emptyTable(false)
	put(&tb, 0, 0, tc("CRIMSON", 4), tc("CRIMSON", 5))
	put(&tb, 1, 0, tc("SAPPHIRE", 4), tc("SAPPHIRE", 5), tc("SAPPHIRE", 6)) // bob fills first
	put(&tb, 0, 0, tc("CRIMSON", 6))
	fillDeck(&tb)
	if !canClaim(&tb, 1, 0) || canClaim(&tb, 0, 0) {
		t.Fatal("equal formations: the side filled first wins")
	}
}

func TestClaim_SideMustBeFull(t *testing.T) {
	tb := claimTable([]Card{tc("CRIMSON", 9), tc("CRIMSON", 8)}, nil)
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("a side with an open slot cannot claim")
	}
	st := stateOf(t, tb)
	mustReject(t, st, alice, claim(0))
	mustReject(t, st, alice, claim(9))
	mustReject(t, st, alice, claim(-1))
}

func TestClaim_EmptyPoolCannotComplete(t *testing.T) {
	// Every Troop card is on the board or discarded except none: the
	// opponent's 2 open slots can never be filled from public cards.
	tb := emptyTable(false)
	put(&tb, 0, 0, tc("CRIMSON", 1), tc("SAPPHIRE", 2), tc("AMBER", 4))
	put(&tb, 1, 0, tc("SLATE", 9))
	for c := Card(0); c < numTroops; c++ {
		if tb.publicPool().has(c) {
			tb.discard = append(tb.discard, c)
		}
	}
	if tb.publicPool() != 0 {
		t.Fatal("pool not empty")
	}
	if !canClaim(&tb, 0, 0) {
		t.Fatal("no completion exists, so even Brute Force 7 can claim")
	}
}

func TestClaim_OrdersModeIgnoresUnplayedWilds(t *testing.T) {
	tb := emptyTable(true)
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7))
	put(&tb, 1, 0, tc("AMBER", 9), tc("AMBER", 8))
	discardCard(&tb, tc("AMBER", 7))
	give(&tb, 1, OrdChampion) // could tie as AMBER 7, but it is not a Troop card
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("unplayed wilds must be ignored by the proof")
	}
}

func TestClaim_PlayedWildsCount(t *testing.T) {
	// A Champion already on the opponent's side is part of its formation.
	tb := emptyTable(true)
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7))
	put(&tb, 1, 0, tc("AMBER", 9), OrdChampion)
	fillDeck(&tb)
	if canClaim(&tb, 0, 0) {
		t.Fatal("Champion as AMBER 8 plus AMBER 7 ties")
	}
	// A Champion on the claimant's side takes its best value.
	tb = emptyTable(true)
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("CRIMSON", 8), OrdChampion)
	put(&tb, 1, 0, tc("AMBER", 2), tc("AMBER", 3))
	fillDeck(&tb)
	if !canClaim(&tb, 0, 0) {
		t.Fatal("CRIMSON 9-8 + Champion is a 24 Royal Phalanx")
	}
}

func TestClaim_OnlyAtStartOfTurn(t *testing.T) {
	tb := emptyTable(true)
	put(&tb, 0, 0, tc("CRIMSON", 9), tc("CRIMSON", 8), tc("CRIMSON", 7))
	put(&tb, 1, 0, tc("SAPPHIRE", 2), tc("SAPPHIRE", 3))
	put(&tb, 0, 1, tc("EMERALD", 9), tc("EMERALD", 8), tc("EMERALD", 7))
	put(&tb, 1, 1, tc("SLATE", 1), tc("PURPLE", 1))
	give(&tb, 0, tc("AMBER", 1))
	fillDeck(&tb)
	st := stateOf(t, tb)
	// Two claims in one claim phase are fine.
	st = mustApply(t, st, alice, claim(0))
	mustReject(t, st, alice, claim(0)) // already secured
	// After a play the turn is in its draw phase: no more claims.
	st = mustApply(t, st, alice, play(tc("AMBER", 1), 5))
	if wireOf(t, st).Phase != "draw" {
		t.Fatalf("phase = %s", wireOf(t, st).Phase)
	}
	mustReject(t, st, alice, claim(1))
	st = mustApply(t, st, alice, draw("troop"))
	if st.CurrentPlayerID != bob {
		t.Fatal("turn did not pass")
	}
	mustReject(t, st, bob, claim(1))
}

// TestClaim_MatchesBruteForceInRandomPositions plays random games and, for
// every full side, compares claimable with a brute-force enumeration of the
// opponent's completions (when they are few enough to enumerate).
func TestClaim_MatchesBruteForceInRandomPositions(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	checked := 0
	games := 30
	if arena.Light() {
		games = 3
	}
	for g := 0; g < games; g++ {
		mode := ModeBase
		if g%2 == 1 {
			mode = ModeOrders
		}
		st := mustNewGame(t, mode, int64(g))
		for step := 0; step < 400; step++ {
			if over, _ := game.IsOver(st); over {
				break
			}
			tb := tableOf(t, st)
			pool := tb.publicPool()
			for i := range tb.posts {
				po := &tb.posts[i]
				for seat := 0; seat < 2; seat++ {
					if !po.contested() || !po.full(seat) {
						continue
					}
					opp := &po.sides[1-seat]
					k := po.capacity() - int(opp.n)
					if k > 2 && popcount(pool) > 20 {
						continue
					}
					checked++
					got := tb.claimable(seat, i, pool)
					want := bruteClaimable(&tb, seat, i, pool)
					if got != want {
						t.Fatalf("game %d step %d post %d seat %d: claimable %v, brute force %v", g, step, i, seat, got, want)
					}
				}
			}
			moves := allLegalMoves(&tb, int(tb.current))
			m := moves[rng.Intn(len(moves))]
			payload, _ := m.Payload()
			st = mustApply(t, st, string(st.CurrentPlayerID), payload)
		}
	}
	if checked < 50 {
		t.Fatalf("only %d claim checks ran", checked)
	}
}

func bruteClaimable(tb *table, seat, i int, pool troopMask) bool {
	po := &tb.posts[i]
	split := func(cs []Card) (troops, wilds []Card) {
		for _, c := range cs {
			if c.isTroop() {
				troops = append(troops, c)
			} else {
				wilds = append(wilds, c)
			}
		}
		return
	}
	mt, mw := split(po.sides[seat].list())
	mine := bruteBest(mt, mw, 0, 0, po.blizzard)
	ot, ow := split(po.sides[1-seat].list())
	k := po.capacity() - len(ot) - len(ow)
	if k == 0 {
		theirs := bruteBest(ot, ow, 0, 0, po.blizzard)
		if mine != theirs {
			return mine > theirs
		}
		return po.sides[seat].filledAt < po.sides[1-seat].filledAt
	}
	return mine > bruteBest(ot, ow, k, pool, po.blizzard)
}
