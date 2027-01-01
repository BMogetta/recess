package botbench

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	_ "github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot/bench"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// fakeGit is a checkout at top with a fixed HEAD.
type fakeGit struct {
	top   string
	err   error
	sha   string
	dirty bool
}

func (g fakeGit) Toplevel(context.Context) (string, error) { return g.top, g.err }
func (g fakeGit) State(context.Context) (string, bool)     { return g.sha, g.dirty }

func testEnv(git Git) (Env, *bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer
	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return Env{
		Stdout: &stdout,
		Stderr: &stderr,
		Now:    func() time.Time { return t0 },
		Git:    git,
	}, &stdout, &stderr
}

const tinyConfig = `{"deals": 1, "seed": 1, "configurations": [{"name": "easy", "profile": "easy"}]}`

// checkout lays out a fake repository: the benchmarks directory with a
// tiny tictactoe config, and the strength package directory.
func checkout(t *testing.T) (top, out string) {
	t.Helper()
	top = t.TempDir()
	out = filepath.Join(top, "benchmarks", "bots")
	writeFile(t, filepath.Join(out, "configs", "tictactoe.json"), tinyConfig)
	if err := os.MkdirAll(filepath.Join(top, "services", "game-server", "internal", "bot", "strength"), 0o755); err != nil {
		t.Fatal(err)
	}
	return top, out
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		writeFile(t, path, got)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n%s", path, got)
	}
}

func TestParseRunDefaults(t *testing.T) {
	cfg, err := ParseRun(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := RunConfig{Game: "", Config: "", Workers: min(4, runtime.NumCPU()), Out: ""}
	if cfg != want {
		t.Errorf("defaults %+v, want %+v", cfg, want)
	}
}

func TestParseRunFlags(t *testing.T) {
	cfg, err := ParseRun([]string{"-game", "tictactoe", "-config", "c.json", "-workers", "3", "-out", "o"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if want := (RunConfig{Game: "tictactoe", Config: "c.json", Workers: 3, Out: "o"}); cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
	var usage bytes.Buffer
	if _, err := ParseRun([]string{"-h"}, &usage); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: %v", err)
	}
	for _, name := range []string{"-game", "-config", "-workers", "-out"} {
		if !strings.Contains(usage.String(), name) {
			t.Errorf("usage lacks %s:\n%s", name, usage.String())
		}
	}
	if _, err := ParseRun([]string{"-workers", "x"}, io.Discard); !errors.Is(err, ErrUsage) {
		t.Errorf("bad value: %v, want ErrUsage", err)
	}
}

func TestParseReport(t *testing.T) {
	cfg, err := ParseReport(nil, io.Discard)
	if err != nil || cfg != (ReportConfig{}) {
		t.Errorf("defaults %+v, %v", cfg, err)
	}
	cfg, err = ParseReport([]string{"-out", "o"}, io.Discard)
	if err != nil || cfg.Out != "o" {
		t.Errorf("-out: %+v, %v", cfg, err)
	}
	if _, err := ParseReport([]string{"-game", "x"}, io.Discard); !errors.Is(err, ErrUsage) {
		t.Errorf("unknown flag: %v, want ErrUsage", err)
	}
}

func TestMainUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}} {
		env, _, stderr := testEnv(fakeGit{})
		if err := Main(context.Background(), args, env); !errors.Is(err, ErrUsage) {
			t.Errorf("%v: %v, want ErrUsage", args, err)
		}
		if !strings.HasPrefix(stderr.String(), "usage:\n  botbench run") || !strings.Contains(stderr.String(), "tictactoe") {
			t.Errorf("%v: usage %q", args, stderr.String())
		}
	}
	env, _, _ := testEnv(fakeGit{})
	if err := Main(context.Background(), []string{"run", "-bogus"}, env); !errors.Is(err, ErrUsage) {
		t.Errorf("run -bogus: %v", err)
	}
	if err := Main(context.Background(), []string{"report", "-bogus"}, env); !errors.Is(err, ErrUsage) {
		t.Errorf("report -bogus: %v", err)
	}
	if err := Main(context.Background(), []string{"run"}, env); err == nil || err.Error() != "run: -game is required" {
		t.Errorf("run without -game: %v", err)
	}
}

