package borderwatch

import (
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/recess/game-server/internal/bot/arena"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
)

func TestRegistered(t *testing.T) {
	g, err := games.Get(gameID)
	if err != nil {
		t.Fatalf("not registered: %v", err)
	}
	if g.Name() != "Borderwatch" || g.MinPlayers() != 2 || g.MaxPlayers() != 2 {
		t.Fatal("unexpected metadata")
	}
	var _ engine.StateFilter = game
	var _ engine.MovePayloadFilter = game
	var _ engine.SettingsInitializer = game
	var _ engine.TurnTimeoutHandler = game
	var _ engine.LobbySettingsProvider = game
}

func TestCardNames(t *testing.T) {
	if len(cardByName) != numCards {
		t.Fatalf("%d names for %d cards", len(cardByName), numCards)
	}
	if tc("CRIMSON", 1).String() != "CRIMSON_1" || tc("SLATE", 9).String() != "SLATE_9" {
		t.Fatal("troop names")
	}
	if c, ok := parseCard("ORD_TRENCH"); !ok || c != OrdTrench {
		t.Fatal("order names")
	}
	if _, ok := parseCard("ORD_UNKNOWN"); ok {
		t.Fatal("unknown card parsed")
	}
}

func TestSetup(t *testing.T) {
	for _, mode := range []string{ModeBase, ModeOrders} {
		st := mustNewGame(t, mode, 5)
		tb := tableOf(t, st)
		limit := map[string]int{ModeBase: handBase, ModeOrders: handOrders}[mode]
		for p := 0; p < 2; p++ {
			if int(tb.hands[p].n) != limit {
				t.Fatalf("%s: hand %d, want %d", mode, tb.hands[p].n, limit)
			}
			if tb.hands[p].orders() != 0 {
				t.Fatalf("%s: starting hands are Troop cards only", mode)
			}
		}
		if len(tb.decks[deckTroop]) != numTroops-2*limit {
			t.Fatalf("%s: troop deck %d", mode, len(tb.decks[deckTroop]))
		}
		wantOrders := map[string]int{ModeBase: 0, ModeOrders: 10}[mode]
		if len(tb.decks[deckOrder]) != wantOrders {
			t.Fatalf("%s: order deck %d", mode, len(tb.decks[deckOrder]))
		}
		for i := range tb.posts {
			if !tb.posts[i].contested() || tb.posts[i].capacity() != baseCapacity {
				t.Fatal("posts must start contested with capacity 3")
			}
		}
		assertConservation(t, &tb)
		if st.CurrentPlayerID != alice || wireOf(t, st).Phase != "claim" {
			t.Fatal("players[0] moves first, at the start of a turn")
		}
	}
	if !reflect.DeepEqual(mustNewGame(t, ModeOrders, 9), mustNewGame(t, ModeOrders, 9)) {
		t.Fatal("same seed must deal the same game")
	}
	if reflect.DeepEqual(mustNewGame(t, ModeOrders, 9).Data["hands"], mustNewGame(t, ModeOrders, 10).Data["hands"]) {
		t.Fatal("different seeds should deal differently")
	}
}

func TestInitWithSettings(t *testing.T) {
	st, err := game.InitWithSettings(twoPlayers(), map[string]string{SettingGameMode: ModeOrders})
	if err != nil || wireOf(t, st).Mode != ModeOrders || wireOf(t, st).HandLimit != handOrders {
		t.Fatalf("orders mode: %v", err)
	}
	st, err = game.Init(twoPlayers())
	if err != nil || wireOf(t, st).Mode != ModeBase {
		t.Fatalf("Init defaults to base: %v", err)
	}
	if _, err := game.InitWithSettings(twoPlayers(), map[string]string{SettingGameMode: "chaos"}); err == nil {
		t.Fatal("unknown mode accepted")
	}
	if _, err := game.Init(twoPlayers()[:1]); err == nil {
		t.Fatal("one player accepted")
	}
	same := []engine.Player{{ID: alice}, {ID: alice}}
	if _, err := game.Init(same); err == nil {
		t.Fatal("duplicate players accepted")
	}
	settings := game.LobbySettings()
	if settings[0].Key != SettingGameMode || settings[0].Default != ModeBase || len(settings[0].Options) != 2 {
		t.Fatal("game_mode setting")
	}
}

// ---------------------------------------------------------------------------
// Turn flow
// ---------------------------------------------------------------------------

func TestTurn_BaseModeDrawsAutomatically(t *testing.T) {
	st := mustNewGame(t, ModeBase, 1)
	tb := tableOf(t, st)
	c := tb.hands[0].cards[0]
	top := tb.decks[deckTroop][0]
	st = mustApply(t, st, alice, play(c, 4))
	after := tableOf(t, st)
	if st.CurrentPlayerID != bob || after.phase != phaseClaim {
		t.Fatal("base mode turn must end after the play")
	}
	if after.hands[0].n != handBase || after.hands[0].index(top) < 0 || after.hands[0].index(c) >= 0 {
		t.Fatal("played card must leave and the top troop card must arrive")
	}
	if after.posts[4].sides[0].list()[0] != c {
		t.Fatal("card not on the post")
	}
	la := wireOf(t, st).LastAction
	if la.Action != ActionPlay || la.Card != c.String() || *la.Post != 4 {
		t.Fatalf("last action %+v", la)
	}
	mustReject(t, st, alice, play(after.hands[0].cards[0], 0)) // not alice's turn
}

