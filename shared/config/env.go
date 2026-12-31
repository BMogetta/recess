package config

import (
	"log/slog"
	"os"
	"strconv"
	"time"
)

// MustEnv returns the value of the environment variable or fatals.
func MustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		slog.Error("required env var is not set", "key", key)
		os.Exit(1)
	}
	return v
}

// Env returns the value of the environment variable or a default.
func Env(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

// EnvInt returns the integer value of the environment variable, or the
// default when it is unset or not an integer (logged).
func EnvInt(key string, defaultValue int) int {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		slog.Warn("env var is not an integer, using default", "key", key, "default", defaultValue)
		return defaultValue
	}
	return n
}

// EnvBool returns the boolean value of the environment variable (any form
// strconv.ParseBool accepts), or the default when it is unset or not a
// boolean (logged).
func EnvBool(key string, defaultValue bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		slog.Warn("env var is not a boolean, using default", "key", key, "default", defaultValue)
		return defaultValue
	}
	return b
}

// EnvDuration returns the value of the environment variable as a Go
// duration ("24h", "90m"), or the default when it is unset, not a duration
// or not positive (logged).
func EnvDuration(key string, defaultValue time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		slog.Warn("env var is not a positive duration, using default", "key", key, "default", defaultValue)
		return defaultValue
	}
	return d
}
