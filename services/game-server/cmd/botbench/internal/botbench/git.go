package botbench

import (
	"context"
	"os/exec"
	"strings"
)

// Git answers the questions botbench asks about its checkout.
type Git interface {
	// Toplevel returns the root of the working tree.
	Toplevel(ctx context.Context) (string, error)
	// State returns the HEAD commit ("unknown" outside a checkout) and
	// whether tracked files differ from it.
	State(ctx context.Context) (commit string, dirty bool)
}

// ExecGit runs the git command in Dir (the working directory when empty).
type ExecGit struct {
	Dir string
}

func (g ExecGit) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // args are constants of this file
	cmd.Dir = g.Dir
	return cmd.Output()
}

// Toplevel implements Git.
func (g ExecGit) Toplevel(ctx context.Context) (string, error) {
	top, err := g.output(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(top)), nil
}

// State implements Git. Module checksum files are ignored: the go command
// rewrites them on its own (go.work.sum in particular), and they do not
// change what the code does.
func (g ExecGit) State(ctx context.Context) (string, bool) {
	sha, err := g.output(ctx, "rev-parse", "HEAD")
	if err != nil {
		return "unknown", false
	}
	status, _ := g.output(ctx, "status", "--porcelain", "--untracked-files=no", "--",
		":/", ":(exclude,top)go.work.sum", ":(exclude,glob,top)**/go.sum")
	return strings.TrimSpace(string(sha)), len(strings.TrimSpace(string(status))) > 0
}