func TestTurn_OrdersModeChoosesDeck(t *testing.T) {
	st := mustNewGame(t, ModeOrders, 2)
	tb := tableOf(t, st)
	c := tb.hands[0].cards[0]
	mustReject(t, st, alice, draw("troop")) // must play first
	st = mustApply(t, st, alice, play(c, 0))
	if st.CurrentPlayerID != alice || wireOf(t, st).Phase != "draw" {
		t.Fatal("orders mode waits for a deck choice")
	}
	mustReject(t, st, alice, play(tableOf(t, st).hands[0].cards[0], 1)) // one play per turn
	mustReject(t, st, alice, map[string]any{"action": ActionPass})
	mustReject(t, st, alice, draw("discard"))
	st = mustApply(t, st, alice, draw("order"))
	w := wireOf(t, st)
	if st.CurrentPlayerID != bob || w.HandOrders[alice] != 1 || w.HandCounts[alice] != handOrders || w.OrderCount != 9 {
		t.Fatalf("draw from the order deck: %+v", w.HandOrders)
	}
}

func TestTurn_DrawFromEmptyDeckAndBothEmpty(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, tc("CRIMSON", 1), tc("CRIMSON", 2))
	tb.decks[deckOrder] = []Card{OrdScout}
	tb.decks[deckTroop] = []Card{tc("AMBER", 5)}
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, play(tc("CRIMSON", 1), 0))
	st = mustApply(t, st, alice, draw("troop"))
	// Bob has nothing; give him a card and empty the troop deck.
	tb = tableOf(t, st)
	tb.hands[1].add(tc("SLATE", 3))
	st = stateOf(t, tb)
	st = mustApply(t, st, bob, play(tc("SLATE", 3), 0))
	// Only the order deck has cards: drawn automatically.
	if st.CurrentPlayerID != alice || tableP(t, st).hands[1].index(OrdScout) < 0 {
		t.Fatal("the only non-empty deck must be drawn automatically")
	}
	// Both decks empty: the turn ends without a draw.
	st = mustApply(t, st, alice, play(tc("CRIMSON", 2), 0))
	if st.CurrentPlayerID != bob || tableOf(t, st).hands[0].n != 1 {
		t.Fatal("no draw when both decks are empty")
	}
}

func TestTurn_PassOnlyWithoutLegalPlay(t *testing.T) {
	tb := emptyTable(false)
	give(&tb, 0, tc("CRIMSON", 1))
	give(&tb, 1, tc("SAPPHIRE", 1))
	fillDeck(&tb)
	st := stateOf(t, tb)
	mustReject(t, st, alice, map[string]any{"action": ActionPass})

	// Every contested post full on alice's side: she must pass.
	tb = emptyTable(false)
	for i := 0; i < numPosts; i++ {
		put(&tb, 0, i, troopCard(i%numFactions, 1+i/numFactions*3), troopCard(i%numFactions, 2+i/numFactions*3), troopCard(i%numFactions, 3+i/numFactions*3))
	}
	give(&tb, 0, tc("AMBER", 9))
	give(&tb, 1, tc("SLATE", 9))
	fillDeck(&tb)
	st = stateOf(t, tb)
	mustReject(t, st, alice, play(tc("AMBER", 9), 0))
	st = mustApply(t, st, alice, map[string]any{"action": ActionPass})
	w := wireOf(t, st)
	if st.CurrentPlayerID != bob || w.HandCounts[alice] != 1 || w.Passes != 1 {
		t.Fatal("pass ends the turn without drawing")
	}
}

func TestTurn_OpponentCannotMoveAndGarbageRejected(t *testing.T) {
	st := mustNewGame(t, ModeBase, 3)
	c := tableOf(t, st).hands[1].cards[0]
	mustReject(t, st, bob, play(c, 0))
	mustReject(t, st, "mallory", play(c, 0))
	mustReject(t, st, alice, map[string]any{"action": "dance"})
	mustReject(t, st, alice, map[string]any{"action": ActionPlay, "card": "NOPE", "post": 0})
	mustReject(t, st, alice, map[string]any{"action": ActionPlay, "card": tableOf(t, st).hands[0].cards[0].String()})
	mustReject(t, st, alice, map[string]any{"action": ActionPlay, "card": tableOf(t, st).hands[0].cards[0].String(), "post": 1.5})
	mustReject(t, st, alice, play(tableOf(t, st).hands[0].cards[0], 9))
	mustReject(t, st, alice, play(c, 0)) // bob's card
}

func TestTurn_SideCapacity(t *testing.T) {
	tb := emptyTable(false)
	put(&tb, 0, 0, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3))
	give(&tb, 0, tc("CRIMSON", 4))
	fillDeck(&tb)
	st := stateOf(t, tb)
	mustReject(t, st, alice, play(tc("CRIMSON", 4), 0))
	tb.posts[1].owner = 1
	st = stateOf(t, tb)
	mustReject(t, st, alice, play(tc("CRIMSON", 4), 1)) // secured posts are locked
}

func TestTurn_FilledAtRecordsFirstToFill(t *testing.T) {
	st := mustNewGame(t, ModeBase, 4)
	for i := 0; i < 3; i++ {
		c := tableOf(t, st).hands[0].cards[0]
		st = mustApply(t, st, alice, play(c, 2))
		c = tableOf(t, st).hands[1].cards[0]
		st = mustApply(t, st, bob, play(c, 2))
	}
	tb := tableOf(t, st)
	a, b := tb.posts[2].sides[0].filledAt, tb.posts[2].sides[1].filledAt
	if a == 0 || b == 0 || a >= b {
		t.Fatalf("filled_at alice %d bob %d", a, b)
	}
}

// ---------------------------------------------------------------------------
// Order cards
// ---------------------------------------------------------------------------

// ordersTable is an Orders Mode table where both players hold the given
// cards and both decks have cards left.
func ordersTable(aliceHand, bobHand []Card) table {
	tb := emptyTable(true)
	give(&tb, 0, aliceHand...)
	give(&tb, 1, bobHand...)
	fillDeck(&tb)
	return tb
}

