package testutil

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestComposeValkeyNoEviction fails when the compose Valkey server may evict
// keys. It holds Asynq queues, stream consumer groups, the session denylist
// and idempotency records; evicting any of them silently breaks the app, and
// Asynq requires noeviction.
func TestComposeValkeyNoEviction(t *testing.T) {
	args := composeCommand(t, "redis")
	i := slices.Index(args, "--maxmemory-policy")
	if i < 0 || i+1 >= len(args) {
		t.Fatalf("the redis service command sets no --maxmemory-policy: %q", args)
	}
	if got := args[i+1]; got != "noeviction" {
		t.Fatalf("the redis service runs with --maxmemory-policy %s, want noeviction", got)
	}

	// No override file may set another policy.
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	overrides, err := filepath.Glob(filepath.Join(root, "docker-compose*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	policy := regexp.MustCompile(`maxmemory-policy["'\s,=:-]*([a-z-]+)`)
	for _, f := range overrides {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range policy.FindAllStringSubmatch(string(data), -1) {
			if m[1] != "noeviction" {
				t.Errorf("%s sets maxmemory-policy %s, want noeviction", filepath.Base(f), m[1])
			}
		}
	}
}

// composeCommand returns the list items of a service's command: key in
// docker-compose.yml, unquoted.
func composeCommand(t *testing.T, service string) []string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}
	var args []string
	inService, inCommand := false, false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case line == "  "+service+":":
			inService = true
			continue
		case !inService:
			continue
		case isServiceHeader(line):
			return args
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if trimmed == "command:" {
			inCommand = true
			continue
		}
		if !inCommand {
			continue
		}
		item, ok := strings.CutPrefix(trimmed, "- ")
		if !ok {
			break
		}
		args = append(args, strings.Trim(item, `"'`))
	}
	if len(args) == 0 {
		t.Fatalf("no command: list under the %s service in docker-compose.yml", service)
	}
	return args
}
