package report

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/recess/game-server/internal/bot/bench"
)

func wellFormed(t *testing.T, svg string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(svg))
	for {
		if _, err := d.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			t.Fatalf("SVG is not well-formed XML: %v", err)
		}
	}
}

func headToHead(commit string, day int, greedy float64) bench.Result {
	return bench.Result{
		SchemaVersion: bench.SchemaVersion, Game: "tictactoe", Commit: commit, Deals: 2, Seed: 1,
		StartedAt: time.Date(2026, 12, day, 10, 0, 0, 0, time.UTC),
		Configurations: []bench.Configuration{
			{Name: "random", Kind: bench.KindRandom},
			{Name: "greedy", Kind: bench.KindGreedy},
			{Name: "b@iterations=10", Kind: bench.KindBot, Group: "b", Profile: "easy", Effective: &bench.Effective{Iterations: 10}},
			{Name: "b@iterations=100", Kind: bench.KindBot, Group: "b", Profile: "easy", Effective: &bench.Effective{Iterations: 100}},
		},
		Ratings: []bench.Rating{
			{Name: "random"},
			{Name: "greedy", Rating: greedy, Low: greedy - 50, High: greedy + 50, Tally: bench.Tally{Wins: 3}},
			{Name: "b@iterations=10", Rating: 100, Low: 50, High: 150},
			{Name: "b@iterations=100", Rating: 400, Low: 300, High: 500},
		},
		HeadToHead: [][]bench.Tally{{{}, {Losses: 2}, {}, {}}, {{Wins: 2}, {}, {}, {}}, {{}, {}, {}, {}}, {{}, {}, {}, {}}},
	}
}

