package borderwatch

import "strconv"

// Card is a compact card identifier. Troop cards are 0..53
// (faction*9 + value-1); Order cards follow. Both Guard Champions share one
// identifier because they are identical. The wire format (state Data and
// move payloads) always uses the string names from String.
type Card int8

const (
	numFactions = 6
	numValues   = 9
	numTroops   = numFactions * numValues
)

// Order cards (section 2).
const (
	OrdChampion Card = numTroops + iota
	OrdVanguard
	OrdSquire
	OrdBlizzard
	OrdTrench
	OrdScout
	OrdRedeploy
	OrdAmbush
	OrdDefector

	cardEnd
	cardNone Card = -1
)

const numCards = int(cardEnd)

var factionNames = [numFactions]string{"CRIMSON", "SAPPHIRE", "EMERALD", "AMBER", "PURPLE", "SLATE"}

var orderNames = [...]string{
	OrdChampion - numTroops: "ORD_CHAMPION",
	OrdVanguard - numTroops: "ORD_VANGUARD",
	OrdSquire - numTroops:   "ORD_SQUIRE",
	OrdBlizzard - numTroops: "ORD_BLIZZARD",
	OrdTrench - numTroops:   "ORD_TRENCH",
	OrdScout - numTroops:    "ORD_SCOUT",
	OrdRedeploy - numTroops: "ORD_REDEPLOY",
	OrdAmbush - numTroops:   "ORD_AMBUSH",
	OrdDefector - numTroops: "ORD_DEFECTOR",
}

// orderDeckComposition is the 10-card Order Deck: two Guard Champions and
// one of every other Order card.
var orderDeckComposition = [...]Card{
	OrdChampion, OrdChampion, OrdVanguard, OrdSquire, OrdBlizzard,
	OrdTrench, OrdScout, OrdRedeploy, OrdAmbush, OrdDefector,
}

var cardByName = func() map[string]Card {
	m := make(map[string]Card, numCards)
	for c := Card(0); c < cardEnd; c++ {
		m[c.String()] = c
	}
	return m
}()

// troopCard returns the Troop card of faction f (0..5) and value v (1..9).
func troopCard(f, v int) Card { return Card(f*numValues + v - 1) }

func (c Card) isTroop() bool   { return c >= 0 && c < numTroops }
func (c Card) isOrder() bool   { return c >= numTroops && c < cardEnd }
func (c Card) faction() int    { return int(c) / numValues }
func (c Card) value() int      { return int(c)%numValues + 1 }
func (c Card) isWild() bool    { return c == OrdChampion || c == OrdVanguard || c == OrdSquire }
func (c Card) isTerrain() bool { return c == OrdBlizzard || c == OrdTrench }

// placesOnSide reports whether c occupies a slot on a player's side.
func (c Card) placesOnSide() bool { return c.isTroop() || c.isWild() }

// String returns the wire name of the card, for example CRIMSON_5 or
// ORD_SCOUT.
func (c Card) String() string {
	switch {
	case c.isTroop():
		return factionNames[c.faction()] + "_" + strconv.Itoa(c.value())
	case c.isOrder():
		return orderNames[c-numTroops]
	}
	return ""
}

func parseCard(s string) (Card, bool) {
	c, ok := cardByName[s]
	return c, ok
}

// valueMask is a bit set of card values: bit v is set when value v (1..9)
// is allowed.
type valueMask uint16

const allValues valueMask = 0b11_1111_1110

// wildValues returns the values a Wild Troop may take (section 6).
func wildValues(c Card) valueMask {
	switch c {
	case OrdChampion:
		return allValues
	case OrdVanguard:
		return 1 << 7
	case OrdSquire:
		return 1<<1 | 1<<2 | 1<<3
	}
	return 0
}

func (m valueMask) has(v int) bool { return m&(1<<uint(v)) != 0 }

func (m valueMask) highest() int {
	for v := numValues; v >= 1; v-- {
		if m.has(v) {
			return v
		}
	}
	return 0
}