// TestRun plays a tiny tictactoe benchmark into a fake checkout: the
// results file, the regenerated report and the strength file appear, and
// the console output is pinned by a golden file.
func TestRun(t *testing.T) {
	top, out := checkout(t)
	env, stdout, _ := testEnv(fakeGit{top: top, sha: "0123456789abcdef"})
	args := []string{"run", "-game", "tictactoe", "-workers", "1", "-out", out}
	if err := Main(context.Background(), args, env); err != nil {
		t.Fatal(err)
	}
	golden(t, "run", strings.ReplaceAll(stdout.String(), top, "$TOP"))

	path := filepath.Join(out, "tictactoe", "2026-01-02-0123456.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := bench.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Game != "tictactoe" || res.Commit != "0123456789abcdef" || res.Dirty || res.Workers != 1 ||
		len(res.Games) != 6 || len(res.Ratings) != 3 || !res.StartedAt.Equal(env.Now()) {
		t.Errorf("result %+v", res)
	}
	for _, f := range []string{
		filepath.Join(out, "README.md"),
		filepath.Join(top, "services", "game-server", "internal", "bot", "strength", "measured.json"),
	} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}

	// A second run on the same day and commit does not replace the first.
	if err := Main(context.Background(), args, env); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "tictactoe", "2026-01-02-0123456-2.json")); err != nil {
		t.Error(err)
	}

	// analyze rewrites the file with the same statistics.
	stdout.Reset()
	if err := Main(context.Background(), []string{"analyze", path}, env); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "reanalyzed "+path+"\n" {
		t.Errorf("analyze output %q", stdout.String())
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, again) {
		t.Error("analyze changed the statistics of a fresh run")
	}
}

// TestRunDefaultOut runs with neither -out nor -config: both come from the
// checkout, and the strength file is written.
func TestRunDefaultOut(t *testing.T) {
	top, out := checkout(t)
	env, _, _ := testEnv(fakeGit{top: top, sha: "abc", dirty: true})
	if err := Main(context.Background(), []string{"run", "-game", "tictactoe", "-workers", "0"}, env); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "tictactoe", "2026-01-02-abc-dirty.json")); err != nil {
		t.Error(err)
	}
}

func TestRunWithMistakes(t *testing.T) {
	top, out := checkout(t)
	cfg := filepath.Join(top, "mistakes.json")
	writeFile(t, cfg, `{"deals": 1, "seed": 1, "configurations": [{"name": "easy", "profile": "easy"}],
		"mistakes": {"profile": "easy", "iterations": 20, "every": 2, "game_fraction": 1}}`)
	env, stdout, _ := testEnv(fakeGit{top: top, sha: "abc"})
	if err := Main(context.Background(), []string{"run", "-game", "tictactoe", "-config", cfg, "-out", out}, env); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "mistakes (reference evaluator time") {
		t.Errorf("no mistake summary:\n%s", stdout.String())
	}
}

