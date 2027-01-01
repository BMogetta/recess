package config

import (
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
)

// testModeEnvs are the ENV values under which TEST_MODE may be on.
var testModeEnvs = []string{"development", "test"}

// CheckTestMode refuses TEST_MODE=true unless ENV names a development or
// test environment. TEST_MODE opens test-only routes (sign in as any player,
// state resets, debug scenarios) and lets game-server run without token
// keys, so a deployed environment must never start with it. An unset ENV is
// refused too: a deployment that forgot ENV is not known to be a test one.
func CheckTestMode(testMode, env string) error {
	if !strings.EqualFold(strings.TrimSpace(testMode), "true") {
		return nil
	}
	if slices.Contains(testModeEnvs, env) {
		return nil
	}
	return fmt.Errorf("TEST_MODE=true needs ENV set to %s, got %q",
		strings.Join(testModeEnvs, " or "), env)
}

// MustCheckTestMode runs CheckTestMode on TEST_MODE and ENV and exits when it
// fails. Every service calls it at the start of main.
func MustCheckTestMode() {
	if err := CheckTestMode(os.Getenv("TEST_MODE"), os.Getenv("ENV")); err != nil {
		slog.Error("refusing to start", "error", err)
		os.Exit(1)
	}
}
