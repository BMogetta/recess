package testutil

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
)

// DockerEnv selects what the container helpers (NewTestDB,
// NewTestRedisContainer, NewACLRedis, NewOpenBao) do when a test needs
// Docker:
//
//   - "auto": run the container when Docker answers, skip the test when it
//     does not. The default outside CI, so a package's unit tests still run
//     (and count for coverage) on a machine without Docker.
//   - "require": always try; a missing Docker fails the test. The default
//     when CI is non-empty, whatever its value (GitHub Actions sets CI=true
//     in every job), so CI never
//     passes with container tests silently skipped.
//   - "off": skip every container test, even when Docker is available.
const DockerEnv = "TESTUTIL_DOCKER"

// SkipMarker starts the message of every test these helpers skip. The patch
// coverage tool (scripts/patchcoverage) looks for it in `go test -json`
// output to list the skipped container tests; keep the two in step.
const SkipMarker = "testutil: container test skipped"

type dockerMode string

const (
	dockerAuto    dockerMode = "auto"
	dockerRequire dockerMode = "require"
	dockerOff     dockerMode = "off"
)

// dockerModeFrom resolves DockerEnv, defaulting to require under CI.
func dockerModeFrom(getenv func(string) string) (dockerMode, error) {
	switch v := getenv(DockerEnv); v {
	case "":
		if getenv("CI") != "" {
			return dockerRequire, nil
		}
		return dockerAuto, nil
	case string(dockerAuto), string(dockerRequire), string(dockerOff):
		return dockerMode(v), nil
	default:
		return "", fmt.Errorf("%s must be auto, require or off, got %q", DockerEnv, v)
	}
}

// skipReason returns why a container test is skipped, or "" when it runs.
// probe is called only in auto mode: in require mode a missing Docker fails
// the test with the container start's own error.
func skipReason(mode dockerMode, probe func() error) string {
	switch mode {
	case dockerOff:
		return SkipMarker + ": " + DockerEnv + "=off"
	case dockerAuto:
		if err := probe(); err != nil {
			return fmt.Sprintf("%s: Docker is not available (%v); set %s=require to fail instead", SkipMarker, err, DockerEnv)
		}
	case dockerRequire:
	}
	return ""
}

var (
	dockerProbeOnce sync.Once
	dockerProbeErr  error
)

// probeDocker asks the Docker daemon testcontainers would use for a health
// check, once per test binary.
func probeDocker() error {
	dockerProbeOnce.Do(func() {
		dockerProbeErr = func() (err error) {
			// GetProvider panics on some hosts without a Docker socket.
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("docker provider: %v", r)
				}
			}()
			provider, err := testcontainers.ProviderDefault.GetProvider()
			if err != nil {
				return err
			}
			defer func() { _ = provider.Close() }()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return provider.Health(ctx)
		}()
	})
	return dockerProbeErr
}

// requireDocker skips t when its container cannot or must not start (see
// DockerEnv). In require mode it returns and lets the container start fail
// the test with the real error.
func requireDocker(t *testing.T) {
	t.Helper()
	mode, err := dockerModeFrom(os.Getenv)
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}
	if reason := skipReason(mode, probeDocker); reason != "" {
		t.Skip(reason)
	}
}