func TestOrders_NotInBaseMode(t *testing.T) {
	tb := emptyTable(false)
	give(&tb, 0, OrdScout)
	st := stateOf(t, tb)
	mustReject(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
}

func TestOrders_GlobalPlayLimit(t *testing.T) {
	tb := ordersTable([]Card{OrdBlizzard, OrdTrench, tc("CRIMSON", 1)}, []Card{OrdSquire, tc("SLATE", 2)})
	st := stateOf(t, tb)
	// 0 <= 0: alice may play one.
	st = mustApply(t, st, alice, play(OrdBlizzard, 0))
	st = mustApply(t, st, alice, draw("troop"))
	st = mustApply(t, st, bob, play(tc("SLATE", 2), 1))
	st = mustApply(t, st, bob, draw("troop"))
	// 1 > 0: alice must wait.
	mustReject(t, st, alice, play(OrdTrench, 1))
	if tableP(t, st).cardPlayable(0, OrdTrench) {
		t.Fatal("cardPlayable ignores the limit")
	}
	st = mustApply(t, st, alice, play(tc("CRIMSON", 1), 3))
	st = mustApply(t, st, alice, draw("troop"))
	// Bob (0 <= 1) plays one; now alice may again.
	st = mustApply(t, st, bob, play(OrdSquire, 2))
	st = mustApply(t, st, bob, draw("troop"))
	st = mustApply(t, st, alice, play(OrdTrench, 1))
	w := wireOf(t, st)
	if w.OrdersPlayed[alice] != 2 || w.OrdersPlayed[bob] != 1 {
		t.Fatalf("orders played %v", w.OrdersPlayed)
	}
}

func TestOrders_ChampionLimit(t *testing.T) {
	tb := ordersTable([]Card{OrdChampion, OrdChampion, tc("CRIMSON", 9)}, []Card{OrdScout, OrdVanguard})
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, play(OrdChampion, 0))
	st = mustApply(t, st, alice, draw("troop"))
	st = mustApply(t, st, bob, play(OrdVanguard, 1))
	st = mustApply(t, st, bob, draw("troop"))
	if !wireOf(t, st).ChampionPlayed[alice] {
		t.Fatal("champion_played not recorded")
	}
	mustReject(t, st, alice, play(OrdChampion, 3))

	// FAQ 5: still blocked after the post with the Champion is secured.
	tb = tableOf(t, st)
	tb.posts[0].owner = 0
	st = stateOf(t, tb)
	mustReject(t, st, alice, play(OrdChampion, 3))
}

func TestOrders_WildsPlaceLikeTroops(t *testing.T) {
	tb := ordersTable([]Card{OrdVanguard}, []Card{tc("SLATE", 2)})
	put(&tb, 0, 0, tc("AMBER", 8), tc("AMBER", 9))
	tb.decks = [2][]Card{}
	fillDeck(&tb)
	st := mustApply(t, stateOf(t, tb), alice, play(OrdVanguard, 0))
	w := wireOf(t, st)
	f := w.Posts[0].Sides[alice].Formation
	if !w.Posts[0].Sides[alice].Complete || f.Tier != "color_run" || f.Sum != 24 {
		t.Fatalf("vanguard should complete AMBER 7-8-9: %+v", f)
	}
}

func TestOrders_BlizzardAndTrench(t *testing.T) {
	tb := ordersTable([]Card{OrdBlizzard, OrdTrench, tc("SLATE", 9)}, []Card{OrdScout, tc("SLATE", 1)})
	put(&tb, 0, 0, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3))
	put(&tb, 1, 0, tc("AMBER", 9), tc("SAPPHIRE", 8), tc("EMERALD", 7))
	tb.decks = [2][]Card{}
	fillDeck(&tb)
	st := stateOf(t, tb)
	if wireOf(t, st).Posts[0].ClaimableBy != alice {
		t.Fatal("the Royal Phalanx wins before Blizzard")
	}
	st = mustApply(t, st, alice, play(OrdBlizzard, 0))
	st = mustApply(t, st, alice, draw("troop"))
	w := wireOf(t, st)
	if !w.Posts[0].Blizzard || w.Posts[0].ClaimableBy != bob {
		t.Fatal("under Blizzard 24 beats 6")
	}
	if w.Posts[0].Sides[alice].Formation.Tier != "sum" {
		t.Fatal("blizzard formations are sum only")
	}
	st = mustApply(t, st, bob, play(OrdScout, 0)) // spends bob's order so alice may play again
	tb = tableOf(t, st)
	for tb.phase != phaseClaim {
		d := deckTroop
		if tb.phase == phaseScoutDraw {
			st = mustApply(t, st, bob, map[string]any{"action": ActionScoutDraw, "deck": deckNames[d]})
		} else {
			h := tb.hands[1].list()
			st = mustApply(t, st, bob, map[string]any{"action": ActionScoutReturn, "cards": []any{h[0].String(), h[1].String()}})
		}
		tb = tableOf(t, st)
	}
	// Trench on the same post (both modifiers together): 3-card sides are no
	// longer full and lose their fill timestamps.
	st = mustApply(t, st, alice, play(OrdTrench, 0))
	tb = tableOf(t, st)
	po := tb.posts[0]
	if !po.trench || !po.blizzard || po.capacity() != trenchCapacity {
		t.Fatal("both modifiers must stay on the post")
	}
	if po.full(0) || po.full(1) || po.sides[0].filledAt != 0 || po.sides[1].filledAt != 0 {
		t.Fatal("3-card sides are not full on a Trench post")
	}
	if wireOf(t, st).Posts[0].ClaimableBy != "" {
		t.Fatal("nobody can claim a post with no full side")
	}
}

func TestOrders_TerrainOnSecuredPostRejected(t *testing.T) {
	tb := ordersTable([]Card{OrdBlizzard}, nil)
	tb.posts[3].owner = 1
	st := stateOf(t, tb)
	mustReject(t, st, alice, play(OrdBlizzard, 3))
	mustApply(t, st, alice, play(OrdBlizzard, 4))
}

func scoutReturn(cards ...Card) map[string]any {
	names := make([]any, len(cards))
	for i, c := range cards {
		names[i] = c.String()
	}
	return map[string]any{"action": ActionScoutReturn, "cards": names}
}

