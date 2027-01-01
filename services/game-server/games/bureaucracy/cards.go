package bureaucracy

import (
	"math/rand/v2"
	"slices"
)

// The eight dossier types (section 2). A card's type is its id divided by
// copiesPerType, so ids 0 to 7 are Tax Audits, 8 to 15 Zoning Citations and
// so on. The names are the wire values clients and move payloads use.
const (
	numTypes      = 8
	copiesPerType = 8
	deckSize      = numTypes * copiesPerType
	// sanctionCount copies of one type in a Liability Tray end the game
	// (section 8).
	sanctionCount = 4
	// twoPlayerRemoved cards leave the game unseen in a 2-player game
	// (section 3).
	twoPlayerRemoved = 10
)

var typeNames = [numTypes]string{
	"tax_audit",
	"zoning_citation",
	"noise_complaint",
	"health_violation",
	"subpoena",
	"permit_freeze",
	"bribery_probe",
	"asset_seizure",
}

// typeOf returns the dossier type index of a card id.
func typeOf(id int) int { return id / copiesPerType }

// typeName returns the wire name of a card id's type.
func typeName(id int) string { return typeNames[typeOf(id)] }

// typeIndex returns the index of a wire type name, or -1.
func typeIndex(name string) int { return slices.Index(typeNames[:], name) }

// validCard reports whether id names one of the 64 cards.
func validCard(id int) bool { return id >= 0 && id < deckSize }

// shuffledDeck returns the 64 card ids in an order drawn from rng.
func shuffledDeck(rng *rand.Rand) []int {
	deck := make([]int, deckSize)
	for i := range deck {
		deck[i] = i
	}
	rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	return deck
}
