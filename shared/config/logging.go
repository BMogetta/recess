package config

import (
	"log/slog"
	"os"
	"strings"
)

// DefaultLogLevel is the level services log at when LOG_LEVEL is unset.
const DefaultLogLevel = slog.LevelDebug

// LogLevel returns the minimum level set by LOG_LEVEL: debug, info, warn or
// error (any case, with an optional offset such as "info+2", as
// slog.Level parses it). Unset or invalid (logged) gives DefaultLogLevel.
func LogLevel() slog.Level {
	v := strings.TrimSpace(os.Getenv("LOG_LEVEL"))
	if v == "" {
		return DefaultLogLevel
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(v)); err != nil {
		slog.Warn("LOG_LEVEL is not a log level, using default", "value", v, "default", DefaultLogLevel)
		return DefaultLogLevel
	}
	return level
}
