package mcts

import (
	"math"
	"math/rand"
	"testing"

	"github.com/recess/game-server/internal/bot"
)

func cands(spec ...[2]float64) []candidate {
	out := make([]candidate, len(spec))
	for i, s := range spec {
		out[i] = candidate{move: bot.BotMove(rune('a' + i)), visits: int(s[0]), value: s[1]}
	}
	return out
}

func noDraw(t *testing.T) func() float64 {
	return func() float64 {
		t.Fatal("the choice drew a random number at temperature 0")
		return 0
	}
}

// Without temperature or style the robust child wins, even against a less
// visited move with a higher mean.
func TestChooseFinal_ZeroIsRobustChild(t *testing.T) {
	c := cands([2]float64{100, 0.50}, [2]float64{60, 0.70}, [2]float64{100, 0.90}, [2]float64{5, 1})
	if got := chooseFinal(c, 0, 0, 0, noDraw(t)); got != "a" {
		t.Fatalf("got %s, want the robust child a", got)
	}
}

func TestChooseFinal_StyleWithinMargin(t *testing.T) {
	c := cands([2]float64{100, 0.60}, [2]float64{80, 0.58}, [2]float64{70, 0.50})
	c[1].style, c[2].style = 1, 1
	if got := chooseFinal(c, 0, 0, 0.04, noDraw(t)); got != "b" {
		t.Errorf("got %s, want b (2 points worse, full style)", got)
	}
	// c is 10 points worse: outside the margin whatever its style.
	c[1].style = 0
	if got := chooseFinal(c, 0, 0, 0.04, noDraw(t)); got != "a" {
		t.Errorf("got %s, want a", got)
	}
	// Half the style preference buys half the margin.
	c[1].style = 0.5
	if got := chooseFinal(c, 0, 0, 0.03, noDraw(t)); got != "a" {
		t.Errorf("got %s, want a (b needs 2 points, style gives 1.5)", got)
	}
}

// In a lost position utilities go negative; a candidate ordered before the
// robust child still wins when its utility is higher.
func TestChooseFinal_NegativeUtilitiesBeforeRobust(t *testing.T) {
	c := cands([2]float64{50, 0.01}, [2]float64{100, 0.01})
	c[0].style, c[1].style = -0.5, -1
	if got := chooseFinal(c, 1, 0, 0.1, noDraw(t)); got != "a" {
		t.Errorf("got %s, want a (utility -0.04 beats -0.09)", got)
	}
}

// A move with few visits never wins on style or luck.
func TestChooseFinal_VisitFloor(t *testing.T) {
	c := cands([2]float64{100, 0.60}, [2]float64{9, 0.95})
	c[1].style = 1
	if got := chooseFinal(c, 0, 0, 0.5, noDraw(t)); got != "a" {
		t.Errorf("got %s, want a: b has under a tenth of a's visits", got)
	}
	for i := 0; i < 200; i++ {
		if got := chooseFinal(c, 0, 10, 0, rand.New(rand.NewSource(int64(i))).Float64); got != "a" {
			t.Fatalf("draw %d picked b below the visit floor", i)
		}
	}
}

// Sampling follows exp(-loss/T), so the share of the worse move matches
// the softmax and the mean loss grows with the temperature.
func TestChooseFinal_TemperatureSoftmax(t *testing.T) {
	c := cands([2]float64{100, 0.60}, [2]float64{50, 0.50}, [2]float64{40, 0.30})
	const n = 20000
	prev := -1.0
	for _, temp := range []float64{0.02, 0.05, 0.1, 0.3} {
		rng := rand.New(rand.NewSource(7))
		counts := map[bot.BotMove]int{}
		for i := 0; i < n; i++ {
			counts[chooseFinal(c, 0, temp, 0, rng.Float64)]++
		}
		wb, wc := math.Exp(-0.1/temp), math.Exp(-0.3/temp)
		total := 1 + wb + wc
		for m, w := range map[bot.BotMove]float64{"a": 1, "b": wb, "c": wc} {
			want := w / total
			got := float64(counts[m]) / n
			if math.Abs(got-want) > 0.015 {
				t.Errorf("T=%v: share of %s = %.3f, want %.3f", temp, m, got, want)
			}
		}
		loss := (0.1*float64(counts["b"]) + 0.3*float64(counts["c"])) / n
		if loss <= prev {
			t.Errorf("T=%v: mean loss %.4f did not grow (previous %.4f)", temp, loss, prev)
		}
		prev = loss
	}
}

func TestChooseFinal_SamplesOnce(t *testing.T) {
	c := cands([2]float64{100, 0.60}, [2]float64{50, 0.50})
	draws := 0
	chooseFinal(c, 0, 0.1, 0, func() float64 { draws++; return 0.99999 })
	if draws != 1 {
		t.Errorf("drew %d numbers, want 1", draws)
	}
	if got := chooseFinal(c, 0, 0.1, 0, func() float64 { return math.Nextafter(1, 0) }); got != "b" {
		t.Errorf("a draw at the top end picked %s, want the last candidate b", got)
	}
}

func TestStylePreference(t *testing.T) {
	attack := bot.MoveStyle{Attack: 1}
	risky := bot.MoveStyle{Risk: 1}
	both := bot.MoveStyle{Attack: 1, Risk: 1}
	cases := []struct {
		name string
		s    bot.MoveStyle
		a, r float64
		want float64
	}{
		{"neutral ignores signals", both, 0.5, 0.5, 0},
		{"aggressive likes attacks", attack, 1, 0.5, 0.5},
		{"passive dislikes attacks", attack, 0, 0.5, -0.5},
		{"risk-loving likes risk", risky, 0.5, 0, 0.5},
		{"risk-averse dislikes risk", risky, 0.5, 1, -0.5},
		{"extremes add up to 1", both, 1, 0, 1},
		{"signals are clamped", bot.MoveStyle{Attack: 3, Risk: -2}, 1, 0, 0.5},
	}
	for _, c := range cases {
		got := stylePreference(c.s, bot.PersonalityProfile{Aggressiveness: c.a, RiskAversion: c.r})
		if math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
