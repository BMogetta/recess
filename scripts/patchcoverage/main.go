// Command patchcoverage estimates the `codecov/patch` result of the current
// branch before it is pushed: it tests the Go packages the branch changes
// relative to the merge base with origin/main, maps their cover profiles to
// the added and changed lines, drops the paths codecov.yml ignores and fails
// below the target. Run it through `make patch-coverage` (docs/testing.md).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// fallbackTarget is used when Codecov cannot be reached and no target
	// was given: the top of codecov.yml's `range`.
	fallbackTarget = 80.0
	// autoThreshold mirrors `threshold: 1%` of the patch status.
	autoThreshold    = 1.0
	testcontainersGo = "github.com/testcontainers/testcontainers-go"
)

type options struct {
	base       string
	target     string
	containers string
	parallel   int
	testFlags  string
	race       bool
}

func main() {
	var o options
	flag.StringVar(&o.base, "base", "origin/main", "branch the patch is compared with (through its merge base with HEAD)")
	flag.StringVar(&o.target, "target", "", "minimum patch coverage in percent; empty means Codecov's coverage of the base minus 1%")
	flag.StringVar(&o.containers, "containers", "auto", "run packages whose tests need Docker: auto, on or off")
	flag.IntVar(&o.parallel, "p", 2, "packages go test runs in parallel")
	flag.StringVar(&o.testFlags, "gotestflags", "", "extra go test flags, space separated")
	flag.BoolVar(&o.race, "race", true, "run go test with -race, as CI does (files behind a race build tag count only then)")
	flag.Parse()
	code, err := run(context.Background(), o, os.Stdout, os.Stderr)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "patch-coverage:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

func run(ctx context.Context, o options, stdout, stderr io.Writer) (int, error) {
	if o.containers != "auto" && o.containers != "on" && o.containers != "off" {
		return 0, fmt.Errorf("-containers must be auto, on or off, got %q", o.containers)
	}
	root, err := output(ctx, "", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	root = strings.TrimSpace(root)
	mergeBase, err := output(ctx, root, "git", "merge-base", o.base, "HEAD")
	if err != nil {
		return 0, fmt.Errorf("merge base with %s (run `git fetch origin main` first?): %w", o.base, err)
	}
	mergeBase = strings.TrimSpace(mergeBase)
	out := &printer{w: stdout}

	changed, err := changedLines(ctx, root, mergeBase)
	if err != nil {
		return 0, err
	}
	ignore, err := loadIgnore(filepath.Join(root, "codecov.yml"))
	if err != nil {
		return 0, err
	}
	modules, err := workspaceModules(ctx, root)
	if err != nil {
		return 0, err
	}

	out.printf("Patch coverage of HEAD and the working tree against %s (merge base %.10s)\n", o.base, mergeBase)
	ignored := map[string]string{}
	var outside []string
	pkgDirs := map[string]bool{}
	for file := range changed {
		if pattern := ignore.match(file); pattern != "" {
			ignored[file] = pattern
			delete(changed, file)
			continue
		}
		if moduleOf(file, modules) == nil {
			outside = append(outside, file)
			delete(changed, file)
			continue
		}
		pkgDirs["./"+filepath.ToSlash(filepath.Dir(file))] = true
	}
	for _, f := range sortedKeys(ignored) {
		out.printf("  ignored by codecov.yml (%s): %s\n", ignored[f], f)
	}
	sort.Strings(outside)
	for _, f := range outside {
		out.printf("  not in a go.work module (CI uploads no coverage for it): %s\n", f)
	}
	if len(pkgDirs) == 0 {
		out.println("No changed Go lines that Codecov counts: nothing to check.")
		return 0, out.err
	}

	target, targetNote, err := resolveTarget(ctx, o.target, root, mergeBase)
	if err != nil {
		return 0, err
	}

	pkgs := sortedKeys(pkgDirs)
	runPkgs, skipped, err := splitContainerPackages(ctx, root, pkgs, o.containers, out)
	if err != nil {
		return 0, err
	}

	tmp, err := os.MkdirTemp("", "patchcoverage-")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	testsFailed := false
	var profiles []string
	if len(runPkgs) > 0 {
		prof := filepath.Join(tmp, "run.out")
		args := append(testArgs(o, prof), runPkgs...)
		if err := goCmd(ctx, root, stderr, args...); err != nil {
			testsFailed = true
		}
		profiles = append(profiles, prof)
	}
	if len(skipped) > 0 {
		// Compile only: the profile lists every block with a zero count, so
		// the skipped packages' changed lines count as uncovered.
		prof := filepath.Join(tmp, "skipped.out")
		args := append(append(testArgs(o, prof), "-run", "^$"), skipped...)
		if err := goCmd(ctx, root, stderr, args...); err != nil {
			testsFailed = true
		}
		profiles = append(profiles, prof)
	}

	cov := coverage{}
	for _, p := range profiles {
		f, err := os.Open(p) //nolint:gosec // G304: a profile this run wrote to its own temp dir
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		err = parseProfile(f, modules, cov)
		_ = f.Close()
		if err != nil {
			return 0, err
		}
	}

	results := patchCoverage(changed, cov)
	pass := report(out, results, target, targetNote, len(skipped) > 0)
	if testsFailed {
		out.println("FAIL: go test failed (output above); coverage of failing packages may be incomplete.")
	}
	if out.err != nil {
		return 0, out.err
	}
	if testsFailed || !pass {
		return 1, nil
	}
	return 0, nil
}

// printer writes the report and keeps the first write error, checked once
// at the end instead of after every line.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, a ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, a...)
	}
}

