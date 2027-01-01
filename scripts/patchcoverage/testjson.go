package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

// containerSkipMarker starts the skip message of every test the
// shared/testutil container helpers skip (testutil.SkipMarker). The tool is
// a separate module outside go.work, so it keeps its own copy.
const containerSkipMarker = "testutil: container test skipped"

// testEvent is one line of `go test -json` (cmd/test2json).
type testEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
}

// skippedTest is a test that skipped because its container could not start.
type skippedTest struct {
	Package string
	Test    string
}

// followTestJSON reads `go test -json` output and writes to w what a plain
// `go test` would show: package results, build errors and the output of
// failing tests. Output of passing and skipped tests is dropped. It returns
// the tests the container helpers skipped, sorted.
func followTestJSON(r io.Reader, w io.Writer) ([]skippedTest, error) {
	type key struct{ pkg, test string }
	buffered := map[key][]string{}
	var skipped []skippedTest
	var werr error
	write := func(s string) {
		if werr == nil {
			_, werr = io.WriteString(w, s)
		}
	}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		var ev testEvent
		if err := json.Unmarshal(line, &ev); err != nil || ev.Action == "" {
			// Not an event (a vet or linker message): show it as is.
			write(string(line) + "\n")
			continue
		}
		k := key{ev.Package, ev.Test}
		switch {
		case ev.Action == "build-output":
			write(ev.Output)
		case ev.Test == "" && ev.Action == "fail":
			// A test that ends the binary (os.Exit, a timeout panic) gets no
			// event of its own: show what the package's unfinished tests logged.
			for bk, lines := range buffered {
				if bk.pkg == ev.Package {
					for _, s := range lines {
						write(s)
					}
					delete(buffered, bk)
				}
			}
		case ev.Test == "":
			// Package-level lines: "ok ... coverage", "FAIL", TestMain output.
			// The bare PASS and coverage lines repeat what "ok" says.
			if ev.Action == "output" && ev.Output != "PASS\n" && !strings.HasPrefix(ev.Output, "coverage: ") {
				write(ev.Output)
			}
		case ev.Action == "output":
			buffered[k] = append(buffered[k], ev.Output)
		case ev.Action == "fail":
			for _, s := range buffered[k] {
				write(s)
			}
			delete(buffered, k)
		case ev.Action == "skip":
			if strings.Contains(strings.Join(buffered[k], ""), containerSkipMarker) {
				skipped = append(skipped, skippedTest{Package: ev.Package, Test: ev.Test})
			}
			delete(buffered, k)
		case ev.Action == "pass":
			delete(buffered, k)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	// Tests the stream never ended (the run was cut short) in a stable order.
	for _, k := range sortedBufferKeys(buffered) {
		for _, s := range buffered[k] {
			write(s)
		}
	}
	sort.Slice(skipped, func(i, j int) bool {
		if skipped[i].Package != skipped[j].Package {
			return skipped[i].Package < skipped[j].Package
		}
		return skipped[i].Test < skipped[j].Test
	})
	return skipped, werr
}

func sortedBufferKeys[K comparable, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
	return keys
}

// lockedWriter serializes writes from go test's stderr copier and the JSON
// follower, which share one writer.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// reportSkipped lists the skipped container tests per package.
func reportSkipped(out *printer, skipped []skippedTest) {
	if len(skipped) == 0 {
		return
	}
	out.printf("\nContainer tests skipped (no Docker, or CONTAINERS=off): %d. Lines only they cover count as uncovered:\n", len(skipped))
	byPkg := map[string][]string{}
	for _, s := range skipped {
		byPkg[s.Package] = append(byPkg[s.Package], s.Test)
	}
	for _, pkg := range sortedKeys(byPkg) {
		out.printf("  %s: %s\n", pkg, strings.Join(byPkg[pkg], ", "))
	}
}

// containersEnv maps -containers to the shared/testutil TESTUTIL_DOCKER
// value passed to go test, overriding the CI default of require.
func containersEnv(mode string) (string, error) {
	switch mode {
	case "auto":
		return "TESTUTIL_DOCKER=auto", nil
	case "on":
		return "TESTUTIL_DOCKER=require", nil
	case "off":
		return "TESTUTIL_DOCKER=off", nil
	default:
		return "", fmt.Errorf("-containers must be auto, on or off, got %q", mode)
	}
}