func TestOrders_ScoutReport(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1), tc("CRIMSON", 2))
	tb.decks[deckTroop] = []Card{tc("AMBER", 1), tc("AMBER", 2), tc("AMBER", 3)}
	tb.decks[deckOrder] = []Card{OrdTrench, OrdAmbush}
	fillDeck(&tb)
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	w := wireOf(t, st)
	if w.Phase != "scout_draw" || w.ScoutLeft != 3 || st.CurrentPlayerID != alice {
		t.Fatalf("phase %s left %d", w.Phase, w.ScoutLeft)
	}
	mustReject(t, st, alice, draw("troop")) // the normal draw is skipped
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "order"})
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "troop"})
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "order"})
	w = wireOf(t, st)
	if w.Phase != "scout_return" || w.HandCounts[alice] != 5 {
		t.Fatalf("after 3 draws: phase %s hand %d", w.Phase, w.HandCounts[alice])
	}
	if got := sortedNames(w.ScoutDrawn); !slices.Equal(got, sortedNames([]string{"ORD_TRENCH", "AMBER_1", "ORD_AMBUSH"})) {
		t.Fatalf("scout_drawn %v", got)
	}
	mustReject(t, st, alice, scoutReturn(tc("CRIMSON", 1)))                   // must return 2
	mustReject(t, st, alice, scoutReturn(tc("SLATE", 9), tc("CRIMSON", 1)))   // not in hand
	mustReject(t, st, alice, scoutReturn(tc("CRIMSON", 1), tc("CRIMSON", 1))) // only one copy
	payload := scoutReturn(OrdAmbush, tc("CRIMSON", 2))
	st = mustApply(t, st, alice, payload)
	tb = tableOf(t, st)
	if st.CurrentPlayerID != bob || tb.hands[0].n != 3 {
		t.Fatalf("hand %d after returning 2 (limit is 7)", tb.hands[0].n)
	}
	if tb.decks[deckOrder][0] != OrdAmbush || tb.decks[deckTroop][0] != tc("CRIMSON", 2) {
		t.Fatal("returned cards must be on top of their matching decks")
	}
	w = wireOf(t, st)
	if !slices.Equal(w.KnownTop[alice].Order, []string{"ORD_AMBUSH"}) || !slices.Equal(w.KnownTop[alice].Troop, []string{"CRIMSON_2"}) {
		t.Fatalf("known_top %+v", w.KnownTop[alice])
	}
	if !slices.Equal(w.LastAction.Decks, []string{"order", "troop"}) {
		t.Fatalf("last action decks %v", w.LastAction.Decks)
	}
	if slices.Contains(tb.discard, OrdScout) == false {
		t.Fatal("Scout Report must be discarded")
	}
	// The payload naming the returned cards is hidden from bob.
	if _, ok := game.FilterMovePayload(payload, alice, bob)["cards"]; ok {
		t.Fatal("bob must not see the returned cards")
	}
	if _, ok := game.FilterMovePayload(payload, alice, alice)["cards"]; !ok {
		t.Fatal("alice keeps her own choice")
	}
	if _, ok := game.FilterMovePayload(payload, alice, "")["cards"]; ok {
		t.Fatal("spectators must not see the returned cards")
	}
	other := play(tc("CRIMSON", 1), 0)
	if !reflect.DeepEqual(game.FilterMovePayload(other, alice, bob), other) {
		t.Fatal("other payloads pass through")
	}
}

func TestOrders_ScoutReturnOrder(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1))
	tb.decks[deckTroop] = []Card{tc("AMBER", 1), tc("AMBER", 2), tc("AMBER", 3), tc("AMBER", 4)}
	tb.decks[deckOrder] = []Card{}
	st := stateOf(t, tb)
	// Only the troop deck has cards: all three draws are automatic.
	st = mustApply(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	if wireOf(t, st).Phase != "scout_return" {
		t.Fatal("draws from a single deck are automatic")
	}
	st = mustApply(t, st, alice, scoutReturn(tc("AMBER", 3), tc("CRIMSON", 1)))
	tb = tableOf(t, st)
	want := []Card{tc("AMBER", 3), tc("CRIMSON", 1), tc("AMBER", 4)}
	if !slices.Equal(tb.decks[deckTroop], want) {
		t.Fatalf("deck %v, want cards[0] on top", tb.decks[deckTroop])
	}
	// The next draw from that deck pops alice's known top.
	tb.hands[1].add(tc("SLATE", 5))
	tb.decks[deckOrder] = []Card{OrdTrench}
	st = stateOf(t, tb)
	st = mustApply(t, st, bob, play(tc("SLATE", 5), 0))
	st = mustApply(t, st, bob, draw("troop"))
	if got := wireOf(t, st).KnownTop[alice].Troop; !slices.Equal(got, []string{"CRIMSON_1"}) {
		t.Fatalf("known_top after a draw: %v", got)
	}
}

// FAQ 1: Scout Report with only 2 cards left across both decks.
func TestOrders_ScoutWithTwoCardsLeft(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1))
	tb.decks[deckTroop] = []Card{tc("AMBER", 1)}
	tb.decks[deckOrder] = []Card{OrdTrench}
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	if wireOf(t, st).ScoutLeft != 2 {
		t.Fatalf("scout_left = %d, want 2", wireOf(t, st).ScoutLeft)
	}
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "troop"})
	// The last card comes from the only deck left, automatically.
	w := wireOf(t, st)
	if w.Phase != "scout_return" || w.HandCounts[alice] != 3 {
		t.Fatalf("phase %s hand %d", w.Phase, w.HandCounts[alice])
	}
	st = mustApply(t, st, alice, scoutReturn(OrdTrench, tc("AMBER", 1)))
	w = wireOf(t, st)
	if w.TroopCount != 1 || w.OrderCount != 1 || w.HandCounts[alice] != 1 {
		t.Fatal("returned cards go back to their decks")
	}
}

