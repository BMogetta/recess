package centralyard

// Card is a compact card identifier. Goods types are 0..5, Guard is 6.
// The wire format (state Data and move payloads) always uses the string
// names below; Card only exists so the rules core and the bot can work on
// fixed-size arrays instead of maps.
type Card int8

const (
	GoodPhone Card = iota
	GoodPills
	GoodShiv
	GoodClothes
	GoodTea
	GoodCigs
	Guard

	cardNone Card = -1
)

// numGoods is the number of goods types (everything except Guard).
const numGoods = 6

const (
	handLimit         = 7
	marketSize        = 5
	yardControlPoints = 5
	setupGuards       = 3
	startingHand      = 5
	emptyStacksEnd    = 3
	// noProgressLimit ends the round after this many consecutive turns (10
	// per player) with no card drawn from the Supply Deck and no sale, so
	// an exchange loop cannot stall a round forever.
	noProgressLimit = 20
)

var cardNames = [...]string{
	GoodPhone:   "GOOD_PHONE",
	GoodPills:   "GOOD_PILLS",
	GoodShiv:    "GOOD_SHIV",
	GoodClothes: "GOOD_CLOTHES",
	GoodTea:     "GOOD_TEA",
	GoodCigs:    "GOOD_CIGS",
	Guard:       "UTIL_GUARD",
}

// String returns the wire name of the card.
func (c Card) String() string {
	if c < 0 || int(c) >= len(cardNames) {
		return ""
	}
	return cardNames[c]
}

// isGood reports whether c is one of the six goods types.
func (c Card) isGood() bool { return c >= 0 && c < numGoods }

// isExpensive reports whether c is an expensive good (min sale size 2).
func (c Card) isExpensive() bool { return c == GoodPhone || c == GoodPills || c == GoodShiv }

// minSale is the smallest legal sale size for a goods type.
func (c Card) minSale() int {
	if c.isExpensive() {
		return 2
	}
	return 1
}

// parseCard converts a wire name to a Card. ok is false for unknown names.
func parseCard(s string) (Card, bool) {
	for i, n := range cardNames {
		if n == s {
			return Card(i), true
		}
	}
	return cardNone, false
}

// deckComposition is the number of copies of each card in the 55-card deck.
var deckComposition = [numGoods + 1]int{
	GoodPhone:   6,
	GoodPills:   6,
	GoodShiv:    6,
	GoodClothes: 8,
	GoodTea:     8,
	GoodCigs:    10,
	Guard:       11,
}

// goodsTokenValues lists each goods stack top to bottom.
var goodsTokenValues = [numGoods][]int8{
	GoodPhone:   {7, 7, 5, 5, 5},
	GoodPills:   {6, 6, 5, 5, 5},
	GoodShiv:    {5, 5, 5, 5, 5},
	GoodClothes: {5, 3, 3, 2, 2, 1, 1},
	GoodTea:     {5, 3, 3, 2, 2, 1, 1},
	GoodCigs:    {4, 3, 2, 1, 1, 1, 1, 1, 1},
}

// Bonus tiers. Tier index 0 is the exact 3-card sale, 1 the exact 4-card
// sale and 2 the 5-or-more sale.
const numTiers = 3

var tierNames = [numTiers]string{"BON_3", "BON_4", "BON_5"}

// bonusTokenValues lists the values of each tier before shuffling.
var bonusTokenValues = [numTiers][]int8{
	{3, 3, 2, 2, 2, 1, 1},
	{6, 6, 5, 5, 4, 4},
	{10, 10, 9, 8, 8},
}

// tierForSale returns the bonus tier earned by selling k cards, or -1.
func tierForSale(k int) int {
	switch {
	case k == 3:
		return 0
	case k == 4:
		return 1
	case k >= 5:
		return 2
	}
	return -1
}

func parseTier(s string) (int, bool) {
	for i, n := range tierNames {
		if n == s {
			return i, true
		}
	}
	return -1, false
}