func TestGenerate_WritesChartsAndReadme(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tictactoe"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, res := range map[string]bench.Result{
		"2026-12-02-bbbbbbb.json": headToHead("bbbbbbbbbb", 2, 250),
		"2026-12-01-aaaaaaa.json": headToHead("aaaaaaaaaa", 1, 200),
	} {
		raw, err := jsonIndent(res)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "tictactoe", name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A config file must not be read as a result.
	if err := os.MkdirAll(filepath.Join(dir, ConfigsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConfigsDir, "tictactoe.json"), []byte(`{"deals":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	runs, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs["tictactoe"]) != 2 || runs["tictactoe"][0].Result.Commit != "aaaaaaaaaa" {
		t.Fatalf("runs not loaded in time order: %+v", runs)
	}
	files := map[string]string{}
	for _, f := range Generate(runs) {
		files[f.Path] = f.Content
	}
	for _, p := range []string{"tictactoe/history.svg", "tictactoe/budget.svg"} {
		if files[p] == "" {
			t.Fatalf("%s not generated", p)
		}
		wellFormed(t, files[p])
	}
	readme := files["README.md"]
	for _, want := range []string{"](tictactoe/history.svg)", "](tictactoe/budget.svg)", "`greedy` (anchor) | 250", "bbbbbbb"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README lacks %q", want)
		}
	}
	if !strings.Contains(files["tictactoe/history.svg"], "aaaaaaa") {
		t.Error("history chart lacks the first run")
	}
	if strings.ContainsRune(readme, rune(0x2014)) {
		t.Error("README contains an em dash")
	}
}

func TestGenerate_MistakesAndBehaviour(t *testing.T) {
	res := headToHead("cccccccccc", 3, 200)
	res.MistakeConfig = &bench.MistakeConfig{Profile: "medium", Iterations: 4000, Every: 6, GameFraction: 0.5}
	res.Games = []bench.GameRecord{{Seats: []string{"random", "greedy"}, ThinkMS: []float64{1000, 3000}, EvalMS: 9000,
		Mistakes: []bench.MistakeSample{{Seat: 0, Best: 0.6, Chosen: 0.2}, {Seat: 1, Agree: true, Best: 0.5, Chosen: 0.5}}}}
	res.Mistakes = []bench.MistakeStats{
		{Name: "random", Samples: 1, AgreeRate: 0, Mean: 0.4, MeanLow: 0.4, MeanHigh: 0.4, SignedMean: 0.3, Median: 0.4, P90: 0.4, Over: []float64{1, 1, 1}},
		{Name: "greedy", Samples: 1, AgreeRate: 1, Over: []float64{0, 0, 0}},
		{Name: "b@iterations=10"},
		{Name: "b@iterations=100"},
	}
	res.Metrics = []bench.Metric{{Name: "share", Label: "Attack share", Num: "a", Den: "p", Percent: true}, {Name: "n", Label: "Per game", Num: "a"}}
	res.Behaviour = []bench.BehaviourStats{
		{Name: "random", Games: 2, Values: map[string]float64{"share": 0.25, "n": 1.5}},
		{Name: "greedy", Games: 2, Values: map[string]float64{"n": 0}},
	}
	files := map[string]string{}
	for _, f := range Generate(map[string][]Run{"tictactoe": {{File: "tictactoe/x.json", Result: res}}}) {
		files[f.Path] = f.Content
	}
	svg := files["tictactoe/mistakes.svg"]
	if svg == "" {
		t.Fatal("mistake chart not generated")
	}
	wellFormed(t, svg)
	if strings.Count(svg, "n=1") != 2 {
		t.Error("the chart should have one bar per configuration with samples")
	}
	readme := files["README.md"]
	for _, want := range []string{
		"### Mistakes", "](tictactoe/mistakes.svg)", "one decision in 6 of each seat, in 50% of the games: 2 decisions",
		"| `random` | 1 | 0% | 40.0% | 40.0% to 40.0% | 30.0% | 40.0% | 40.0% | 100% | 100% | 100% |",
		"### Behaviour", "| Configuration | Attack share | Per game |", "| `random` | 25.0% | 1.50 |", "| `greedy` | | 0.00 |",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README lacks %q", want)
		}
	}
	if strings.Contains(readme, "`b@iterations=10` | 0 |") {
		t.Error("a configuration without samples is listed")
	}
	if strings.ContainsRune(readme, rune(0x2014)) {
		t.Error("README contains an em dash")
	}
}

func TestMistakeShares_SumToOne(t *testing.T) {
	s := mistakeShares(bench.MistakeStats{Samples: 10, AgreeRate: 0.4, Over: []float64{0.3, 0.2, 0.1}})
	want := []float64{0.4, 0.3, 0.1, 0.1, 0.1}
	sum := 0.0
	for i, v := range s {
		if diff := v - want[i]; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("share %d = %v, want %v", i, v, want[i])
		}
		sum += v
	}
	if sum < 1-1e-9 || sum > 1+1e-9 || len(MistakeBuckets()) != len(s) {
		t.Errorf("shares %v sum to %v over %d buckets", s, sum, len(MistakeBuckets()))
	}
	if mistakeShares(bench.MistakeStats{}) != nil {
		t.Error("no samples should give no bar")
	}
}

func TestComparable_KeepsRunsWithTheLatestSettings(t *testing.T) {
	a := headToHead("a", 1, 100)
	a.Settings = map[string]string{"game_mode": "base"}
	b := headToHead("b", 2, 100)
	b.Settings = map[string]string{"game_mode": "orders"}
	c := headToHead("c", 3, 100)
	c.Settings = map[string]string{"game_mode": "orders"}
	got := comparable([]Run{{Result: a}, {Result: b}, {Result: c}})
	if len(got) != 2 || got[0].Result.Commit != "b" {
		t.Errorf("comparable kept %d runs, first %q", len(got), got[0].Result.Commit)
	}
}

func TestBudgetChart_OneCurvePerSweep(t *testing.T) {
	c, ok := budgetChart("x", headToHead("a", 1, 200))
	if !ok {
		t.Fatal("two budgets should give a chart")
	}
	if len(c.Series) != 3 || !c.Series[0].Reference || c.Series[2].Name != "b" || len(c.Series[2].Points) != 2 {
		t.Fatalf("series: %+v", c.Series)
	}
}

func TestCurveName(t *testing.T) {
	for in, want := range map[string]string{
		"medium":                               "medium",
		"b@iterations=100":                     "b",
		"b@exploration_c=0.5,iterations=100":   "b@exploration_c=0.5",
		"b@aggressiveness=1,exploration_c=0.5": "b@aggressiveness=1,exploration_c=0.5",
	} {
		if got := curveName(in); got != want {
			t.Errorf("curveName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestChart_CapsSeriesAndEscapes(t *testing.T) {
	c := Chart{Title: "a < b"}
	for i := 0; i < MaxSeries+2; i++ {
		c.Series = append(c.Series, Series{Name: "s&" + string(rune('a'+i)), Points: []Point{{X: 1, Y: float64(i), Low: 0, High: 10}}})
	}
	svg := c.SVG()
	wellFormed(t, svg)
	if !strings.Contains(svg, "+2 more in the table") {
		t.Error("extra series not reported")
	}
	if strings.Count(svg, "<circle") > 2*MaxSeries {
		t.Error("more series drawn than the palette holds")
	}
}

func TestNiceTicks(t *testing.T) {
	ticks := niceTicks(-37, 412, 6)
	if ticks[0] > -37 || ticks[len(ticks)-1] < 412 {
		t.Errorf("ticks %v do not cover the range", ticks)
	}
}

func jsonIndent(v any) ([]byte, error) { return json.MarshalIndent(v, "", " ") }

// A run played against a panel says so under its run line, naming the
// panel, since its head-to-head table is mostly empty.
func TestGenerate_NotesThePanel(t *testing.T) {
	res := headToHead("cccccccccc", 3, 250)
	res.Panel = []string{bench.AnchorRandom, bench.AnchorGreedy}
	files := Generate(map[string][]Run{"tictactoe": {{File: "tictactoe/c.json", Result: res}}})
	readme := files[len(files)-1]
	if readme.Path != "README.md" {
		t.Fatalf("last file %s, want README.md", readme.Path)
	}
	if !strings.Contains(readme.Content, "Panel: every configuration played only `random`, `greedy`") {
		t.Errorf("README does not note the panel:\n%s", readme.Content)
	}
	plain := Generate(map[string][]Run{"tictactoe": {{File: "tictactoe/c.json", Result: headToHead("cccccccccc", 3, 250)}}})
	if strings.Contains(plain[len(plain)-1].Content, "Panel:") {
		t.Error("a run without a panel must not mention one")
	}
}