func TestOrders_ScoutWithEmptyDecks(t *testing.T) {
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1))
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	// Nothing to draw; one card in hand, so exactly one goes back.
	mustReject(t, st, alice, scoutReturn())
	st = mustApply(t, st, alice, scoutReturn(tc("CRIMSON", 1)))
	if wireOf(t, st).TroopCount != 1 || st.CurrentPlayerID != bob {
		t.Fatal("single return")
	}
	// Scout as the last card in hand: nothing to return, the turn ends.
	tb = emptyTable(true)
	give(&tb, 0, OrdScout)
	st = mustApply(t, stateOf(t, tb), alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	if st.CurrentPlayerID != bob {
		t.Fatal("empty hand ends the turn")
	}
}

func TestOrders_Redeploy(t *testing.T) {
	tb := ordersTable([]Card{OrdRedeploy}, []Card{tc("SLATE", 9)})
	put(&tb, 0, 0, tc("CRIMSON", 1), tc("CRIMSON", 2), tc("AMBER", 9))
	put(&tb, 1, 0, tc("SAPPHIRE", 9))
	st := stateOf(t, tb)
	if tableOf(t, st).posts[0].sides[0].filledAt == 0 {
		t.Fatal("setup: side should be full")
	}
	// Move to another post.
	next := mustApply(t, st, alice, maneuver(OrdRedeploy, 0, tc("AMBER", 9), 3))
	nt := tableOf(t, next)
	if nt.posts[0].sides[0].n != 2 || nt.posts[3].sides[0].list()[0] != tc("AMBER", 9) {
		t.Fatal("redeploy move")
	}
	if nt.posts[0].sides[0].filledAt != 0 {
		t.Fatal("leaving a full side resets its fill timestamp")
	}
	if !slices.Contains(nt.discard, OrdRedeploy) {
		t.Fatal("redeploy is discarded")
	}
	// Discard instead.
	next = mustApply(t, st, alice, maneuver(OrdRedeploy, 0, tc("AMBER", 9), -1))
	nt = tableOf(t, next)
	if !slices.Contains(nt.discard, tc("AMBER", 9)) || nt.posts[0].sides[0].n != 2 {
		t.Fatal("redeploy discard")
	}
	mustReject(t, st, alice, maneuver(OrdRedeploy, 0, tc("AMBER", 9), 0))    // same post
	mustReject(t, st, alice, maneuver(OrdRedeploy, 0, tc("SAPPHIRE", 9), 3)) // not my card
	mustReject(t, st, alice, maneuver(OrdRedeploy, 1, tc("AMBER", 9), 3))    // wrong post
	mustReject(t, st, alice, maneuver(OrdRedeploy, 0, tc("AMBER", 9), 12))   // bad destination
	tb2 := tableOf(t, st)
	tb2.posts[0].owner = 0
	mustReject(t, stateOf(t, tb2), alice, maneuver(OrdRedeploy, 0, tc("AMBER", 9), 3)) // secured
}

// FAQ 2: with every contested post full on her side, Redeploy is still
// legal (discard) but Defector is not.
func TestOrders_RedeployAndDefectorWithFullSides(t *testing.T) {
	tb := emptyTable(true)
	for i := 0; i < numPosts; i++ {
		f := i % numFactions
		base := 1 + (i/numFactions)*3
		put(&tb, 0, i, troopCard(f, base), troopCard(f, base+1), troopCard(f, base+2))
	}
	// Bob has a troop on one post: Defector has a target but no destination.
	tb.posts[0].sides[0] = side{cards: [maxSide]Card{tc("CRIMSON", 1), tc("CRIMSON", 2), tc("CRIMSON", 3), cardNone}, n: 3, filledAt: 1}
	tb.posts[0].sides[1].cards[0] = tc("SLATE", 9)
	tb.posts[0].sides[1].n = 1
	// SLATE 9 was on alice's side at post 8 in the loop above; keep cards unique.
	tb.posts[8].sides[0] = side{cards: [maxSide]Card{tc("EMERALD", 7), tc("EMERALD", 8), tc("SAPPHIRE", 7), cardNone}, n: 3, filledAt: 9}
	give(&tb, 0, OrdRedeploy, OrdDefector)
	fillDeck(&tb)
	tbCheck := tb
	assertConservation(t, &tbCheck)
	st := stateOf(t, tb)
	if !tb.cardPlayable(0, OrdRedeploy) || tb.cardPlayable(0, OrdDefector) {
		t.Fatal("redeploy legal, defector illegal")
	}
	mustReject(t, st, alice, maneuver(OrdDefector, 0, tc("SLATE", 9), 1))
	mustReject(t, st, alice, maneuver(OrdRedeploy, 1, troopCard(1, 1), 2))
	mustApply(t, st, alice, maneuver(OrdRedeploy, 1, troopCard(1, 1), -1))
}

func TestOrders_Ambush(t *testing.T) {
	tb := ordersTable([]Card{OrdAmbush}, nil)
	put(&tb, 1, 2, tc("SLATE", 7), tc("SLATE", 8), OrdChampion)
	tb.championPlayed[1] = true
	tb.ordersPlayed[1] = 1
	tb.decks = [2][]Card{}
	fillDeck(&tb)
	// The fillDeck call put the second champion in the order deck; bob's is on the board.
	st := stateOf(t, tb)
	before := tableOf(t, st).posts[2].sides[1].filledAt
	if before == 0 {
		t.Fatal("setup: bob's side should be full")
	}
	next := mustApply(t, st, alice, maneuver(OrdAmbush, 2, OrdChampion, 0))
	nt := tableOf(t, next)
	if nt.posts[2].sides[1].n != 2 || !slices.Contains(nt.discard, OrdChampion) || !slices.Contains(nt.discard, OrdAmbush) {
		t.Fatal("ambush discards the target (wilds included) and itself")
	}
	// FAQ 3: the side is no longer full and loses its timestamp.
	if nt.posts[2].full(1) || nt.posts[2].sides[1].filledAt != 0 {
		t.Fatal("ambushed side must lose its full status")
	}
	mustReject(t, st, alice, maneuver(OrdAmbush, 2, tc("CRIMSON", 1), 0)) // not there
	mustReject(t, st, alice, maneuver(OrdAmbush, 3, tc("SLATE", 7), 0))   // wrong post
}

