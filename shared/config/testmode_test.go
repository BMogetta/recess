package config

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

func TestCheckTestMode(t *testing.T) {
	cases := []struct {
		testMode, env string
		ok            bool
	}{
		{"", "", true},
		{"false", "production", true},
		{"true", "development", true},
		{"TRUE", "test", true},
		{"true", "production", false},
		{"true", "staging", false},
		{"true", "", false},
		{"true", "Development", false},
	}
	for _, c := range cases {
		err := CheckTestMode(c.testMode, c.env)
		if (err == nil) != c.ok {
			t.Errorf("CheckTestMode(%q, %q) = %v, want ok=%v", c.testMode, c.env, err, c.ok)
		}
	}
}

// A service with TEST_MODE=true and a production ENV exits at startup. The
// test re-runs itself as a child process, which calls MustCheckTestMode.
func TestMustCheckTestModeExits(t *testing.T) {
	if os.Getenv("RECESS_TESTMODE_CHILD") == "1" {
		MustCheckTestMode()
		return
	}
	run := func(env string) error {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMustCheckTestModeExits$") //nolint:gosec // re-runs this test binary
		cmd.Env = append(os.Environ(), "RECESS_TESTMODE_CHILD=1", "TEST_MODE=true", "ENV="+env)
		return cmd.Run()
	}

	var exitErr *exec.ExitError
	if err := run("production"); !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("ENV=production: %v, want exit status 1", err)
	}
	if err := run("test"); err != nil {
		t.Fatalf("ENV=test: %v, want a clean exit", err)
	}
}
