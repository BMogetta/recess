package config

import (
	"os"
	"testing"
)

func TestEnv_ReturnsValue(t *testing.T) {
	os.Setenv("TEST_ENV_VAR", "hello")
	defer os.Unsetenv("TEST_ENV_VAR")

	got := Env("TEST_ENV_VAR", "default")
	if got != "hello" {
		t.Errorf("expected hello, got %q", got)
	}
}

func TestEnv_ReturnsDefault(t *testing.T) {
	os.Unsetenv("TEST_ENV_MISSING")

	got := Env("TEST_ENV_MISSING", "fallback")
	if got != "fallback" {
		t.Errorf("expected fallback, got %q", got)
	}
}

func TestEnv_EmptyValueReturnsDefault(t *testing.T) {
	os.Setenv("TEST_ENV_EMPTY", "")
	defer os.Unsetenv("TEST_ENV_EMPTY")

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
