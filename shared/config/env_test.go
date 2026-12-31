package config

import (
	"os"
	"testing"
	"time"
)

func TestEnv_ReturnsValue(t *testing.T) {
	t.Setenv("TEST_ENV_VAR", "hello")

	got := Env("TEST_ENV_VAR", "default")
	if got != "hello" {
		t.Errorf("expected hello, got %q", got)
	}
}

func TestEnv_ReturnsDefault(t *testing.T) {
	unsetEnv(t, "TEST_ENV_MISSING")

	got := Env("TEST_ENV_MISSING", "fallback")
	if got != "fallback" {
		t.Errorf("expected fallback, got %q", got)
	}
}

func TestEnv_EmptyValueReturnsDefault(t *testing.T) {
	t.Setenv("TEST_ENV_EMPTY", "")

	got := Env("TEST_ENV_EMPTY", "default")
	if got != "default" {
		t.Errorf("expected default for empty value, got %q", got)
	}
}

func TestEnvInt(t *testing.T) {
	t.Setenv("TEST_ENV_INT", "42")
	if got := EnvInt("TEST_ENV_INT", 7); got != 42 {
		t.Errorf("expected 42, got %d", got)
	}
	t.Setenv("TEST_ENV_INT", "lots")
	if got := EnvInt("TEST_ENV_INT", 7); got != 7 {
		t.Errorf("non-integer: expected default 7, got %d", got)
	}
	if got := EnvInt("TEST_ENV_INT_MISSING", 7); got != 7 {
		t.Errorf("unset: expected default 7, got %d", got)
	}
}

func TestEnvDuration(t *testing.T) {
	const def = 24 * time.Hour
	for _, tc := range []struct {
		raw  string
		want time.Duration
	}{
		{"90m", 90 * time.Minute},
		{"2h30m", 150 * time.Minute},
		{"", def},
		{"24", def},
		{"soon", def},
		{"0s", def},
		{"-1h", def},
	} {
		t.Setenv("TEST_ENV_DURATION", tc.raw)
		if got := EnvDuration("TEST_ENV_DURATION", def); got != tc.want {
			t.Errorf("EnvDuration(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
	unsetEnv(t, "TEST_ENV_DURATION")
	if got := EnvDuration("TEST_ENV_DURATION", def); got != def {
		t.Errorf("unset: got %v, want default %v", got, def)
	}
}

// unsetEnv removes key for the rest of the test and restores its previous
// value afterwards (t.Setenv registers the restore).
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unsetenv %s: %v", key, err)
	}
}
