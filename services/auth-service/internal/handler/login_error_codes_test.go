package handler

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// loginErrorCodesFixture lists every code the GitHub callback can redirect
// with. The frontend suite reads the same file and checks that the login
// page knows and explains each one, so a code added on one side alone fails
// a test.
const loginErrorCodesFixture = "../../../../shared/testdata/auth/login_error_codes.json"

// packageSource parses this package's non-test Go files.
func packageSource(t *testing.T) []*ast.File {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		files = append(files, f)
	}
	return files
}

// errCodeConsts maps each package-level ErrCode* constant to its value.
func errCodeConsts(t *testing.T, files []*ast.File) map[string]string {
	t.Helper()
	consts := map[string]string{}
	for _, f := range files {
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if !strings.HasPrefix(name.Name, "ErrCode") {
						continue
					}
					if i >= len(vs.Values) {
						t.Fatalf("%s has no value of its own", name.Name)
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						t.Fatalf("%s must be a string literal", name.Name)
					}
					v, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					consts[name.Name] = v
				}
			}
		}
	}
	return consts
}

func TestLoginErrorCodes_MatchSharedFixture(t *testing.T) {
	raw, err := os.ReadFile(loginErrorCodesFixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var want []string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	slices.Sort(want)

	consts := errCodeConsts(t, packageSource(t))
	got := make([]string, 0, len(consts))
	for _, v := range consts {
		got = append(got, v)
	}
	slices.Sort(got)

	if !slices.Equal(got, want) {
		t.Fatalf("ErrCode constants %v differ from %s %v: add the code to the fixture and give it a message on the login page (LOGIN_ERROR_CODES and the en and es locales)",
			got, loginErrorCodesFixture, want)
	}
}

// Every sign-in error goes through an ErrCode constant, so the fixture check
// above sees it. The only other argument allowed is the callback's local
// code variable, which is assigned from those constants.
func TestLoginErrorCodes_RedirectsUseConstants(t *testing.T) {
	files := packageSource(t)
	consts := errCodeConsts(t, files)
	calls := 0
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok || fn.Name != "redirectLoginError" || len(call.Args) != 3 {
				return true
			}
			calls++
			id, ok := call.Args[2].(*ast.Ident)
			if !ok {
				t.Errorf("redirectLoginError called with a %T: use an ErrCode constant", call.Args[2])
				return true
			}
			if _, isConst := consts[id.Name]; !isConst && id.Name != "code" {
				t.Errorf("redirectLoginError called with %s: use an ErrCode constant", id.Name)
			}
			return true
		})
	}
	if calls == 0 {
		t.Fatal("found no redirectLoginError call: the check no longer sees the callback")
	}
}
