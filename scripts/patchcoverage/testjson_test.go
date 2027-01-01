package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFollowTestJSON(t *testing.T) {
	stream := `{"Action":"start","Package":"example.com/m/api"}
{"Action":"run","Package":"example.com/m/api","Test":"TestUnit"}
{"Action":"output","Package":"example.com/m/api","Test":"TestUnit","Output":"=== RUN   TestUnit\n"}
{"Action":"output","Package":"example.com/m/api","Test":"TestUnit","Output":"--- PASS: TestUnit (0.00s)\n"}
{"Action":"pass","Package":"example.com/m/api","Test":"TestUnit"}
{"Action":"run","Package":"example.com/m/api","Test":"TestStore"}
{"Action":"output","Package":"example.com/m/api","Test":"TestStore","Output":"    store_test.go:12: testutil: container test skipped: Docker is not available (no socket)\n"}
{"Action":"skip","Package":"example.com/m/api","Test":"TestStore"}
{"Action":"run","Package":"example.com/m/api","Test":"TestLong"}
{"Action":"output","Package":"example.com/m/api","Test":"TestLong","Output":"    long_test.go:5: slow\n"}
{"Action":"skip","Package":"example.com/m/api","Test":"TestLong"}
{"Action":"run","Package":"example.com/m/api","Test":"TestBroken"}
{"Action":"output","Package":"example.com/m/api","Test":"TestBroken","Output":"    broken_test.go:9: got 1, want 2\n"}
{"Action":"fail","Package":"example.com/m/api","Test":"TestBroken"}
{"Action":"output","Package":"example.com/m/api","Output":"FAIL\n"}
{"Action":"fail","Package":"example.com/m/api"}
{"Action":"run","Package":"example.com/m/exit","Test":"TestExit"}
{"Action":"output","Package":"example.com/m/exit","Test":"TestExit","Output":"    exit_test.go:4: about to exit\n"}
{"Action":"output","Package":"example.com/m/exit","Output":"FAIL\texample.com/m/exit\t0.1s\n"}
{"Action":"fail","Package":"example.com/m/exit"}
{"Action":"output","Package":"example.com/m/ok","Output":"PASS\n"}
{"Action":"output","Package":"example.com/m/ok","Output":"coverage: 50.0% of statements\n"}
{"Action":"output","Package":"example.com/m/ok","Output":"ok  \texample.com/m/ok\t0.1s\tcoverage: 50.0% of statements\n"}
{"Action":"pass","Package":"example.com/m/ok"}
{"Action":"run","Package":"example.com/m/cut","Test":"TestCut"}
{"Action":"output","Package":"example.com/m/cut","Test":"TestCut","Output":"    cut_test.go:2: still running\n"}
{"ImportPath":"example.com/m/bad","Action":"build-output","Output":"bad/x.go:3:1: syntax error\n"}
{"ImportPath":"example.com/m/bad","Action":"build-fail"}
# a line that is not an event
`
	var w bytes.Buffer
	skipped, err := followTestJSON(strings.NewReader(stream), &w)
	if err != nil {
		t.Fatal(err)
	}
	want := []skippedTest{{Package: "example.com/m/api", Test: "TestStore"}}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v, want %+v (a skip without the marker does not count)", skipped, want)
	}
	shown := w.String()
	for _, s := range []string{
		"got 1, want 2", "FAIL\n", "syntax error", "a line that is not an event",
		"about to exit", "ok  \texample.com/m/ok", "still running",
	} {
		if !strings.Contains(shown, s) {
			t.Errorf("output lacks %q:\n%s", s, shown)
		}
	}
	for _, s := range []string{"--- PASS: TestUnit", "container test skipped", "slow", "PASS\n", "\ncoverage: "} {
		if strings.Contains(shown, s) {
			t.Errorf("output shows %q of a passing or skipped test:\n%s", s, shown)
		}
	}
}

func TestReportSkipped(t *testing.T) {
	var w bytes.Buffer
	reportSkipped(&printer{w: &w}, []skippedTest{
		{Package: "m/a", Test: "TestX"}, {Package: "m/a", Test: "TestY"}, {Package: "m/b", Test: "TestZ"},
	})
	got := w.String()
	for _, s := range []string{"skipped (no Docker, or CONTAINERS=off): 3", "  m/a: TestX, TestY\n", "  m/b: TestZ\n"} {
		if !strings.Contains(got, s) {
			t.Errorf("report lacks %q:\n%s", s, got)
		}
	}
	w.Reset()
	reportSkipped(&printer{w: &w}, nil)
	if w.Len() != 0 {
		t.Errorf("no skips: want no output, got %q", w.String())
	}
}

func TestContainersEnv(t *testing.T) {
	for mode, want := range map[string]string{
		"auto": "TESTUTIL_DOCKER=auto", "on": "TESTUTIL_DOCKER=require", "off": "TESTUTIL_DOCKER=off",
	} {
		if got, err := containersEnv(mode); err != nil || got != want {
			t.Errorf("containersEnv(%q) = %q, %v; want %q", mode, got, err, want)
		}
	}
	if _, err := containersEnv("maybe"); err == nil {
		t.Error("unknown mode: want an error")
	}
}

// TestGoTestMixedPackage runs go test on a package with a unit test and a
// test that skips the way the shared/testutil container helpers do without
// Docker: the unit test's coverage must count and the skip must be listed.
func TestGoTestMixedPackage(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/mixed\n\ngo 1.22\n",
		"calc.go": `package mixed

func Add(a, b int) int {
	return a + b
}

func Store() int {
	return 42
}
`,
		"calc_test.go": `package mixed

import (
	"os"
	"testing"
)

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("Add")
	}
}

func TestStore(t *testing.T) {
	if os.Getenv("TESTUTIL_DOCKER") != "require" {
		t.Skip("testutil: container test skipped: TESTUTIL_DOCKER=off")
	}
	if Store() != 42 {
		t.Fatal("Store")
	}
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env, err := containersEnv("off")
	if err != nil {
		t.Fatal(err)
	}
	prof := filepath.Join(dir, "cover.out")
	args := append(testArgs(options{parallel: 1}, prof), "./...")
	var out bytes.Buffer
	skipped, err := goTest(context.Background(), dir, env, &out, args...)
	if err != nil {
		t.Fatalf("go test: %v\n%s", err, out.String())
	}
	if want := []skippedTest{{Package: "example.com/mixed", Test: "TestStore"}}; !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v, want %+v", skipped, want)
	}

	f, err := os.Open(prof) //nolint:gosec // G304: the profile this test wrote to its temp dir
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cov := coverage{}
	if err := parseProfile(f, []module{{Path: "example.com/mixed", Dir: "mixed"}}, cov); err != nil {
		t.Fatal(err)
	}
	got := patchCoverage(map[string][]int{"mixed/calc.go": {3, 4, 5, 7, 8, 9}}, cov)
	want := []fileResult{{File: "mixed/calc.go", Hits: 1, Misses: []int{8}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("patch coverage = %+v, want %+v (Add covered by the unit test, Store only by the skipped one)", got, want)
	}
}
