package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseHunkHeader(t *testing.T) {
	cases := []struct {
		in           string
		start, count int
	}{
		{"@@ -10,2 +12,3 @@ func x()", 12, 3},
		{"@@ -10 +12 @@", 12, 1},
		{"@@ -10,3 +9,0 @@", 9, 0},
		{"@@ -0,0 +1,25 @@", 1, 25},
	}
	for _, c := range cases {
		start, count, err := parseHunkHeader(c.in)
		if err != nil || start != c.start || count != c.count {
			t.Errorf("parseHunkHeader(%q) = %d, %d, %v; want %d, %d", c.in, start, count, err, c.start, c.count)
		}
	}
	if _, _, err := parseHunkHeader("@@ garbage"); err == nil {
		t.Error("malformed header: want an error")
	}
}

func TestParseDiff(t *testing.T) {
	diff := `diff --git a/shared/a.go b/shared/a.go
index 1111111..2222222 100644
--- a/shared/a.go
+++ b/shared/a.go
@@ -3,0 +4,3 @@ package a
+func New() {}
+var x = 1
+++ an added line that starts with "++"
@@ -20 +22 @@ func old()
-	return 1
+	return 2
@@ -30,4 +33,0 @@ func gone()
diff --git a/shared/old.go b/shared/renamed.go
similarity index 90%
rename from shared/old.go
rename to shared/renamed.go
--- a/shared/old.go
+++ b/shared/renamed.go
@@ -7 +7 @@
-a
+b
diff --git a/shared/deleted.go b/shared/deleted.go
deleted file mode 100644
--- a/shared/deleted.go
+++ /dev/null
@@ -1,3 +0,0 @@
-package x
diff --git a/shared/new.go b/shared/new.go
new file mode 100644
--- /dev/null
+++ b/shared/new.go
@@ -0,0 +1,3 @@
+package x
+
+func y() {}
diff --git "a/shared/t\tab.go" "b/shared/t\tab.go"
--- "a/shared/t\tab.go"
+++ "b/shared/t\tab.go"
@@ -2 +2 @@
-a
+b
`
	got, err := parseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{
		"shared/a.go":       {4, 5, 6, 22},
		"shared/t\tab.go":   {2},
		"shared/renamed.go": {7},
		"shared/new.go":     {1, 2, 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseDiff = %v, want %v", got, want)
	}
}

func TestParseIgnore(t *testing.T) {
	yml := `coverage:
  status:
    patch:
      default:
        target: auto

ignore:
  - "**/*.pb.go"
  # a comment line inside the list
  - 'shared/schemas/'
  - services/*/cmd/server/main.go # trailing comment
  - "a#b"

flags:
  shared:
    paths: [shared/]
`
	got, err := parseIgnore(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"**/*.pb.go", "shared/schemas/", "services/*/cmd/server/main.go", "a#b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseIgnore = %q, want %q", got, want)
	}

	flow, err := parseIgnore(strings.NewReader("ignore: [\"x/\", '**/*_test.go']\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(flow, []string{"x/", "**/*_test.go"}) {
		t.Errorf("flow ignore = %q", flow)
	}
}

func TestIgnoreMatcher(t *testing.T) {
	m, err := newIgnoreMatcher([]string{
		"**/*.pb.go",
		"**/*_test.go",
		"shared/schemas/",
		"services/*/cmd/server/main.go",
		"**/testutil/**",
		"**/*test/**",
		"./docs/**",
		`^regex/.*\.go$`,
		"plain/prefix",
		`other/.*\.gen\.go$`,
		"gen/**/[ab]?.go",
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"shared/proto/game/v1/game.pb.go": "**/*.pb.go",
		// `**/` is plain `.*/`, so it needs a folder, as in Codecov.
		"root.pb.go":        "",
		"plain/prefix/a.go": "plain/prefix",
		"plain/prefixed.go": "plain/prefix",
		"other/x/y.gen.go":  `other/.*\.gen\.go$`,
		"gen/x/a1.go":       "gen/**/[ab]?.go",
		"gen/x/c1.go":       "",
		"services/game-server/internal/x/x_test.go":       "**/*_test.go",
		"shared/schemas/schemas.go":                       "shared/schemas/",
		"shared/schemas/defs/deep.go":                     "shared/schemas/",
		"services/auth-service/cmd/server/main.go":        "services/*/cmd/server/main.go",
		"shared/testutil/pgtest.go":                       "**/testutil/**",
		"services/auth-service/internal/openbaotest/f.go": "**/*test/**",
		"docs/x.go":  "./docs/**",
		"regex/a.go": `^regex/.*\.go$`,
		"services/auth-service/cmd/server/readiness.go":     "",
		"services/auth-service/cmd/bot/server/main.go":      "",
		"services/game-server/internal/domain/runtime/r.go": "",
		"shared/schemasx/a.go":                              "",
		"shared/testutilx/a.go":                             "",
		"services/x/internal/tests.go":                      "",
	}
	for path, want := range cases {
		if got := m.match(path); got != want {
			t.Errorf("match(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestIgnoreMatcherRefusesNegation(t *testing.T) {
	if _, err := newIgnoreMatcher([]string{"!keep/**"}); err == nil {
		t.Error("negated pattern: want an error")
	}
}

// The repo's own codecov.yml must stay parseable by this tool.
func TestRepoCodecovYAML(t *testing.T) {
	f, err := os.Open("../../codecov.yml")
	if err != nil {
		t.Skip("codecov.yml not found:", err)
	}
	defer func() { _ = f.Close() }()
	patterns, err := parseIgnore(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(patterns) == 0 {
		t.Fatal("codecov.yml: no ignore patterns parsed")
	}
	if _, err := newIgnoreMatcher(patterns); err != nil {
		t.Fatal(err)
	}
}

func TestParseProfileLineMapping(t *testing.T) {
	modules := []module{
		{Path: "github.com/recess/shared", Dir: "shared"},
		{Path: "github.com/recess/game-server", Dir: "services/game-server"},
		{Path: "github.com/recess/game-server/sub", Dir: "services/sub"},
	}
	profile := `mode: set
github.com/recess/shared/a/a.go:3.20,5.2 1 1
github.com/recess/shared/a/a.go:7.20,9.16 2 0
github.com/recess/shared/a/a.go:11.2,11.10 1 1
github.com/recess/shared/a/a.go:11.10,11.30 1 0
github.com/recess/game-server/x/x.go:1.1,1.5 1 1
github.com/recess/game-server/sub/y.go:2.1,2.5 1 0
github.com/other/mod/z.go:1.1,1.5 1 1
`
	cov := coverage{}
	if err := parseProfile(strings.NewReader(profile), modules, cov); err != nil {
		t.Fatal(err)
	}
	want := coverage{
		// 3.20,5.2 ends at column 2 (a closing brace): line 5 is left out.
		// 7.20,9.16 ends past column 2: line 9 counts.
		// Line 11 has a covered and an uncovered block: partial.
		"shared/a/a.go":               {3: lineHit, 4: lineHit, 7: lineMiss, 8: lineMiss, 9: lineMiss, 11: linePartial},
		"services/game-server/x/x.go": {1: lineHit},
		"services/sub/y.go":           {2: lineMiss},
	}
	if !reflect.DeepEqual(cov, want) {
		t.Errorf("coverage = %v, want %v", cov, want)
	}

	// The same block twice (-coverpkg) keeps its highest count, as Codecov
	// does, instead of turning its lines partial.
	dup := coverage{}
	twice := "github.com/recess/shared/b/b.go:7.20,9.16 2 0\ngithub.com/recess/shared/b/b.go:7.20,9.16 2 3\n"
	if err := parseProfile(strings.NewReader(twice), modules, dup); err != nil {
		t.Fatal(err)
	}
	if got := dup["shared/b/b.go"]; !reflect.DeepEqual(got, map[int]lineState{7: lineHit, 8: lineHit, 9: lineHit}) {
		t.Errorf("duplicate block lines = %v, want all hit", got)
	}

	if err := parseProfile(strings.NewReader("github.com/x/a.go:1.1 1\n"), modules, cov); err == nil {
		t.Error("malformed line: want an error")
	}
}

func TestPatchCoverage(t *testing.T) {
	cov := coverage{
		"a.go": {3: lineHit, 4: lineMiss, 5: lineMiss, 6: linePartial, 9: lineMiss},
		"b.go": {1: lineHit},
	}
	changed := map[string][]int{
		"a.go": {2, 3, 4, 5, 6, 9}, // line 2 is not coverable
		"b.go": {10},               // nothing coverable
		"c.go": {1},                // no profile
	}
	got := patchCoverage(changed, cov)
	want := []fileResult{{File: "a.go", Hits: 1, Misses: []int{4, 5, 9}, Partials: []int{6}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("patchCoverage = %+v, want %+v", got, want)
	}
	if r := ranges(got[0].Misses); r != "4-5, 9" {
		t.Errorf("ranges = %q", r)
	}
}

func TestPercent(t *testing.T) {
	cases := []struct {
		hits, total int
		want        float64
	}{
		{0, 0, 100},
		{2, 3, 66.66}, // rounds down like codecov.yml
		{1, 1, 100},
		{0, 4, 0},
	}
	for _, c := range cases {
		if got := percent(c.hits, c.total); got != c.want {
			t.Errorf("percent(%d, %d) = %v, want %v", c.hits, c.total, got, c.want)
		}
	}
}

func TestGithubSlug(t *testing.T) {
	cases := map[string]string{
		"git@github.com:owner/repo.git":     "owner/repo",
		"https://github.com/owner/repo":     "owner/repo",
		"https://github.com/owner/repo.git": "owner/repo",
		"https://gitlab.com/owner/repo.git": "",
	}
	for in, want := range cases {
		if got := githubSlug(in); got != want {
			t.Errorf("githubSlug(%q) = %q, want %q", in, got, want)
		}
	}
}
