// Command botbench measures bot strength: it plays bot configurations
// against each other and rates them, then writes a versioned results file
// and regenerates the charts and README under benchmarks/bots.
//
// # Usage
//
//	go run ./cmd/botbench run -game <game> -config <file> [-workers N] [-out DIR]
//	go run ./cmd/botbench report [-out DIR]
//	go run ./cmd/botbench analyze <results.json>...
//
// run plays the configurations in the config file plus the two anchors
// (random and greedy), writes <out>/<game>/<date>-<sha>.json and
// regenerates the report. report regenerates the charts and README from
// the committed results. Both also write the measured strength of each
// built-in profile (internal/bot/strength/measured.json, which the add-bot
// picker shows) when -out is the repository's benchmarks/bots. analyze recomputes the statistics of existing
// results files from their games, in place.
//
// From the repo root, `make bench-bots GAME=<game> [CONFIG=<file>]` runs
// it with the game's committed config. See docs/testing.md, section "Bot
// benchmark", for the config format and how to read the results.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "github.com/recess/game-server/games/borderwatch"
	_ "github.com/recess/game-server/games/bureaucracy"
	_ "github.com/recess/game-server/games/centralyard"
	_ "github.com/recess/game-server/games/containmentprotocol"
	_ "github.com/recess/game-server/games/forgedprovenance"
	_ "github.com/recess/game-server/games/rootaccess"
	_ "github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/bot/bench/report"
	"github.com/recess/game-server/internal/bot/strength"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCmd(os.Args[2:])
	case "report":
		err = reportCmd(os.Args[2:])
	case "analyze":
		err = analyzeCmd(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "botbench:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage:
  botbench run -game <game> -config <file> [-workers N] [-out DIR]
  botbench report [-out DIR]
  botbench analyze <results.json>...
games: %s
`, strings.Join(bench.IDs(), ", "))
}

func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	game := fs.String("game", "", "game ID")
	configPath := fs.String("config", "", "configuration file (default: <out>/configs/<game>.json)")
	workers := fs.Int("workers", min(4, runtime.NumCPU()), "concurrent games (results do not depend on it)")
	out := fs.String("out", "", "benchmarks directory (default: <repo>/benchmarks/bots)")
	_ = fs.Parse(args)
	if *game == "" {
		return errors.New("run: -game is required")
	}
	dir, err := outDir(context.Background(), *out)
	if err != nil {
		return err
	}
	strengthFile := strengthPath(context.Background(), *out)
	if *configPath == "" {
		*configPath = filepath.Join(dir, "configs", *game+".json")
	}
	g, err := bench.Lookup(*game)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*configPath)
	if err != nil {
		return err
	}
	cfg, err := bench.ParseConfig(raw)
	if err != nil {
		return err
	}
	cfgs, err := bench.Resolve(g, cfg)
	if err != nil {
		return err
	}
	var reference *bench.MistakeConfig
	if cfg.Mistakes != nil {
		resolved, err := cfg.Mistakes.Resolved(g)
		if err != nil {
			return err
		}
		reference = &resolved
	}

	runner := bench.Runner{Game: g, Config: cfg, Configurations: cfgs, Workers: *workers}
	total := len(bench.Schedule(len(cfgs), cfg.Deals, g.Cooperative, runner.TableSize()))
	fmt.Printf("%s: %d configurations, %d games, %d workers\n", *game, len(cfgs), total, max(*workers, 1))
	start := time.Now()
	runner.Progress = func(done, total int) {
		if done == total || done%max(1, total/20) == 0 {
			fmt.Printf("  %d/%d games, %s\n", done, total, time.Since(start).Round(time.Second))
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	records, err := runner.Run(ctx)
	if err != nil {
		return err
	}

	commit, dirty := gitState(ctx)
	res := bench.Result{
		SchemaVersion:   bench.SchemaVersion,
		Game:            *game,
		StartedAt:       start.UTC().Truncate(time.Second),
		Commit:          commit,
		Dirty:           dirty,
		GoVersion:       runtime.Version(),
		Seed:            cfg.Seed,
		Deals:           cfg.Deals,
		TableSize:       runner.TableSize(),
		Settings:        runner.Settings(),
		Workers:         max(*workers, 1),
		DurationSeconds: time.Since(start).Round(time.Second).Seconds(),
		Model:           bench.Model{Bootstrap: cfg.Bootstrap},
		Configurations:  cfgs,
		Games:           records,
		MistakeConfig:   reference,
		Metrics:         g.Metrics,
	}
	if err := bench.Analyze(&res, g.Cooperative); err != nil {
		return err
	}
	name := res.StartedAt.Format("2006-01-02") + "-" + shortSHA(commit)
	if dirty {
		name += "-dirty"
	}
	// A second run on the same day and commit gets a numbered name instead
	// of replacing the first.
	path := filepath.Join(dir, *game, name+".json")
	for k := 2; fileExists(path); k++ {
		path = filepath.Join(dir, *game, fmt.Sprintf("%s-%d.json", name, k))
	}
	if err := writeJSON(path, res); err != nil {
		return err
	}
	printSummary(res)
	fmt.Println("wrote", path)
	return regenerate(dir, strengthFile)
}

func reportCmd(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("out", "", "benchmarks directory (default: <repo>/benchmarks/bots)")
	_ = fs.Parse(args)
	dir, err := outDir(context.Background(), *out)
	if err != nil {
		return err
	}
	return regenerate(dir, strengthPath(context.Background(), *out))
}

func analyzeCmd(paths []string) error {
	if len(paths) == 0 {
		return errors.New("analyze: name at least one results file")
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		res, err := bench.Decode(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		g, err := bench.Lookup(res.Game)
		if err != nil {
			return err
		}
		res.Ratings, res.HeadToHead, res.Cooperative, res.DrawParameter = nil, nil, nil, 0
		res.Mistakes, res.Behaviour = nil, nil
		if err := bench.Analyze(&res, g.Cooperative); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if err := writeJSON(p, res); err != nil {
			return err
		}
		fmt.Println("reanalyzed", p)
	}
	return nil
}

// regenerate rewrites the charts and README under dir and, when
// strengthFile is set, the measured strength file.
func regenerate(dir, strengthFile string) error {
	runs, err := report.Load(dir)
	if err != nil {
		return err
	}
	if strengthFile != "" {
		raw, err := strength.Encode(report.Strength(runs))
		if err != nil {
			return err
		}
		if err := os.WriteFile(strengthFile, raw, 0o644); err != nil {
			return err
		}
		fmt.Println("regenerated", strengthFile)
	}
	for _, f := range report.Generate(runs) {
		path := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.Content), 0o644); err != nil {
			return err
		}
	}
	fmt.Println("regenerated", filepath.Join(dir, "README.md"))
	return nil
}

func printSummary(res bench.Result) {
	for _, r := range res.Ratings {
		fmt.Printf("  %-36s %7.0f  [%5.0f, %5.0f]  %d-%d-%d\n", r.Name, r.Rating, r.Low, r.High, r.Wins, r.Draws, r.Losses)
	}
	for _, c := range res.Cooperative {
		fmt.Printf("  %-36s success %5.1f%% [%5.1f, %5.1f]  score %.1f/%d\n", c.Name,
			100*c.SuccessRate, 100*c.SuccessLow, 100*c.SuccessHigh, c.MeanScore, c.MaxScore)
	}
	if len(res.Mistakes) > 0 {
		eval := 0.0
		for _, g := range res.Games {
			eval += g.EvalMS
		}
		fmt.Printf("  mistakes (reference evaluator time %.0f s, summed over workers):\n", eval/1000)
	}
	for _, m := range res.Mistakes {
		fmt.Printf("  %-36s n=%4d  agree %5.1f%%  mean %5.1f%%  p90 %5.1f%%\n", m.Name, m.Samples,
			100*m.AgreeRate, 100*m.Mean, 100*m.P90)
	}
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// outDir returns dir, or benchmarks/bots at the repository root.
func outDir(ctx context.Context, dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}
	top, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", errors.New("not in a git checkout: pass -out")
	}
	return filepath.Join(strings.TrimSpace(string(top)), "benchmarks", "bots"), nil
}

// strengthPath returns where the measured strength file goes: the strength
// package of this checkout, or nowhere when the results come from another
// directory than the committed benchmarks.
func strengthPath(ctx context.Context, out string) string {
	top, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	return strengthFileFor(strings.TrimSpace(string(top)), out)
}

// strengthFileFor is strengthPath for the checkout at top: out empty means
// the default, top/benchmarks/bots (as `make bench-bots` passes explicitly).
func strengthFileFor(top, out string) string {
	if out != "" {
		abs, err := filepath.Abs(out)
		if err != nil || filepath.Clean(abs) != filepath.Join(top, "benchmarks", "bots") {
			return ""
		}
	}
	return filepath.Join(top, "services", "game-server", "internal", "bot", "strength", strength.FileName)
}

// gitState returns the HEAD commit and whether tracked files differ from it.
// Module checksum files are ignored: the go command rewrites them on its own
// (go.work.sum in particular), and they do not change what the code does.
func gitState(ctx context.Context) (string, bool) {
	sha, err := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown", false
	}
	status, _ := exec.CommandContext(ctx, "git", "status", "--porcelain", "--untracked-files=no", "--",
		":/", ":(exclude,top)go.work.sum", ":(exclude,glob,top)**/go.sum").Output()
	return strings.TrimSpace(string(sha)), len(strings.TrimSpace(string(status))) > 0
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
