package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// DatabaseConfig says where a service gets its Postgres connection string.
type DatabaseConfig struct {
	// URL is the connection string to start with.
	URL string
	// URLFile, when set, is the file URL was read from. The pool reads it
	// again before each new connection (pgpool.WithDSNFile), so a rotated
	// credential written there takes effect without a restart.
	URLFile string
}

// LoadDatabase reads DATABASE_URL_FILE, the path of a file holding the
// connection string (a mounted Secret the secrets manager rewrites on
// rotation), or else DATABASE_URL. It exits when neither gives a value.
func LoadDatabase() DatabaseConfig {
	cfg, err := loadDatabase()
	if err != nil {
		slog.Error("database config", "error", err)
		os.Exit(1)
	}
	return cfg
}

func loadDatabase() (DatabaseConfig, error) {
	if path := os.Getenv("DATABASE_URL_FILE"); path != "" {
		url, err := ReadDSNFile(path)
		if err != nil {
			return DatabaseConfig{}, err
		}
		return DatabaseConfig{URL: url, URLFile: path}, nil
	}
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return DatabaseConfig{URL: url}, nil
	}
	return DatabaseConfig{}, fmt.Errorf("set DATABASE_URL or DATABASE_URL_FILE")
}

// ReadDSNFile returns the connection string stored in path, without the
// surrounding whitespace a mounted Secret or an editor may add. The error
// names the file, never its content.
func ReadDSNFile(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // G304: the path is the operator's DATABASE_URL_FILE, never request input
	if err != nil {
		return "", fmt.Errorf("read database url file: %w", err)
	}
	dsn := strings.TrimSpace(string(b))
	if dsn == "" {
		return "", fmt.Errorf("database url file %s is empty", path)
	}
	return dsn, nil
}
