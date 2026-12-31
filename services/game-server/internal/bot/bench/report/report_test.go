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
