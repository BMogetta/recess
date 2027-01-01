// Package botbench implements the subcommands of cmd/botbench: run plays
// bot configurations against each other and writes a versioned results
// file, report regenerates the charts, README and measured strength file,
// and analyze recomputes the statistics of existing results files.
package botbench

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/recess/game-server/internal/bot/bench"
	"github.com/recess/game-server/internal/bot/bench/report"
	"github.com/recess/game-server/internal/bot/strength"
)

// ErrUsage is returned for a missing or unknown subcommand and for flags
// that do not parse. The usage or the flag error is already printed.
var ErrUsage = errors.New("usage")

// Env is what the subcommands read from and write to outside their
// arguments.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	// Now is the clock: the run's start time names the results file.
	Now func() time.Time
	// Git answers questions about the checkout the command runs in.
	Git Git
}

// DefaultEnv is the environment of the real command.
func DefaultEnv() Env {
	return Env{Stdout: os.Stdout, Stderr: os.Stderr, Now: time.Now, Git: ExecGit{}}
}

// Main runs the subcommand named by args[0] with the rest of args.
func Main(ctx context.Context, args []string, env Env) error {
	if len(args) < 1 {
		Usage(env.Stderr)
		return ErrUsage
	}
	switch args[0] {
	case "run":
		cfg, err := ParseRun(args[1:], env.Stderr)
		if err != nil {
			return err
		}
		return Run(ctx, cfg, env)
	case "report":
		cfg, err := ParseReport(args[1:], env.Stderr)
		if err != nil {
			return err
		}
		return Report(ctx, cfg, env)
	case "analyze":
		return Analyze(args[1:], env)
	default:
		Usage(env.Stderr)
		return ErrUsage
	}
}

// Usage prints the command's usage to w.
func Usage(w io.Writer) {
	_, _ = fmt.Fprintf(w, `usage:
  botbench run -game <game> -config <file> [-workers N] [-out DIR]
  botbench report [-out DIR]
  botbench analyze <results.json>...
games: %s
`, strings.Join(bench.IDs(), ", "))
}

// RunConfig holds the flags of `botbench run`.
type RunConfig struct {
	Game string
	// Config is the configuration file; empty means <out>/configs/<game>.json.
	Config  string
	Workers int
	// Out is the benchmarks directory; empty means <repo>/benchmarks/bots.
	Out string
}

// ReportConfig holds the flags of `botbench report`.
type ReportConfig struct {
	Out string
}

// parseFlags parses args into fs. -h returns flag.ErrHelp, any other parse
// error ErrUsage; fs has printed either already.
func parseFlags(fs *flag.FlagSet, args []string, output io.Writer) error {
	fs.SetOutput(output)
	err := fs.Parse(args)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUsage, err)
}

// ParseRun parses the flags of `botbench run`.
func ParseRun(args []string, output io.Writer) (RunConfig, error) {
	var cfg RunConfig
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.StringVar(&cfg.Game, "game", "", "game ID")
	fs.StringVar(&cfg.Config, "config", "", "configuration file (default: <out>/configs/<game>.json)")
	fs.IntVar(&cfg.Workers, "workers", min(4, runtime.NumCPU()), "concurrent games (results do not depend on it)")
	fs.StringVar(&cfg.Out, "out", "", "benchmarks directory (default: <repo>/benchmarks/bots)")
	if err := parseFlags(fs, args, output); err != nil {
		return RunConfig{}, err
	}
	return cfg, nil
}

// ParseReport parses the flags of `botbench report`.
func ParseReport(args []string, output io.Writer) (ReportConfig, error) {
	var cfg ReportConfig
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.StringVar(&cfg.Out, "out", "", "benchmarks directory (default: <repo>/benchmarks/bots)")
	if err := parseFlags(fs, args, output); err != nil {
		return ReportConfig{}, err
	}
	return cfg, nil
}