func (p *printer) println(a ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintln(p.w, a...)
	}
}

func testArgs(o options, profile string) []string {
	args := []string{"test", "-p", strconv.Itoa(o.parallel), "-count=1", "-coverprofile=" + profile}
	if o.race {
		args = append(args, "-race")
	}
	return append(args, strings.Fields(o.testFlags)...)
}

// report prints per-file patch coverage and returns whether the total meets
// the target.
func report(out *printer, results []fileResult, target float64, targetNote string, lowerBound bool) bool {
	hits, total := 0, 0
	out.println()
	for _, r := range results {
		hits += r.Hits
		total += r.total()
		out.printf("%7.2f%%  %3d/%-3d  %s\n", percent(r.Hits, r.total()), r.Hits, r.total(), r.File)
		if len(r.Misses) > 0 {
			out.printf("          uncovered: %s\n", ranges(r.Misses))
		}
		if len(r.Partials) > 0 {
			out.printf("          partial:   %s\n", ranges(r.Partials))
		}
	}
	got := percent(hits, total)
	if total == 0 {
		out.println("No coverable changed lines.")
	}
	bound := ""
	if lowerBound {
		bound = " (lower bound: container packages were not run)"
	}
	verdict := "PASS"
	pass := got >= target
	if !pass {
		verdict = "FAIL"
	}
	out.printf("\nPatch coverage %.2f%% (%d/%d lines)%s\nTarget         %.2f%% (%s)\n%s\n", got, hits, total, bound, target, targetNote, verdict)
	return pass
}

// changedLines returns the lines HEAD and the working tree add or change
// relative to base, plus every line of untracked Go files.
func changedLines(ctx context.Context, root, base string) (map[string][]int, error) {
	diff, err := output(ctx, root, "git", "-c", "core.quotePath=false", "diff", "-U0", "--no-color", "--no-ext-diff", "-M",
		"--src-prefix=a/", "--dst-prefix=b/", base, "--", "*.go")
	if err != nil {
		return nil, err
	}
	changed, err := parseDiff(strings.NewReader(diff))
	if err != nil {
		return nil, err
	}
	untracked, err := output(ctx, root, "git", "-c", "core.quotePath=false", "ls-files", "-z", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	for f := range strings.SplitSeq(untracked, "\x00") {
		if f == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, f)) //nolint:gosec // G304: an untracked file git listed inside the repo
		if err != nil {
			return nil, err
		}
		n := bytes.Count(data, []byte("\n"))
		if len(data) > 0 && data[len(data)-1] != '\n' {
			n++
		}
		for i := 1; i <= n; i++ {
			changed[f] = append(changed[f], i)
		}
	}
	for f := range changed {
		if !strings.HasSuffix(f, ".go") {
			delete(changed, f)
		}
	}
	return changed, nil
}

func loadIgnore(path string) (*ignoreMatcher, error) {
	f, err := os.Open(path) //nolint:gosec // G304: codecov.yml at the repo root
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	patterns, err := parseIgnore(f)
	if err != nil {
		return nil, err
	}
	return newIgnoreMatcher(patterns)
}

// workspaceModules lists the go.work modules with repo-relative directories.
func workspaceModules(ctx context.Context, root string) ([]module, error) {
	out, err := output(ctx, root, "go", "list", "-m", "-f", "{{.Path}}\t{{.Dir}}")
	if err != nil {
		return nil, err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var mods []module
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		path, dir, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		rel, err := filepath.Rel(realRoot, dir)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		mods = append(mods, module{Path: path, Dir: filepath.ToSlash(rel)})
	}
	return mods, nil
}

func moduleOf(file string, modules []module) *module {
	var best *module
	for i := range modules {
		m := &modules[i]
		if (m.Dir == "." || strings.HasPrefix(file, m.Dir+"/")) && (best == nil || len(m.Dir) > len(best.Dir)) {
			best = m
		}
	}
	return best
}