// FAQ 4: terrain modifiers are not cards on a side, so Maneuvers cannot
// target them.
func TestOrders_TerrainCannotBeTargeted(t *testing.T) {
	tb := ordersTable([]Card{OrdAmbush, OrdRedeploy}, nil)
	tb.posts[1].blizzard = true
	tb.posts[1].trench = true
	tb.decks = [2][]Card{}
	fillDeck(&tb)
	put(&tb, 1, 1, tc("SLATE", 3))
	tb.decks[deckTroop] = slices.DeleteFunc(tb.decks[deckTroop], func(c Card) bool { return c == tc("SLATE", 3) })
	st := stateOf(t, tb)
	mustReject(t, st, alice, maneuver(OrdAmbush, 1, OrdBlizzard, 0))
	mustReject(t, st, alice, maneuver(OrdAmbush, 1, OrdTrench, 0))
	mustReject(t, st, alice, maneuver(OrdRedeploy, 1, OrdTrench, -1))
}

func TestOrders_Defector(t *testing.T) {
	tb := ordersTable([]Card{OrdDefector}, nil)
	put(&tb, 1, 4, tc("SLATE", 7), OrdSquire)
	put(&tb, 0, 5, tc("CRIMSON", 7))
	tb.decks = [2][]Card{}
	fillDeck(&tb)
	st := stateOf(t, tb)
	mustReject(t, st, alice, maneuver(OrdDefector, 4, OrdSquire, 5))      // wilds cannot defect
	mustReject(t, st, alice, maneuver(OrdDefector, 4, tc("SLATE", 7), 4)) // must change post
	mustReject(t, st, alice, maneuver(OrdDefector, 4, tc("SLATE", 7), -1))
	next := mustApply(t, st, alice, maneuver(OrdDefector, 4, tc("SLATE", 7), 5))
	nt := tableOf(t, next)
	if nt.posts[4].sides[1].n != 1 || nt.posts[5].sides[0].n != 2 || nt.posts[5].sides[0].list()[1] != tc("SLATE", 7) {
		t.Fatal("defector moves the troop to alice's side")
	}
	if !slices.Contains(nt.discard, OrdDefector) {
		t.Fatal("defector is discarded")
	}
	la := wireOf(t, next).LastAction
	if la.Target != "SLATE_7" || *la.Post != 4 || *la.ToPost != 5 {
		t.Fatalf("last action %+v", la)
	}
}

// ---------------------------------------------------------------------------
// End of game
// ---------------------------------------------------------------------------

// winningTable gives alice claimable Royal Phalanxes on the given posts
// against empty-ish opposing sides that cannot catch up.
func winningTable(posts ...int) table {
	tb := emptyTable(false)
	for k, i := range posts {
		f := k % numFactions
		base := 7 - 3*(k/numFactions)
		put(&tb, 0, i, troopCard(f, base), troopCard(f, base+1), troopCard(f, base+2))
		put(&tb, 1, i, troopCard((f+1)%numFactions, 1), troopCard((f+2)%numFactions, 4))
	}
	give(&tb, 0, tc("CRIMSON", 1))
	return tb
}

func TestEnd_AdjacentLine(t *testing.T) {
	tb := winningTable(2, 3, 4)
	fillDeck(&tb)
	st := stateOf(t, tb)
	for _, i := range []int{2, 3} {
		st = mustApply(t, st, alice, claim(i))
		if over, _ := game.IsOver(st); over {
			t.Fatal("two posts do not win")
		}
	}
	st = mustApply(t, st, alice, claim(4))
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultWin || string(*res.WinnerID) != alice || wireOf(t, st).WinReason != reasonLine {
		t.Fatalf("line win: %v %+v %s", over, res, wireOf(t, st).WinReason)
	}
	mustReject(t, st, alice, play(tc("CRIMSON", 1), 0))
	if wireOf(t, st).Phase != "game_over" {
		t.Fatal("phase")
	}
}

func TestEnd_Majority(t *testing.T) {
	tb := winningTable(0, 2, 4, 6, 8)
	fillDeck(&tb)
	st := stateOf(t, tb)
	for _, i := range []int{0, 2, 4, 6} {
		st = mustApply(t, st, alice, claim(i))
	}
	if over, _ := game.IsOver(st); over {
		t.Fatal("four scattered posts do not win")
	}
	st = mustApply(t, st, alice, claim(8))
	over, res := game.IsOver(st)
	if !over || string(*res.WinnerID) != alice || wireOf(t, st).WinReason != reasonMajority {
		t.Fatal("five posts win")
	}
}

func TestEnd_LineNeedsAdjacency(t *testing.T) {
	tb := winningTable(0, 1, 3)
	fillDeck(&tb)
	st := stateOf(t, tb)
	for _, i := range []int{0, 1, 3} {
		st = mustApply(t, st, alice, claim(i))
	}
	if over, _ := game.IsOver(st); over {
		t.Fatal("posts 1, 2 and 4 are not a line")
	}
}

