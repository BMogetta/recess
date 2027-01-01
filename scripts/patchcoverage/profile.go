package main

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// lineState is the coverage of one source line, as Codecov reports it.
type lineState int

const (
	lineHit lineState = iota + 1
	lineMiss
	// linePartial is a line that one block covers and another does not
	// (an `if x { y }` on one line). Codecov counts it against the patch.
	linePartial
)

// module maps a Go module path to its directory relative to the repo root.
type module struct {
	Path string
	Dir  string
}

// coverage holds the state of every line a profile covers, keyed by
// repo-relative file path.
type coverage map[string]map[int]lineState

// parseProfile reads Go cover profiles (`mode:` header, then
// `import/path/file.go:startLine.startCol,endLine.endCol numStmts count`)
// and maps each block to repo-relative paths through modules. It follows
// Codecov's Go parser: a block marks its start line, every middle line and
// its end line unless the block ends at column 1 or 2 (a closing brace alone
// on its line); the statement count is not read. Go blocks never share
// columns, so a line marked by both a covered and an uncovered block is
// partial. Several profiles may be concatenated.
func parseProfile(r io.Reader, modules []module, cov coverage) error {
	// The same block can appear more than once (-coverpkg, one package
	// tested by several binaries); Codecov keeps its highest count.
	type key struct {
		file                                 string
		startLine, startCol, endLine, endCol int
	}
	blocks := map[key]block{}
	var order []key
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		b, err := parseBlock(line)
		if err != nil {
			return err
		}
		k := key{b.file, b.startLine, b.startCol, b.endLine, b.endCol}
		prev, seen := blocks[k]
		if !seen {
			order = append(order, k)
		}
		if !seen || b.count > prev.count {
			blocks[k] = b
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read cover profile: %w", err)
	}
	for _, k := range order {
		addBlock(blocks[k], modules, cov)
	}
	return nil
}

func addBlock(b block, modules []module, cov coverage) {
	file, ok := repoPath(b.file, modules)
	if !ok {
		return
	}
	state := lineMiss
	if b.count > 0 {
		state = lineHit
	}
	lines := cov[file]
	if lines == nil {
		lines = map[int]lineState{}
		cov[file] = lines
	}
	last := b.endLine
	if b.endLine > b.startLine && b.endCol <= 2 {
		last--
	}
	for n := b.startLine; n <= last; n++ {
		switch prev := lines[n]; {
		case prev == 0:
			lines[n] = state
		case prev != state:
			lines[n] = linePartial
		}
	}
}

type block struct {
	file                string
	startLine, startCol int
	endLine, endCol     int
	count               int
}

func parseBlock(line string) (block, error) {
	bad := func() (block, error) { return block{}, fmt.Errorf("malformed profile line %q", line) }
	colon := strings.LastIndex(line, ":")
	if colon < 0 {
		return bad()
	}
	fields := strings.Fields(line[colon+1:])
	if len(fields) != 3 {
		return bad()
	}
	start, end, ok := strings.Cut(fields[0], ",")
	if !ok {
		return bad()
	}
	var b block
	var err error
	b.file = line[:colon]
	if b.startLine, b.startCol, err = linePos(start); err != nil {
		return bad()
	}
	if b.endLine, b.endCol, err = linePos(end); err != nil {
		return bad()
	}
	if b.count, err = strconv.Atoi(fields[2]); err != nil {
		return bad()
	}
	return b, nil
}

// linePos parses "line.col".
func linePos(pos string) (line, col int, err error) {
	l, c, ok := strings.Cut(pos, ".")
	if !ok {
		return 0, 0, fmt.Errorf("malformed position %q", pos)
	}
	if line, err = strconv.Atoi(l); err != nil {
		return 0, 0, err
	}
	if col, err = strconv.Atoi(c); err != nil {
		return 0, 0, err
	}
	return line, col, nil
}

// repoPath turns a profile's import-path file name into a repo-relative
// path using the module whose path is the longest prefix.
func repoPath(importFile string, modules []module) (string, bool) {
	best := -1
	for i, m := range modules {
		if strings.HasPrefix(importFile, m.Path+"/") && (best < 0 || len(m.Path) > len(modules[best].Path)) {
			best = i
		}
	}
	if best < 0 {
		return "", false
	}
	rel := strings.TrimPrefix(importFile, modules[best].Path+"/")
	if modules[best].Dir == "" || modules[best].Dir == "." {
		return rel, true
	}
	return modules[best].Dir + "/" + rel, true
}

// fileResult is the patch coverage of one file.
type fileResult struct {
	File     string
	Hits     int
	Misses   []int
	Partials []int
}

func (f fileResult) total() int { return f.Hits + len(f.Misses) + len(f.Partials) }

// patchCoverage intersects the changed lines of each file with its coverage.
// Changed lines no block spans (comments, declarations, blank lines) are not
// coverable and do not count, as in Codecov. Files are sorted by path.
func patchCoverage(changed map[string][]int, cov coverage) []fileResult {
	var out []fileResult
	for file, lines := range changed {
		states := cov[file]
		r := fileResult{File: file}
		for _, n := range lines {
			switch states[n] {
			case lineHit:
				r.Hits++
			case lineMiss:
				r.Misses = append(r.Misses, n)
			case linePartial:
				r.Partials = append(r.Partials, n)
			}
		}
		if r.total() > 0 {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

// percent returns hits/total as a percentage truncated to two decimals
// (codecov.yml: precision 2, round down). No coverable lines is 100%.
func percent(hits, total int) float64 {
	if total == 0 {
		return 100
	}
	return float64(hits*10000/total) / 100
}

// ranges compresses sorted line numbers into "12-14, 20".
func ranges(lines []int) string {
	var parts []string
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(lines[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", lines[i], lines[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