// Run plays the configurations of cfg, writes
// <out>/<game>/<date>-<sha>.json and regenerates the report.
func Run(ctx context.Context, cfg RunConfig, env Env) error {
	if cfg.Game == "" {
		return errors.New("run: -game is required")
	}
	dir, err := outDir(ctx, env.Git, cfg.Out)
	if err != nil {
		return err
	}
	strengthFile := strengthPath(ctx, env.Git, cfg.Out)
	configPath := cfg.Config
	if configPath == "" {
		configPath = filepath.Join(dir, "configs", cfg.Game+".json")
	}
	g, err := bench.Lookup(cfg.Game)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	benchCfg, err := bench.ParseConfig(raw)
	if err != nil {
		return err
	}
	cfgs, err := bench.Resolve(g, benchCfg)
	if err != nil {
		return err
	}
	var reference *bench.MistakeConfig
	if benchCfg.Mistakes != nil {
		resolved, err := benchCfg.Mistakes.Resolved(g)
		if err != nil {
			return err
		}
		reference = &resolved
	}

	runner := bench.Runner{Game: g, Config: benchCfg, Configurations: cfgs, Workers: cfg.Workers}
	total := len(runner.Jobs())
	_, _ = fmt.Fprintf(env.Stdout, "%s: %d configurations, %d games, %d workers\n", cfg.Game, len(cfgs), total, max(cfg.Workers, 1))
	start := env.Now()
	runner.Progress = func(done, total int) {
		if done == total || done%max(1, total/20) == 0 {
			_, _ = fmt.Fprintf(env.Stdout, "  %d/%d games, %s\n", done, total, env.Now().Sub(start).Round(time.Second))
		}
	}
	records, err := runner.Run(ctx)
	if err != nil {
		return err
	}

	commit, dirty := env.Git.State(ctx)
	res := bench.Result{
		SchemaVersion:   bench.SchemaVersion,
		Game:            cfg.Game,
		StartedAt:       start.UTC().Truncate(time.Second),
		Commit:          commit,
		Dirty:           dirty,
		GoVersion:       runtime.Version(),
		Seed:            benchCfg.Seed,
		Deals:           benchCfg.Deals,
		TableSize:       runner.TableSize(),
		Panel:           benchCfg.Panel,
		Settings:        runner.Settings(),
		Workers:         max(cfg.Workers, 1),
		DurationSeconds: env.Now().Sub(start).Round(time.Second).Seconds(),
		Model:           bench.Model{Bootstrap: benchCfg.Bootstrap},
		Configurations:  cfgs,
		Games:           records,
		MistakeConfig:   reference,
		Metrics:         g.Metrics,
	}
	if err := bench.Analyze(&res, g.Cooperative); err != nil {
		return err
	}
	path := resultPath(dir, cfg.Game, res.StartedAt, commit, dirty)
	if err := writeJSON(path, res); err != nil {
		return err
	}
	PrintSummary(env.Stdout, res)
	_, _ = fmt.Fprintln(env.Stdout, "wrote", path)
	return regenerate(env.Stdout, dir, strengthFile)
}

// resultPath names the results file of a run: <dir>/<game>/<date>-<sha>.json
// with -dirty for a dirty tree. A second run on the same day and commit gets
// a numbered name instead of replacing the first.
func resultPath(dir, game string, started time.Time, commit string, dirty bool) string {
	name := started.Format("2006-01-02") + "-" + shortSHA(commit)
	if dirty {
		name += "-dirty"
	}
	path := filepath.Join(dir, game, name+".json")
	for k := 2; fileExists(path); k++ {
		path = filepath.Join(dir, game, fmt.Sprintf("%s-%d.json", name, k))
	}
	return path
}

// Report regenerates the charts and README from the committed results.
func Report(ctx context.Context, cfg ReportConfig, env Env) error {
	dir, err := outDir(ctx, env.Git, cfg.Out)
	if err != nil {
		return err
	}
	return regenerate(env.Stdout, dir, strengthPath(ctx, env.Git, cfg.Out))
}

// Analyze recomputes the statistics of the results files at paths from
// their games, in place.
func Analyze(paths []string, env Env) error {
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
		_, _ = fmt.Fprintln(env.Stdout, "reanalyzed", p)
	}
	return nil
}

// regenerate rewrites the charts and README under dir and, when
// strengthFile is set, the measured strength file.
func regenerate(out io.Writer, dir, strengthFile string) error {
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
		_, _ = fmt.Fprintln(out, "regenerated", strengthFile)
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
	_, _ = fmt.Fprintln(out, "regenerated", filepath.Join(dir, "README.md"))
	return nil
}

// PrintSummary prints the ratings, cooperative records and mistake
// statistics of res to w.
func PrintSummary(w io.Writer, res bench.Result) {
	for _, r := range res.Ratings {
		_, _ = fmt.Fprintf(w, "  %-36s %7.0f  [%5.0f, %5.0f]  %d-%d-%d\n", r.Name, r.Rating, r.Low, r.High, r.Wins, r.Draws, r.Losses)
	}
	for _, c := range res.Cooperative {
		_, _ = fmt.Fprintf(w, "  %-36s success %5.1f%% [%5.1f, %5.1f]  score %.1f/%d\n", c.Name,
			100*c.SuccessRate, 100*c.SuccessLow, 100*c.SuccessHigh, c.MeanScore, c.MaxScore)
	}
	if len(res.Mistakes) > 0 {
		eval := 0.0
		for _, g := range res.Games {
			eval += g.EvalMS
		}
		_, _ = fmt.Fprintf(w, "  mistakes (reference evaluator time %.0f s, summed over workers):\n", eval/1000)
	}
	for _, m := range res.Mistakes {
		_, _ = fmt.Fprintf(w, "  %-36s n=%4d  agree %5.1f%%  mean %5.1f%%  p90 %5.1f%%\n", m.Name, m.Samples,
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
func outDir(ctx context.Context, git Git, dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}
	top, err := git.Toplevel(ctx)
	if err != nil {
		return "", errors.New("not in a git checkout: pass -out")
	}
	return filepath.Join(top, "benchmarks", "bots"), nil
}

// strengthPath returns where the measured strength file goes: the strength
// package of this checkout, or nowhere when the results come from another
// directory than the committed benchmarks.
func strengthPath(ctx context.Context, git Git, out string) string {
	top, err := git.Toplevel(ctx)
	if err != nil {
		return ""
	}
	return strengthFileFor(top, out)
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