func TestRunErrors(t *testing.T) {
	top, out := checkout(t)
	bad := filepath.Join(top, "bad.json")
	writeFile(t, bad, `{`)
	unknownProfile := filepath.Join(top, "unknown.json")
	writeFile(t, unknownProfile, `{"deals": 1, "configurations": [{"name": "x", "profile": "nope"}]}`)
	badMistakes := filepath.Join(top, "mistakes.json")
	writeFile(t, badMistakes, `{"deals": 1, "configurations": [{"name": "easy", "profile": "easy"}], "mistakes": {"profile": "nope"}}`)
	cases := map[string][]string{
		"unknown game":    {"-game", "nope", "-out", out},
		"missing config":  {"-game", "tictactoe", "-config", filepath.Join(top, "missing.json"), "-out", out},
		"bad config":      {"-game", "tictactoe", "-config", bad, "-out", out},
		"unknown profile": {"-game", "tictactoe", "-config", unknownProfile, "-out", out},
		"bad mistakes":    {"-game", "tictactoe", "-config", badMistakes, "-out", out},
	}
	for name, args := range cases {
		env, _, _ := testEnv(fakeGit{top: top})
		if err := Main(context.Background(), append([]string{"run"}, args...), env); err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	env, _, _ := testEnv(fakeGit{err: errors.New("no git")})
	err := Main(context.Background(), []string{"run", "-game", "tictactoe"}, env)
	if err == nil || err.Error() != "not in a git checkout: pass -out" {
		t.Errorf("outside a checkout: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	env, _, _ = testEnv(fakeGit{top: top})
	if err := Main(ctx, []string{"run", "-game", "tictactoe", "-out", out}, env); err == nil {
		t.Error("cancelled run: no error")
	}
}

func TestReport(t *testing.T) {
	top, out := checkout(t)
	env, stdout, _ := testEnv(fakeGit{top: top, sha: "abc"})
	if err := Main(context.Background(), []string{"run", "-game", "tictactoe", "-out", out}, env); err != nil {
		t.Fatal(err)
	}
	readme := filepath.Join(out, "README.md")
	if err := os.Remove(readme); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if err := Main(context.Background(), []string{"report"}, env); err != nil {
		t.Fatal(err)
	}
	golden(t, "report", strings.ReplaceAll(stdout.String(), top, "$TOP"))
	if _, err := os.Stat(readme); err != nil {
		t.Error(err)
	}

	// Outside the committed benchmarks no strength file is written.
	elsewhere := t.TempDir()
	stdout.Reset()
	if err := Main(context.Background(), []string{"report", "-out", elsewhere}, env); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "regenerated "+filepath.Join(elsewhere, "README.md")+"\n" {
		t.Errorf("report elsewhere: %q", stdout.String())
	}

	env, _, _ = testEnv(fakeGit{err: errors.New("no git")})
	if err := Main(context.Background(), []string{"report"}, env); err == nil {
		t.Error("report outside a checkout: no error")
	}
}

func TestAnalyzeErrors(t *testing.T) {
	dir := t.TempDir()
	env, _, _ := testEnv(fakeGit{})
	if err := Analyze(nil, env); err == nil || err.Error() != "analyze: name at least one results file" {
		t.Errorf("no files: %v", err)
	}
	bad := filepath.Join(dir, "bad.json")
	writeFile(t, bad, `{`)
	unknown := filepath.Join(dir, "unknown.json")
	writeFile(t, unknown, `{"schema_version": 2, "game": "nope"}`)
	for _, p := range []string{filepath.Join(dir, "missing.json"), bad, unknown} {
		if err := Analyze([]string{p}, env); err == nil {
			t.Errorf("%s: no error", filepath.Base(p))
		}
	}
}

func TestPrintSummary(t *testing.T) {
	res := bench.Result{
		Ratings: []bench.Rating{
			{Name: "random", Tally: bench.Tally{Losses: 4}},
			{Name: "hard", Rating: 612.4, Low: 500.2, High: 700.9, Tally: bench.Tally{Wins: 3, Draws: 1}},
		},
		Cooperative: []bench.CoopStats{
			{Name: "medium", SuccessRate: 0.5, SuccessLow: 0.25, SuccessHigh: 0.75, MeanScore: 3.25, MaxScore: 5},
		},
		Games: []bench.GameRecord{{EvalMS: 1500}, {EvalMS: 2600}},
		Mistakes: []bench.MistakeStats{
			{Name: "hard", Samples: 42, AgreeRate: 0.9, Mean: 0.012, P90: 0.05},
		},
	}
	var out bytes.Buffer
	PrintSummary(&out, res)
	golden(t, "summary", out.String())
}

func TestResultPath(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	if got, want := resultPath(dir, "g", day, "abcdef123", true), filepath.Join(dir, "g", "2026-03-04-abcdef1-dirty.json"); got != want {
		t.Errorf("dirty: %s, want %s", got, want)
	}
	first := resultPath(dir, "g", day, "abc", false)
	writeFile(t, first, "{}")
	writeFile(t, filepath.Join(dir, "g", "2026-03-04-abc-2.json"), "{}")
	if got, want := resultPath(dir, "g", day, "abc", false), filepath.Join(dir, "g", "2026-03-04-abc-3.json"); got != want {
		t.Errorf("taken: %s, want %s", got, want)
	}
}

func TestStrengthFileFor(t *testing.T) {
	top := t.TempDir()
	want := filepath.Join(top, "services", "game-server", "internal", "bot", "strength", "measured.json")
	cases := map[string]string{
		"":                                       want,
		filepath.Join(top, "benchmarks", "bots"): want,
		filepath.Join(top, "elsewhere"):          "",
	}
	for out, w := range cases {
		if got := strengthFileFor(top, out); got != w {
			t.Errorf("out %q: %q, want %q", out, got, w)
		}
	}
	if got := strengthPath(context.Background(), fakeGit{err: errors.New("no git")}, ""); got != "" {
		t.Errorf("outside a checkout: %q", got)
	}
}

func TestDefaultEnv(t *testing.T) {
	env := DefaultEnv()
	if env.Stdout != os.Stdout || env.Stderr != os.Stderr || env.Now == nil {
		t.Errorf("%+v", env)
	}
	if _, ok := env.Git.(ExecGit); !ok {
		t.Errorf("git %T", env.Git)
	}
}
