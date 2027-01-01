package redisutil

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// Connect parses the URL, instruments tracing, pings, and returns a client.
// Fatals on connection failure — services can't run without Redis.
func Connect(ctx context.Context, rawURL string) *redis.Client {
	rdb, err := connect(ctx, rawURL)
	if err != nil {
		slog.ErrorContext(ctx, "redis: connect", "error", err)
		os.Exit(1)
	}
	slog.InfoContext(ctx, "redis: connected")
	return rdb
}

// connect is Connect without the exit, so each failure is testable.
func connect(ctx context.Context, rawURL string) (*redis.Client, error) {
	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}

	rdb := redis.NewClient(opts)

	if err := redisotel.InstrumentTracing(rdb); err != nil {
		return nil, fmt.Errorf("instrument tracing: %w", err)
	}

	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return rdb, nil
}

// MustConnect is an alias for Connect — explicit name for use in main().
var MustConnect = Connect
