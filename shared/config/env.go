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