func TestEnd_Stalemate(t *testing.T) {
	// Nobody can play: bob's hand is empty and alice's only card is an
	// Order she may not play yet. Every Troop card is on the board or
	// discarded, so alice's full sides are provable, but she never claimed
	// them; the stalemate secures them in post order and the first three
	// make a line.
	tb := emptyTable(true)
	for i := 0; i < numPosts; i++ {
		f := i % numFactions
		base := 1 + (i/numFactions)*3
		put(&tb, 0, i, troopCard(f, base), troopCard(f, base+1), troopCard(f, base+2))
	}
	for i := 0; i < 6; i++ {
		put(&tb, 1, i, troopCard((i+3)%numFactions, 8))
	}
	for c := Card(0); c < numTroops; c++ {
		if tb.publicPool().has(c) {
			tb.discard = append(tb.discard, c)
		}
	}
	tb.ordersPlayed[0] = 1
	give(&tb, 0, OrdAmbush)
	fillDeck(&tb)
	tb.hands[1] = hand{}
	st := stateOf(t, tb)
	if tableP(t, st).hasLegalPlay(0) || tableP(t, st).hasLegalPlay(1) {
		t.Fatal("setup: nobody should be able to play")
	}
	st = mustApply(t, st, alice, map[string]any{"action": ActionPass})
	if over, _ := game.IsOver(st); over {
		t.Fatal("one pass is not a stalemate")
	}
	st = mustApply(t, st, bob, map[string]any{"action": ActionPass})
	over, res := game.IsOver(st)
	w := wireOf(t, st)
	if !over || res.WinnerID == nil || string(*res.WinnerID) != alice || w.WinReason != reasonLine {
		t.Fatalf("stalemate: over %v result %+v reason %s", over, res, w.WinReason)
	}
	if w.Posts[0].Owner != alice || w.Posts[2].Owner != alice {
		t.Fatal("the claimable posts must be secured")
	}
}

func TestEnd_StalemateMorePostsWins(t *testing.T) {
	tb := emptyTable(false)
	tb.posts[0].owner = 0
	tb.posts[4].owner = 0
	tb.posts[8].owner = 1
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPass})
	st = mustApply(t, st, bob, map[string]any{"action": ActionPass})
	over, res := game.IsOver(st)
	if !over || string(*res.WinnerID) != alice || wireOf(t, st).WinReason != reasonStalemate {
		t.Fatalf("more secured posts wins a stalemate: %+v", res)
	}
}

func TestEnd_StalemateDrawWhenEven(t *testing.T) {
	tb := emptyTable(false)
	tb.posts[0].owner = 0
	tb.posts[8].owner = 1
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPass})
	st = mustApply(t, st, bob, map[string]any{"action": ActionPass})
	over, res := game.IsOver(st)
	if !over || res.Status != engine.ResultDraw || wireOf(t, st).WinReason != reasonStalemate {
		t.Fatalf("even stalemate is a draw: %+v", res)
	}
}

func TestEnd_PlayResetsPassCount(t *testing.T) {
	tb := emptyTable(false)
	give(&tb, 1, tc("SLATE", 1))
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPass})
	st = mustApply(t, st, bob, play(tc("SLATE", 1), 0))
	if wireOf(t, st).Passes != 0 {
		t.Fatal("a play resets the pass count")
	}
	st = mustApply(t, st, alice, map[string]any{"action": ActionPass})
	if over, _ := game.IsOver(st); over {
		t.Fatal("passes were not consecutive")
	}
}

// ---------------------------------------------------------------------------
// Timeouts
// ---------------------------------------------------------------------------

func TestTimeout_OnlyFromTheTimer(t *testing.T) {
	st := mustNewGame(t, ModeBase, 1)
	mustReject(t, st, alice, game.TimeoutMove("lose_turn"))
}

func TestTimeout_LoseTurnInEachPhase(t *testing.T) {
	// Claim phase: the turn passes with nothing played and nothing drawn.
	st := mustNewGame(t, ModeOrders, 1)
	next, err := game.ApplyMove(st, timeoutMove(st, "lose_turn"))
	if err != nil || next.CurrentPlayerID != bob || wireOf(t, next).HandCounts[alice] != handOrders {
		t.Fatalf("claim phase timeout: %v", err)
	}
	if wireOf(t, next).LastAction.Action != ActionTimeout {
		t.Fatal("last action")
	}

	// Draw phase: the Troop Deck is drawn.
	st = mustApply(t, st, alice, play(tableOf(t, st).hands[0].cards[0], 0))
	next, err = game.ApplyMove(st, timeoutMove(st, "unknown-penalty"))
	if err != nil || next.CurrentPlayerID != bob || wireOf(t, next).HandCounts[alice] != handOrders || wireOf(t, next).HandOrders[alice] != 0 {
		t.Fatalf("draw phase timeout: %v", err)
	}

	// Scout draw phase: remaining draws come from the Troop Deck and the
	// last two draws go back, restoring the deck.
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1))
	tb.decks[deckTroop] = []Card{tc("AMBER", 1), tc("AMBER", 2), tc("AMBER", 3)}
	tb.decks[deckOrder] = []Card{OrdTrench}
	st = stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	next, err = game.ApplyMove(st, timeoutMove(st, "lose_turn"))
	if err != nil {
		t.Fatal(err)
	}
	nt := tableOf(t, roundtrip(t, next))
	if next.CurrentPlayerID != bob || nt.hands[0].n != 2 {
		t.Fatalf("scout timeout: hand %d", nt.hands[0].n)
	}
	if !slices.Equal(nt.decks[deckTroop], []Card{tc("AMBER", 2), tc("AMBER", 3)}) || nt.hands[0].index(tc("AMBER", 1)) < 0 {
		t.Fatalf("scout timeout must put the last draws back in order: %v", nt.decks[deckTroop])
	}

	// Scout return phase.
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "order"})
	if wireOf(t, st).Phase != "scout_return" {
		t.Fatal("setup")
	}
	next, err = game.ApplyMove(st, timeoutMove(st, "lose_turn"))
	if err != nil || next.CurrentPlayerID != bob || tableOf(t, roundtrip(t, next)).hands[0].n != 2 {
		t.Fatalf("scout return timeout: %v", err)
	}
}

