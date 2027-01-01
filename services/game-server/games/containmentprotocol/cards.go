package containmentprotocol

import (
	"math/rand/v2"
	"strings"
)

// Color is a cable color (a system). Multi exists only in Advanced Mode.
type Color int8

const (
	Red Color = iota
	Blue
	Green
	Yellow
	White
	Multi
	numColors = 6
	// noColor marks a card whose color the viewer cannot see.
	noColor Color = -1
)

var colorNames = [numColors]string{"RED", "BLUE", "GREEN", "YELLOW", "WHITE", "MULTI"}

func (c Color) String() string {
	if c < 0 || c >= numColors {
		return ""
	}
	return colorNames[c]
}

func parseColor(s string) (Color, bool) {
	for i, n := range colorNames {
		if strings.EqualFold(n, s) {
			return Color(i), true
		}
	}
	return noColor, false
}

// copiesPerValue is the 3/2/2/2/1 distribution of each color (section 2).
var copiesPerValue = [6]int{0, 3, 2, 2, 2, 1}

const (
	maxValue    = 5
	maxClues    = 8
	maxFaults   = 3
	cardsPerSet = 10
)

// Card is one module. Color is noColor and Value 0 when the viewer cannot see
// it. ID is the card's position in the shuffled deck: it identifies the card
// without saying anything about it.
type Card struct {
	ID    int
	Color Color
	Value int8
}

func (c Card) hidden() bool { return c.Color == noColor || c.Value == 0 }

// colorMask and valueMask are bit sets over colors (bit c) and values (bit v).
type colorMask uint8
type valueMask uint8

func colorBit(c Color) colorMask { return 1 << uint(c) }
func valueBit(v int8) valueMask  { return 1 << uint(v) }

const allValues valueMask = 0b111110

func (m colorMask) has(c Color) bool { return m&colorBit(c) != 0 }
func (m valueMask) has(v int8) bool  { return m&valueBit(v) != 0 }

func (m colorMask) list(n int) []Color {
	out := []Color{}
	for c := Color(0); int(c) < n; c++ {
		if m.has(c) {
			out = append(out, c)
		}
	}
	return out
}

func (m valueMask) list() []int8 {
	out := []int8{}
	for v := int8(1); v <= maxValue; v++ {
		if m.has(v) {
			out = append(out, v)
		}
	}
	return out
}

// allColors returns the mask of the colors in play: 5, or 6 in Advanced Mode.
func allColors(n int) colorMask { return colorMask(1<<uint(n)) - 1 }

// newDeck builds and shuffles the deck for n colors. Card IDs follow the
// shuffled order, so an ID reveals nothing about the card.
func newDeck(n int, rng *rand.Rand) []Card {
	cards := make([]Card, 0, n*cardsPerSet)
	for c := Color(0); int(c) < n; c++ {
		for v := int8(1); v <= maxValue; v++ {
			for k := 0; k < copiesPerValue[v]; k++ {
				cards = append(cards, Card{Color: c, Value: v})
			}
		}
	}
	rng.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	for i := range cards {
		cards[i].ID = i
	}
	return cards
}

// handSize is the starting hand size for n players (section 3 step 4).
func handSize(players int) int {
	if players <= 3 {
		return 5
	}
	return 4
}
