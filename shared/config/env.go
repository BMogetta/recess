package config

import (
	"log/slog"
	"os"
	"strconv"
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