func TestTimeout_LoseGame(t *testing.T) {
	st := mustNewGame(t, ModeBase, 1)
	next, err := game.ApplyMove(st, timeoutMove(st, "lose_game"))
	if err != nil {
		t.Fatal(err)
	}
	over, res := game.IsOver(next)
	if !over || string(*res.WinnerID) != bob || wireOf(t, next).WinReason != reasonForfeit {
		t.Fatal("lose_game forfeits")
	}
}

// ---------------------------------------------------------------------------
// FilterState
// ---------------------------------------------------------------------------

func TestFilterState_HidesSecrets(t *testing.T) {
	// Get alice into a Scout Report so scout_drawn and known_top are set.
	tb := emptyTable(true)
	give(&tb, 0, OrdScout, tc("CRIMSON", 1), tc("CRIMSON", 2))
	give(&tb, 1, tc("SLATE", 1), tc("SLATE", 2))
	fillDeck(&tb)
	st := stateOf(t, tb)
	st = mustApply(t, st, alice, map[string]any{"action": ActionPlay, "card": "ORD_SCOUT"})
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "troop"})

	for _, viewer := range []engine.PlayerID{bob, ""} {
		f := roundtrip(t, game.FilterState(st, viewer))
		w := wireOf(t, f)
		if _, ok := f.Data[dealrand.StateKey]; ok {
			t.Fatal("deal secret leaked")
		}
		if len(w.Hands[alice]) != 0 || w.HandCounts[alice] != 3 {
			t.Fatalf("alice's hand leaked to %q", viewer)
		}
		if viewer == "" && len(w.Hands[bob]) != 0 {
			t.Fatal("spectator sees bob's hand")
		}
		if len(w.Decks.Troop) != 0 || len(w.Decks.Order) != 0 || w.TroopCount == 0 || w.OrderCount == 0 {
			t.Fatal("deck order leaked or counts missing")
		}
		if len(w.ScoutDrawn) != 0 {
			t.Fatal("scout draws leaked")
		}
	}
	f := roundtrip(t, game.FilterState(st, alice))
	w := wireOf(t, f)
	if len(w.Hands[alice]) != 3 || len(w.Hands[bob]) != 0 || len(w.ScoutDrawn) != 1 {
		t.Fatal("alice sees her own hand and draws, not bob's hand")
	}
	// known_top: finish the Scout and check only alice sees her knowledge.
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "troop"})
	st = mustApply(t, st, alice, map[string]any{"action": ActionScoutDraw, "deck": "troop"})
	h := tableP(t, st).hands[0].list()
	st = mustApply(t, st, alice, scoutReturn(h[0], h[1]))
	if len(wireOf(t, roundtrip(t, game.FilterState(st, alice))).KnownTop[alice].Troop) != 2 {
		t.Fatal("alice keeps her known tops")
	}
	if k := wireOf(t, roundtrip(t, game.FilterState(st, bob))).KnownTop[alice]; len(k.Troop)+len(k.Order) != 0 {
		t.Fatal("bob must not see alice's known tops")
	}
	// Claimability and formations are public.
	if !reflect.DeepEqual(wireOf(t, roundtrip(t, game.FilterState(st, bob))).Posts, wireOf(t, st).Posts) {
		t.Fatal("posts must be identical for every viewer")
	}
}

// ---------------------------------------------------------------------------
// Random play invariants
// ---------------------------------------------------------------------------

// TestRandomGames plays whole random games in both modes and checks the
// invariants after every move: cards are conserved, hands never exceed the
// limit outside a Scout Report, the game always ends, and the engine agrees
// with the move enumeration.
func TestRandomGames(t *testing.T) {
	n := 40
	if arena.Light() {
		n = 4
	}
	for g := 0; g < n; g++ {
		mode := []string{ModeBase, ModeOrders}[g%2]
		rng := rand.New(rand.NewSource(int64(100 + g)))
		st := mustNewGame(t, mode, int64(g))
		for step := 0; ; step++ {
			if over, _ := game.IsOver(st); over {
				break
			}
			if step > 1000 {
				t.Fatalf("game %d did not finish", g)
			}
			tb := tableOf(t, st)
			assertConservation(t, &tb)
			for p := 0; p < 2; p++ {
				inScout := p == int(tb.current) && (tb.phase == phaseScoutDraw || tb.phase == phaseScoutReturn)
				if !inScout && int(tb.hands[p].n) > tb.handLimit() {
					t.Fatalf("game %d: hand %d over limit", g, tb.hands[p].n)
				}
			}
			ms := allLegalMoves(&tb, int(tb.current))
			if len(ms) == 0 {
				t.Fatalf("game %d: no legal move", g)
			}
			m := ms[rng.Intn(len(ms))]
			payload, _ := m.Payload()
			st = mustApply(t, st, string(st.CurrentPlayerID), payload)
		}
	}
}

// A player who cannot play and times out instead of passing must still
// count toward the stalemate, or an idle seat would keep the game alive.
func TestTimeout_WithoutLegalPlayCountsAsPass(t *testing.T) {
	tb := emptyTable(false)
	tb.posts[0].owner = 0
	st := stateOf(t, tb)
	next, err := game.ApplyMove(st, timeoutMove(st, "lose_turn"))
	if err != nil {
		t.Fatal(err)
	}
	st = roundtrip(t, next)
	if wireOf(t, st).Passes != 1 {
		t.Fatal("timeout without a legal play counts as a pass")
	}
	st = mustApply(t, st, bob, map[string]any{"action": ActionPass})
	if over, res := game.IsOver(st); !over || string(*res.WinnerID) != alice {
		t.Fatal("timeout plus pass is a stalemate")
	}
	// With a legal play the timeout does not count.
	tb = emptyTable(false)
	give(&tb, 0, tc("CRIMSON", 1))
	st = stateOf(t, tb)
	next, _ = game.ApplyMove(st, timeoutMove(st, "lose_turn"))
	if wireOf(t, roundtrip(t, next)).Passes != 0 {
		t.Fatal("timeout with a legal play is not a pass")
	}
}