// splitContainerPackages returns the packages to test and, when Docker is
// not available (or -containers=off), the ones left out because their tests
// depend on testcontainers.
func splitContainerPackages(ctx context.Context, root string, pkgs []string, mode string, out *printer) (run, skipped []string, err error) {
	if mode == "on" || (mode == "auto" && dockerAvailable(ctx)) {
		return pkgs, nil, nil
	}
	importOf, err := importPaths(ctx, root, pkgs)
	if err != nil {
		return nil, nil, err
	}
	wanted := map[string]bool{}
	for _, ip := range importOf {
		wanted[ip] = true
	}
	// With -test, each package's test variant ("pkg [pkg.test]") lists the
	// dependencies of its tests.
	listing, err := output(ctx, root, "go", append([]string{"list", "-test", "-f", "{{.ImportPath}}\t{{join .Deps \" \"}}"}, pkgs...)...)
	if err != nil {
		return nil, nil, err
	}
	needsDocker := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(listing), "\n") {
		ip, deps, _ := strings.Cut(line, "\t")
		name, variant, _ := strings.Cut(ip, " ")
		name = strings.TrimSuffix(name, "_test")
		if !wanted[name] || variant == "" {
			continue
		}
		for d := range strings.FieldsSeq(deps) {
			if d == testcontainersGo || strings.HasPrefix(d, testcontainersGo+"/") {
				needsDocker[name] = true
				break
			}
		}
	}
	for _, p := range pkgs {
		if needsDocker[importOf[p]] {
			skipped = append(skipped, p)
		} else {
			run = append(run, p)
		}
	}
	if len(skipped) > 0 {
		out.println("Container tests are off (no Docker, or -containers=off): these packages need testcontainers, so their tests are not run and their changed lines count as uncovered:")
		for _, p := range skipped {
			out.println("  " + p)
		}
	}
	return run, skipped, nil
}

func importPaths(ctx context.Context, root string, pkgs []string) (map[string]string, error) {
	m := map[string]string{}
	for _, p := range pkgs {
		out, err := output(ctx, root, "go", "list", "-f", "{{.ImportPath}}", p)
		if err != nil {
			return nil, err
		}
		m[p] = strings.TrimSpace(out)
	}
	return m, nil
}

func dockerAvailable(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "docker", "info").Run() == nil
}

// resolveTarget returns the target from -target, or Codecov's coverage of
// the merge base (falling back to the default branch's latest) minus the
// patch threshold, which is what `target: auto, threshold: 1%` compares with.
func resolveTarget(ctx context.Context, flagValue, root, mergeBase string) (float64, string, error) {
	if flagValue != "" {
		t, err := strconv.ParseFloat(strings.TrimSuffix(flagValue, "%"), 64)
		if err != nil {
			return 0, "", fmt.Errorf("TARGET %q is not a number", flagValue)
		}
		return t, "TARGET", nil
	}
	remote, err := output(ctx, root, "git", "remote", "get-url", "origin")
	if err != nil {
		return fallbackTarget, "origin has no URL; fallback", nil
	}
	slug := githubSlug(strings.TrimSpace(remote))
	if slug == "" {
		return fallbackTarget, "origin is not on GitHub; fallback", nil
	}
	api := "https://api.codecov.io/api/v2/github/" + strings.Replace(slug, "/", "/repos/", 1)
	if c, err := codecovCoverage(ctx, api+"/commits/"+mergeBase+"/"); err == nil {
		return c - autoThreshold, fmt.Sprintf("Codecov coverage of the merge base %.2f%% minus %.0f%%", c, autoThreshold), nil
	}
	if c, err := codecovCoverage(ctx, api+"/"); err == nil {
		return c - autoThreshold, fmt.Sprintf("Codecov coverage of the default branch %.2f%% minus %.0f%%", c, autoThreshold), nil
	}
	return fallbackTarget, "Codecov API unreachable; fallback, set TARGET= to override", nil
}

var githubRemote = regexp.MustCompile(`github\.com[:/]([^/]+/[^/]+?)(?:\.git)?/?$`)

// githubSlug returns "owner/repo" from a GitHub remote URL.
func githubSlug(remote string) string {
	m := githubRemote.FindStringSubmatch(remote)
	if m == nil {
		return ""
	}
	return m[1]
}

func codecovCoverage(ctx context.Context, url string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("codecov API: %s", resp.Status)
	}
	var body struct {
		Totals *struct {
			Coverage *float64 `json:"coverage"`
		} `json:"totals"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, err
	}
	if body.Totals == nil || body.Totals.Coverage == nil {
		return 0, errors.New("codecov API: no coverage in totals")
	}
	return *body.Totals.Coverage, nil
}

// childEnv drops GOWORK so the go commands this tool runs use the repo's
// go.work, even though the tool itself runs with GOWORK=off.
func childEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GOWORK=") {
			env = append(env, e)
		}
	}
	return env
}

func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: git and go with arguments this tool builds
	cmd.Dir = dir
	cmd.Env = childEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func goCmd(ctx context.Context, dir string, w io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // G204: go test with arguments this tool builds
	cmd.Dir = dir
	cmd.Env = childEnv()
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
