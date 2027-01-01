package schemas_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/recess/shared/schemas"
)

// TestEveryResponseSchemaIsCheckedAgainstAHandler fails when a response
// schema is not named in any testutil.CheckResponseSchema call in a service
// test, so a new endpoint schema cannot ship without a test that validates
// its real handler's output. The schema must be the call's literal second
// argument for this test to see it.
func TestEveryResponseSchemaIsCheckedAgainstAHandler(t *testing.T) {
	want := map[string]bool{}
	err := fs.WalkDir(schemas.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(p, "/") {
			return err
		}
		if name, ok := strings.CutSuffix(p, ".response.json"); ok {
			want[name+".response"] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		t.Fatal("no response schemas found")
	}

	checked := responseSchemaChecks(t)
	for name := range want {
		if _, ok := knownMismatches[name]; ok {
			if len(checked[name]) > 0 {
				t.Errorf("%s is checked in %v; remove it from knownMismatches", name, checked[name])
			}
			continue
		}
		if len(checked[name]) == 0 {
			t.Errorf("%s has no service test that validates a handler response with testutil.CheckResponseSchema", name)
		}
	}
	for name, files := range checked {
		if !want[name] {
			t.Errorf("%v: CheckResponseSchema names %q, which is no response schema", files, name)
		}
	}
}

// knownMismatches are response schemas the real handler does not follow and
// the frontend does not use, with the reason. Fixing the schema removes the
// entry and adds the check.
var knownMismatches = map[string]string{
	"list_rooms.response": "items are room views (room, players, settings), not bare rooms; " +
		"the frontend validates each item with get_room.response and game-server's test does the same",
}

// responseSchemaChecks maps each schema named as the literal second argument
// of a CheckResponseSchema call in a services/ test file to those files.
func responseSchemaChecks(t *testing.T) map[string][]string {
	t.Helper()
	checked := map[string][]string{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(repoRoot, "services"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !strings.Contains(string(src), "CheckResponseSchema") {
			return nil
		}
		file, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repoRoot, p)
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 3 || calleeName(call.Fun) != "CheckResponseSchema" {
				return true
			}
			lit, ok := call.Args[1].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: CheckResponseSchema takes the schema as a string literal so this test sees it", fset.Position(call.Pos()))
				return true
			}
			if s, err := strconv.Unquote(lit.Value); err == nil {
				checked[s] = append(checked[s], filepath.ToSlash(rel))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func calleeName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}
