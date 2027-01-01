package botbench

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

// gitRepo makes a repository with one commit of a tracked file and a
// go.sum, and returns its root.
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	// Resolve symlinks (macOS /var -> /private/var): git prints the real path.
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "a")
	writeFile(t, filepath.Join(dir, "m", "go.sum"), "x")
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestExecGit(t *testing.T) {
	dir := gitRepo(t)
	ctx := context.Background()
	g := ExecGit{Dir: filepath.Join(dir, "m")}

	top, err := g.Toplevel(ctx)
	if err != nil || top != dir {
		t.Errorf("toplevel %q, %v; want %q", top, err, dir)
	}
	sha, dirty := g.State(ctx)
	if len(sha) != 40 || dirty {
		t.Errorf("clean checkout: %q, dirty %v", sha, dirty)
	}

	// go.sum changes do not make the tree dirty; other tracked files do.
	writeFile(t, filepath.Join(dir, "m", "go.sum"), "y")
	if _, dirty := g.State(ctx); dirty {
		t.Error("go.sum change counted as dirty")
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "b")
	if _, dirty := g.State(ctx); !dirty {
		t.Error("tracked change not dirty")
	}
}

func TestExecGitOutsideCheckout(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Keep git from finding a repository above the temporary directory.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	g := ExecGit{Dir: dir}
	if _, err := g.Toplevel(context.Background()); err == nil {
		t.Error("toplevel outside a checkout: no error")
	}
	if sha, dirty := g.State(context.Background()); sha != "unknown" || dirty {
		t.Errorf("state outside a checkout: %q, %v", sha, dirty)
	}
}
